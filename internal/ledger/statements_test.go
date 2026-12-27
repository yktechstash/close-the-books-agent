package ledger

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

func TestStatements(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to an empty Postgres database to run this")
	}
	l, err := OpenPostgres(t.Context(), url)
	require.NoError(t, err)
	t.Cleanup(l.Close)
	month := sample.Firm()[0].Month
	month.Client = t.Name() + t.TempDir() // new on every run

	none, err := l.Statement(t.Context(), month)
	require.NoError(t, err)
	require.Empty(t, none)

	require.NoError(t, l.SaveStatement(t.Context(), month, "ada@example.com"))
	got, err := l.Statement(t.Context(), month)
	require.NoError(t, err)
	require.Equal(t, month.Bank, got.Lines)
	require.Equal(t, "ada@example.com", got.By)
	require.NotZero(t, got.At)

	next := month
	next.Start = month.End
	none, err = l.Statement(t.Context(), next)
	require.NoError(t, err)
	require.Empty(t, none, "each month has its own statement")

	month.Bank = month.Bank[:1]
	require.NoError(t, l.SaveStatement(t.Context(), month, "bob@example.com"))
	got, err = l.Statement(t.Context(), month)
	require.NoError(t, err)
	require.Len(t, got.Lines, 1, "a new upload replaces the old one")
	require.Equal(t, "bob@example.com", got.By)
}
