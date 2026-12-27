package live

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/quickbooks"
)

var singapore = time.FixedZone("Singapore", 8*60*60)

func TestMonth(t *testing.T) {
	// It is already January in Singapore, but still December in London.
	m := Month("Shop", "SGD", time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC), singapore)
	require.Equal(t, "2027-01-01T00:00:00+08:00", m.Start.Format(time.RFC3339))
	require.Equal(t, "2027-02-01T00:00:00+08:00", m.End.Format(time.RFC3339))
}

func TestRead(t *testing.T) {
	m := Month("Shop", "SGD", time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), singapore)
	statement := ledger.Statement{Lines: []books.BankLine{{ID: "bank_1"}}}
	var fromBooks, fromStripe error
	s := Sources{
		Stripe: func(_ context.Context, m books.Month) (books.Month, error) {
			m.Items = []books.StripeItem{{ID: "txn_1"}}
			return m, fromStripe
		},
		Statement: func(context.Context, books.Month) (ledger.Statement, error) { return statement, nil },
		QuickBooks: func(context.Context, books.Month) ([]books.Entry, error) {
			return []books.Entry{{ID: "Expense:1"}}, fromBooks
		},
	}
	got, err := s.Read(t.Context(), m)
	require.NoError(t, err)
	want := m
	want.Items, want.Bank, want.Entries = []books.StripeItem{{ID: "txn_1"}}, statement.Lines, []books.Entry{{ID: "Expense:1"}}
	require.Equal(t, want, got)

	refused := func(says string) {
		_, err := s.Read(t.Context(), m)
		require.ErrorIs(t, err, office.ErrRefused)
		require.ErrorContains(t, err, says)
		require.NotContains(t, err.Error(), "secret detail")
	}
	fromStripe = errors.New("secret detail")
	refused("Stripe could not be read")
	fromBooks = errors.New("secret detail")
	refused("QuickBooks could not be read")
	for _, fromBooks = range []error{ledger.ErrNotConnected, quickbooks.ErrDisconnected} {
		refused("connect QuickBooks first")
	}
	statement.Lines = nil
	refused("upload the bank statement for December 2026 first")
}
