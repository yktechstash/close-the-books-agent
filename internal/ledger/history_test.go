package ledger

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

type past interface {
	Remember(ctx context.Context, events []history.Event) error
	Recall(ctx context.Context, client string, from, until time.Time) ([]history.Event, error)
}

func TestHistory(t *testing.T) {
	t.Run("memory", func(t *testing.T) { remembers(t, NewMemory()) })
	t.Run("postgres", func(t *testing.T) {
		url := os.Getenv("TEST_DATABASE_URL")
		if url == "" {
			t.Skip("set TEST_DATABASE_URL to an empty Postgres database to run this")
		}
		l, err := OpenPostgres(t.Context(), url)
		require.NoError(t, err)
		t.Cleanup(l.Close)
		remembers(t, l)
	})
}

func remembers(t *testing.T, l past) {
	ctx, month := t.Context(), sample.Firm()[1].Month
	client := t.Name() + t.TempDir() // new on every run
	noon := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	line := func(id string, at time.Time) history.Event {
		return history.Event{ID: id, Client: client, Month: month.Start, At: at, By: "agent", Kind: history.Found,
			Title: "Entered twice", Effect: 5, Actual: month.Entries[:1]}
	}
	later, first, second := line("c", noon.Add(time.Hour)), line("b", noon), line("a", noon)
	require.NoError(t, l.Remember(ctx, []history.Event{later}))
	require.NoError(t, l.Remember(ctx, []history.Event{first, second}))
	changed := first
	changed.Title = "Something else"
	require.NoError(t, l.Remember(ctx, []history.Event{changed}), "saving a line again is safe")

	all, err := l.Recall(ctx, client, noon, noon.Add(24*time.Hour))
	require.NoError(t, err)
	require.Equal(t, []history.Event{first, second, later}, all, "oldest first, in the order they were saved, and never changed")

	some, err := l.Recall(ctx, client, noon.Add(time.Second), noon.Add(time.Hour))
	require.NoError(t, err)
	require.Empty(t, some, "the last moment is not included")

	other := later
	other.Client, other.At = client+"/other", noon.Add(900*time.Nanosecond)
	require.NoError(t, l.Remember(ctx, []history.Event{other}))
	theirs, err := l.Recall(ctx, other.Client, noon, noon.Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, theirs, 1, "two clients may use the same ID")
	require.Equal(t, noon, theirs[0].At)
	other.ID = ""
	require.Error(t, l.Remember(ctx, []history.Event{other}))
}
