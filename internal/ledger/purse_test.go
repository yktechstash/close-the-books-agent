package ledger

import (
	"os"
	"sync"
	"sync/atomic"
	"testing"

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
	require.ErrorIs(t, p.Take(ctx, 101), budget.ErrSpent, "even the first call of the month")

	var taken atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if p.Take(ctx, 9) == nil {
				taken.Add(1)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 11, taken.Load(), "calls at the same time must not go over the cap together")

	require.NoError(t, p.Return(ctx, 8))
	require.NoError(t, p.Take(ctx, 9))
	require.ErrorIs(t, p.Take(ctx, 1), budget.ErrSpent)
	require.NoError(t, p.Return(ctx, 1000))
	require.NoError(t, p.Take(ctx, 100), "it never holds more than the cap")
	require.ErrorIs(t, p.Take(ctx, 1), budget.ErrSpent)
}
