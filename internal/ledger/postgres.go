package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// Postgres keeps the books in a database, so they survive a restart.
type Postgres struct{ pool *pgxpool.Pool }

// The lock stops two copies of the app from creating the tables at once.
const schema = `
SELECT pg_advisory_xact_lock(727001);
CREATE TABLE IF NOT EXISTS months (client text PRIMARY KEY, month jsonb NOT NULL);
CREATE TABLE IF NOT EXISTS applied_fixes (
	key text PRIMARY KEY, client text NOT NULL, exception_id text NOT NULL, at timestamptz NOT NULL DEFAULT now());`

// OpenPostgres connects to a database and creates the tables it needs.
func OpenPostgres(ctx context.Context, url string) (*Postgres, error) {
	c, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("the database address is not valid") // the original error could show the password
	}
	// Hosted databases often sit behind a pooler that cannot keep prepared statements.
	c.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := pgxpool.NewWithConfig(ctx, c)
	if err != nil {
		return nil, err
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Conn().PgConn().Exec(ctx, schema+statements+connections+pastEvents).ReadAll()
		return err
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("could not prepare the database: %w", err)
	}
	return &Postgres{pool}, nil
}

// Close ends every connection.
func (l *Postgres) Close() { l.pool.Close() }

// Put stores a client's month, replacing what was there.
func (l *Postgres) Put(ctx context.Context, m books.Month) error { return put(ctx, l.pool, m) }

// Load returns a client's month as it is now.
func (l *Postgres) Load(ctx context.Context, client string) (books.Month, error) {
	return load(ctx, l.pool, client, "")
}

// Change replaces a client's month with what change makes of it. The month stays
// locked meanwhile, so a fix that is made at the same time is not lost.
func (l *Postgres) Change(ctx context.Context, client string, change func(books.Month) books.Month) error {
	return pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		m, err := load(ctx, tx, client, "FOR UPDATE")
		if err != nil {
			return err
		}
		return put(ctx, tx, change(m))
	})
}

// Apply makes an approved fix once, like Memory.Apply. The month stays locked
// until the fix and its key are both saved, so two fixes cannot overwrite each other.
func (l *Postgres) Apply(ctx context.Context, client, key, exceptionID string) error {
	return pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		m, err := load(ctx, tx, client, "FOR UPDATE")
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO applied_fixes (key, client, exception_id) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, key, client, exceptionID)
		if err != nil || tag.RowsAffected() == 0 {
			return err // with no error, this fix was already made
		}
		if m, err = fix(m, exceptionID); err != nil {
			return err // this also takes back the key
		}
		return put(ctx, tx, m)
	})
}

// database is a pool or a transaction.
type database interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func load(ctx context.Context, db database, client, lock string) (books.Month, error) {
	var data []byte
	err := db.QueryRow(ctx, `SELECT month FROM months WHERE client = $1 `+lock, client).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return books.Month{}, fmt.Errorf("%w: %q", ErrNoClient, client)
	}
	if err != nil {
		return books.Month{}, err
	}
	var m books.Month
	err = json.Unmarshal(data, &m)
	return m, err
}

func put(ctx context.Context, db database, m books.Month) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO months (client, month) VALUES ($1, $2::text::jsonb)
		ON CONFLICT (client) DO UPDATE SET month = excluded.month`, m.Client, string(data))
	return err
}
