package ledger

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yktechstash/close-the-books-agent/internal/history"
)

const pastEvents = `
CREATE TABLE IF NOT EXISTS history (
	id text PRIMARY KEY, client text NOT NULL, at timestamptz NOT NULL, seq bigint GENERATED ALWAYS AS IDENTITY, event jsonb NOT NULL);
CREATE INDEX IF NOT EXISTS history_client_at ON history (client, at, seq);`

// Remember adds lines to the history. A line that is already there stays as it was.
func (l *Postgres) Remember(ctx context.Context, events []history.Event) error {
	return pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		for _, e := range events {
			data, err := json.Marshal(e)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO history (id, client, at, event) VALUES ($1, $2, $3, $4::text::jsonb)
				ON CONFLICT DO NOTHING`, e.ID, e.Client, e.At, string(data)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Recall returns what happened to a client's books from one moment until just
// before another, oldest first.
func (l *Postgres) Recall(ctx context.Context, client string, from, until time.Time) ([]history.Event, error) {
	rows, err := l.pool.Query(ctx, `SELECT event FROM history WHERE client = $1 AND at >= $2 AND at < $3 ORDER BY at, seq`,
		client, from, until)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (history.Event, error) {
		var data []byte
		var e history.Event
		if err := row.Scan(&data); err != nil {
			return e, err
		}
		return e, json.Unmarshal(data, &e)
	})
}

// Remember adds lines to the history, like Postgres.Remember.
func (l *Memory) Remember(_ context.Context, events []history.Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range events {
		if !slices.ContainsFunc(l.past, func(old history.Event) bool { return old.ID == e.ID }) {
			l.past = append(l.past, e)
		}
	}
	return nil
}

// Recall returns part of the history, like Postgres.Recall.
func (l *Memory) Recall(_ context.Context, client string, from, until time.Time) ([]history.Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []history.Event
	for _, e := range l.past {
		if e.Client == client && !e.At.Before(from) && e.At.Before(until) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b history.Event) int { return cmp.Compare(a.At.UnixNano(), b.At.UnixNano()) })
	return out, nil
}
