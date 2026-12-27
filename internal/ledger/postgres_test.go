package ledger

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

func TestPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to an empty Postgres database to run this")
	}
	ctx := context.Background()
	l, err := OpenPostgres(ctx, url)
	require.NoError(t, err)
	t.Cleanup(l.Close)

	month := sample.Firm()[1].Month
	month.Client = t.Name() + t.TempDir() // new on every run
	_, err = l.Load(ctx, month.Client)
	require.ErrorIs(t, err, ErrNoClient)
	require.NoError(t, l.Put(ctx, month))
	got, err := l.Load(ctx, month.Client)
	require.NoError(t, err)
	require.Equal(t, month, got, "nothing may change on the way through the database")

	r, err := check.Run(got)
	require.NoError(t, err)
	require.Len(t, r.Exceptions, 2)

	// Approve both fixes at once, each with a retry. Every one must count exactly once.
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	wg.Go(func() { // new records that arrive meanwhile must not undo a fix
		errs <- l.Change(ctx, month.Client, func(m books.Month) books.Month { m.Currency = "SGD"; return m })
	})
	for _, e := range r.Exceptions {
		for range 2 {
			wg.Go(func() { errs <- l.Apply(ctx, month.Client, month.Client+e.ID, e.ID) })
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	fixed, err := l.Load(ctx, month.Client)
	require.NoError(t, err)
	require.Equal(t, "SGD", fixed.Currency)
	r, err = check.Run(fixed)
	require.NoError(t, err)
	require.Empty(t, r.Exceptions)

	require.NoError(t, l.Put(ctx, month))
	require.True(t, errors.Is(l.Apply(ctx, month.Client, month.Client+"gone", "missing:nothing"), ErrChanged))
	unchanged, err := l.Load(ctx, month.Client)
	require.NoError(t, err)
	require.Equal(t, month, unchanged, "a refused fix must not touch the books")
}
