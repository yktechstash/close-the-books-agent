package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// Statement is the bank side of one client's month, as someone uploaded it.
type Statement struct {
	Lines []books.BankLine
	By    string // who uploaded it
	At    time.Time
}

const statements = `
CREATE TABLE IF NOT EXISTS statements (
	client text, month date, lines jsonb NOT NULL, by text NOT NULL, at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (client, month));`

// SaveStatement keeps the bank lines of m, and replaces an earlier upload for the same month.
func (l *Postgres) SaveStatement(ctx context.Context, m books.Month, by string) error {
	data, err := json.Marshal(m.Bank)
	if err != nil {
		return err
	}
	_, err = l.pool.Exec(ctx, `INSERT INTO statements (client, month, lines, by) VALUES ($1, $2::text::date, $3::text::jsonb, $4)
		ON CONFLICT (client, month) DO UPDATE SET lines = excluded.lines, by = excluded.by, at = now()`,
		m.Client, m.Start.Format(time.DateOnly), string(data), by)
	return err
}

// Statement returns the upload for a client's month. It has no lines and no
// uploader when there is none yet.
func (l *Postgres) Statement(ctx context.Context, m books.Month) (Statement, error) {
	var s Statement
	var data []byte
	err := l.pool.QueryRow(ctx, `SELECT lines, by, at FROM statements WHERE client = $1 AND month = $2::text::date`,
		m.Client, m.Start.Format(time.DateOnly)).Scan(&data, &s.By, &s.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return Statement{}, nil
	}
	if err != nil {
		return Statement{}, err
	}
	return s, json.Unmarshal(data, &s.Lines)
}
