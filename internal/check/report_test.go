package check

import (
	"slices"
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

func TestRunBank(t *testing.T) {
	for name, c := range map[string]struct {
		line       books.BankLine
		arrives    int
		exceptions []Type
		inTransit  int
	}{
		"named payout":          {books.BankLine{Description: "STRIPE TRANSFER po_1", Amount: usd("1114.30"), Date: day(20)}, 6, nil, 0},
		"no name, close date":   {books.BankLine{Description: "Stripe payments", Amount: usd("1114.30"), Date: day(7)}, 6, nil, 0},
		"not a Stripe deposit":  {books.BankLine{Description: "RENT", Amount: usd("1114.30"), Date: day(6)}, 6, []Type{NotReceived}, 0},
		"wrong amount":          {books.BankLine{Description: "STRIPE po_1", Amount: usd("1114.31"), Date: day(6)}, 6, []Type{NotReceived, UnknownDeposit}, 0},
		"punctuation":           {books.BankLine{Description: "STRIPE (po_1).", Amount: usd("1114.30"), Date: day(20)}, 6, nil, 0},
		"due after the month":   {books.BankLine{}, 31, nil, 1},
		"due before the month":  {books.BankLine{}, 0, nil, 0},
		"banked after a delay":  {books.BankLine{Description: "STRIPE po_1", Amount: usd("1114.30"), Date: day(1)}, 0, nil, 0},
		"3 days before the end": {books.BankLine{}, 28, nil, 1},
		"4 days before the end": {books.BankLine{}, 27, []Type{NotReceived}, 0},
	} {
		m := november()
		m.Entries = Expected(m)
		m.Payouts[0].Arrives = day(c.arrives)
		c.line.ID = "bank_1"
		m.Bank = []books.BankLine{c.line}
		r, err := Run(m)
		if err != nil {
			t.Fatal(name, err)
		}
		var types []Type
		for _, e := range r.Exceptions {
			types = append(types, e.Type)
		}
		if len(types) != len(c.exceptions) || len(r.InTransit) != c.inTransit {
			t.Errorf("%s: got %v and %d in transit, want %v and %d", name, types, len(r.InTransit), c.exceptions, c.inTransit)
			continue
		}
		for i := range types {
			if types[i] != c.exceptions[i] {
				t.Errorf("%s: got %v, want %v", name, types, c.exceptions)
			}
		}
	}
}

func TestInTransitStopsAtTheMonthEnd(t *testing.T) {
	m := november()
	m.Items = append(m.Items,
		books.StripeItem{ID: "in", Kind: books.Sale, Gross: usd("9"), Created: m.End.Add(-1)},
		books.StripeItem{ID: "out", Kind: books.Sale, Gross: usd("9"), Created: m.End})
	r, err := Run(m)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range r.InTransit {
		ids = append(ids, e.ID)
	}
	if !slices.Equal(ids, []string{"in"}) {
		t.Errorf("in transit: %v, want only the sale from November", ids)
	}
}

func TestRunRefusesIncompleteData(t *testing.T) {
	m := november()
	m.Items = m.Items[:2]
	if _, err := Run(m); err == nil {
		t.Error("incomplete Stripe data was accepted")
	}
}
