// Package books describes one client's month, as Stripe, the bank and QuickBooks each report it.
package books

import (
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Kind says what an entry records.
type Kind string

const (
	Sale    Kind = "sale"
	Fee     Kind = "fee"
	Refund  Kind = "refund"
	Dispute Kind = "dispute"
	Payout  Kind = "payout"
)

// StripeItem is one movement of money in Stripe: a sale, a refund, a
// dispute, or a fee that belongs to no sale.
type StripeItem struct {
	ID        string       `json:"id"`
	Kind      Kind         `json:"kind"`
	Reference string       `json:"reference"` // the invoice number, when there is one
	PayoutID  string       `json:"payout_id"` // empty unless one of the month's payouts holds it
	Gross     money.Micros `json:"gross"`     // negative when money leaves the client
	Fee       money.Micros `json:"fee"`       // what Stripe charged, never negative
	Created   time.Time    `json:"created"`
}

// StripePayout is one transfer from Stripe to the client's bank.
type StripePayout struct {
	ID      string       `json:"id"`
	Amount  money.Micros `json:"amount"`
	Created time.Time    `json:"created"`
	Arrives time.Time    `json:"arrives"` // when Stripe expects the bank to receive it
}

// BankLine is one line of the uploaded bank statement.
type BankLine struct {
	ID          string       `json:"id"`
	Description string       `json:"description"`
	Amount      money.Micros `json:"amount"`
	Date        time.Time    `json:"date"`
}

// Entry is one line in the QuickBooks account that holds Stripe money. Money
// coming in is positive. Fees, refunds, disputes and payouts are negative.
type Entry struct {
	ID        string       `json:"id"`
	Kind      Kind         `json:"kind"`
	Reference string       `json:"reference"`
	Amount    money.Micros `json:"amount"`
	Date      time.Time    `json:"date"`
}

// Month is everything needed to check one client's books.
type Month struct {
	Client   string         `json:"client"`
	Currency string         `json:"currency"`
	Start    time.Time      `json:"start"`
	End      time.Time      `json:"end"`   // the first moment after the month
	Items    []StripeItem   `json:"items"` // includes earlier items paid out this month
	Payouts  []StripePayout `json:"payouts"`
	Bank     []BankLine     `json:"bank"`
	Entries  []Entry        `json:"entries"`
}

// Contains reports whether t falls inside the month.
func (m Month) Contains(t time.Time) bool {
	return !t.Before(m.Start) && t.Before(m.End)
}
