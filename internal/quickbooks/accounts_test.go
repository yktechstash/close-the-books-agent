package quickbooks

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

func TestReference(t *testing.T) {
	for _, memo := range []string{"po_1", "Payout (po_1), to DBS", "STRIPE po_1."} {
		require.Equal(t, "po_1", reference(books.Payout, "1042", memo))
	}
	require.Empty(t, reference(books.Payout, "1042", "Stripe"), "a match by date is still possible")
	require.Equal(t, "T-1", reference(books.Sale, "T-1", "paid out in po_1"))
}
