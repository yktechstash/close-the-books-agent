package ledger

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yktechstash/close-the-books-agent/internal/history"
)

const pastEvents = `
CREATE TABLE IF NOT EXISTS history (
	client text, id text, at timestamptz NOT NULL, seq bigint GENERATED ALWAYS AS IDENTITY, event jsonb NOT NULL,
	PRIMARY KEY (client, id));
CREATE INDEX IF NOT EXISTS history_client_at ON history (client, at, seq);`

// Remember adds lines to the history. It works like Memory.Remember.
func (l *Postgres) Remember(ctx context.Context, events []history.Event) error {
	all, err := lines(events)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, l.pool, func(tx pgx.Tx) error {
		for _, x := range all {
			if _, err := tx.Exec(ctx, `INSERT INTO history (client, id, at, event) VALUES ($1, $2, $3, $4::text::jsonb)
				ON CONFLICT DO NOTHING`, x.client, x.id, x.at, string(x.data)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Recall returns part of the history, like Memory.Recall.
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
