package check

import (
	"strings"
	"time"
	"unicode"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Report is the result of checking one client's month.
type Report struct {
	Client      string        `json:"client"`
	Start       time.Time     `json:"start"`
	End         time.Time     `json:"end"`
	Books       money.Micros  `json:"books"`      // what the entries come to
	Expected    money.Micros  `json:"expected"`   // what they should come to
	Difference  money.Micros  `json:"difference"` // the sum of every exception's effect
	Matches     []Match       `json:"matches"`
	BankMatches []Match       `json:"bank_matches"`
	Exceptions  []Exception   `json:"exceptions"`
	InTransit   []books.Entry `json:"in_transit"` // correct, but not at the bank yet
}

// Run checks a month. It fails when the Stripe data is incomplete, because
// every result would then be unreliable.
func Run(m books.Month) (Report, error) {
	if err := Verify(m); err != nil {
		return Report{}, err
	}
	expected := Expected(m)
	matches, missing, extra := match(expected, m.Entries)
	r := Report{
		Client: m.Client, Start: m.Start, End: m.End,
		Books: total(m.Entries), Expected: total(expected),
		Matches: matches, Exceptions: classify(matches, missing, extra),
	}
	r.Difference = r.Books - r.Expected
	for _, item := range m.Items {
		if item.PayoutID == "" && item.Created.Before(m.End) {
			r.InTransit = append(r.InTransit, books.Entry{
				ID: item.ID, Kind: item.Kind, Reference: item.Reference, Amount: item.Gross - item.Fee, Date: item.Created,
			})
		}
	}
	checkBank(m, &r)
	r.InTransit = byDate(r.InTransit)
	return r, nil
}

// checkBank follows each payout to the bank statement. These exceptions have no
// effect on the books, because the money has already left the Stripe account.
func checkBank(m books.Month, r *Report) {
	var sent, received []books.Entry
	for _, p := range m.Payouts {
		sent = append(sent, books.Entry{ID: p.ID, Kind: books.Payout, Reference: p.ID, Amount: p.Amount, Date: p.Arrives})
	}
	for _, line := range m.Bank {
		if !strings.Contains(strings.ToUpper(line.Description), "STRIPE") {
			continue
		}
		e := books.Entry{ID: line.ID, Kind: books.Payout, Amount: line.Amount, Date: line.Date}
		for _, word := range strings.FieldsFunc(line.Description, notInID) {
			if strings.HasPrefix(word, "po_") {
				e.Reference = word
			}
		}
		received = append(received, e)
	}

	matches, missing, extra := match(sent, received)
	r.BankMatches = matches
	for _, p := range missing {
		// The month before may have received it, and its statement is not here.
		if p.Date.Before(m.Start) {
			continue
		}
		// A bank can take a few days, so a payout due near the month end is not late yet.
		if !p.Date.AddDate(0, 0, Window).Before(m.End) {
			r.InTransit = append(r.InTransit, p)
			continue
		}
		r.Exceptions = append(r.Exceptions, newException(NotReceived, []books.Entry{p}, nil, 0, nil))
	}
	for _, d := range extra {
		r.Exceptions = append(r.Exceptions, newException(UnknownDeposit, nil, []books.Entry{d}, 0, nil))
	}
}

// notInID splits a bank description into words, ignoring punctuation.
func notInID(r rune) bool {
	return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
}
