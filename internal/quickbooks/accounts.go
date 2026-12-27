package quickbooks

import (
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Accounts say where a client keeps its Stripe money. The other accounts show
// what an entry is for, by name.
type Accounts struct {
	Stripe               string // the ID of the account that is checked
	Fees, Bank, Disputes string
}

// kind tells what an entry is from the account on its other side.
func (a Accounts) kind(other string, amount money.Micros) books.Kind {
	switch {
	case other != "" && other == a.Fees:
		return books.Fee
	case other != "" && other == a.Bank:
		return books.Payout
	case other != "" && other == a.Disputes:
		return books.Dispute
	case amount < 0:
		return books.Refund
	}
	return books.Sale
}

// reference is a payout's ID when the memo has one, because it does not fit in
// the document number. Otherwise it is the document number, such as an invoice's.
func reference(number, memo string) string {
	for _, word := range strings.Fields(memo) {
		if strings.HasPrefix(word, "po_") {
			return word
		}
	}
	return number
}
