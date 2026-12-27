package ledger

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/budget"
)

func TestPurse(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to an empty Postgres database to run this")
	}
	ctx := t.Context()
	l, err := OpenPostgres(ctx, url)
	require.NoError(t, err)
	t.Cleanup(l.Close)
	_, err = l.pool.Exec(ctx, `DELETE FROM ai_spending`)
	require.NoError(t, err)

	p := l.Purse(100)
	_, err = p.Take(ctx, 101)
	require.ErrorIs(t, err, budget.ErrSpent, "even the first call of the month")
	_, err = p.Take(ctx, -1)
	require.Error(t, err)

	var mu sync.Mutex
	var taken []budget.Settle
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if settle, err := p.Take(ctx, 9); err == nil {
				mu.Lock()
				defer mu.Unlock()
				taken = append(taken, settle)
			}
		})
	}
	wg.Wait()
	require.Len(t, taken, 11, "calls at the same time must not go over the cap together")

	gone, cancel := context.WithCancel(ctx)
	cancel()
	require.NoError(t, taken[0](gone, 1), "the money is settled even when nobody waits")
	require.Error(t, taken[1](ctx, -1))
	require.EqualValues(t, 91, spent(t, l))
	require.NoError(t, taken[1](ctx, 12), "a call that cost more than expected is counted in full")
	require.EqualValues(t, 94, spent(t, l))
	_, err = p.Take(ctx, 7)
	require.ErrorIs(t, err, budget.ErrSpent)

	// A call starts just before midnight, and ends in the next month.
	now := time.Date(2030, 1, 31, 23, 59, 0, 0, time.UTC)
	p = purse{l, 100, func() time.Time { return now }}
	late, err := p.Take(ctx, 50)
	require.NoError(t, err)
	now = now.Add(time.Hour)
	_, err = p.Take(ctx, 60)
	require.NoError(t, err, "a new month has its own cap")
	require.NoError(t, late(ctx, 0))
	_, err = p.Take(ctx, 41)
	require.ErrorIs(t, err, budget.ErrSpent, "money from last month does not make room in this one")
}

func spent(t *testing.T, l *Postgres) (n int64) {
	require.NoError(t, l.pool.QueryRow(t.Context(), `SELECT sum(spent) FROM ai_spending`).Scan(&n))
	return n
}
