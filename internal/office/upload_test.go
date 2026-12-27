package office

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

func TestUpload(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	m := books.Month{Client: "Shop", Currency: "SGD", Start: start, End: start.AddDate(0, 1, 0)}
	kept := ""
	o := &Office{Clients: []books.Month{m, {Client: "Invented"}},
		Live: map[string]Read{"Shop": func(context.Context, books.Month) (books.Month, error) { return m, nil }},
		SaveStatement: func(_ context.Context, m books.Month, by string) error {
			kept = m.Client + " " + m.Bank[0].Amount.String() + " " + by
			return nil
		}}
	file := "Date,Description,Amount\n2026-11-30,STRIPE,5.00\n2026-12-15,STRIPE,207.08\n"
	for _, bad := range [][2]string{{"Nobody", file}, {"Invented", file}, {"Shop", "hello"}, {"Shop", file[:54]}} {
		_, err := o.Upload(t.Context(), bad[0], bad[1], "ada@gmail.com")
		require.ErrorIs(t, err, ErrRefused, bad)
	}
	require.Empty(t, kept)
	got, err := o.Upload(t.Context(), "Shop", file, "ada@gmail.com")
	require.NoError(t, err)
	require.Len(t, got.Bank, 1, "a line from November is left out")
	require.Equal(t, "Shop 207.08 ada@gmail.com", kept)
}
