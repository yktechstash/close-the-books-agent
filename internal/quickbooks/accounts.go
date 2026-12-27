package quickbooks

import (
	"strings"
	"unicode"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Accounts say where a client keeps its Stripe money. The other accounts show
// what an entry is for, by name.
type Accounts struct {
	Stripe               string // the ID of the account that is checked
	Fees, Bank, Disputes string
}

// kind tells what an entry is from the account on its other side. That needs an
// entry of its own for each sale, fee, refund and payout.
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

// reference is what else proves that an entry is the same money. For a payout
// that is its Stripe ID, which only fits in the memo. For the others it is the
// document number, such as an invoice's.
func reference(kind books.Kind, number, memo string) string {
	if kind != books.Payout {
		return number
	}
	for _, word := range strings.FieldsFunc(memo, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if strings.HasPrefix(word, "po_") {
			return word
		}
	}
	return "" // any other number would rule out a match by date
}
