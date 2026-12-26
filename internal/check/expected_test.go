package check

import (
	"testing"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

func day(d int) time.Time { return time.Date(2026, time.November, d, 12, 0, 0, 0, time.UTC) }

func usd(s string) money.Micros {
	m, err := money.Parse(s)
	if err != nil {
		panic(err)
	}
	return m
}

// november is a month with one payout: three sales, their fees, and a refund.
func november() books.Month {
	item := func(id string, kind books.Kind, ref, gross, fee string) books.StripeItem {
		return books.StripeItem{ID: id, Kind: kind, Reference: ref, PayoutID: "po_1", Gross: usd(gross), Fee: usd(fee), Created: day(2)}
	}
	return books.Month{
		Client: "Example", Currency: "USD",
		Start: time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
		Items: []books.StripeItem{
			item("ch_1", books.Sale, "1041", "500", "14.80"),
			item("ch_2", books.Sale, "1042", "300", "9.00"),
			item("ch_3", books.Sale, "1043", "400", "11.90"),
			item("re_1", books.Refund, "1029", "-50", "0"),
		},
		Payouts: []books.StripePayout{{ID: "po_1", Amount: usd("1114.30"), Created: day(4), Arrives: day(6)}},
	}
}

func TestExpected(t *testing.T) {
	m := november()
	for _, outside := range []time.Time{m.Start.Add(-time.Second), m.End} {
		m.Items = append(m.Items, books.StripeItem{ID: "ch_old", Kind: books.Sale, Gross: usd("9"), Created: outside})
		m.Payouts = append(m.Payouts, books.StripePayout{ID: "po_old", Amount: usd("9"), Created: outside})
	}
	m.Items[0].Created = m.Start
	got := Expected(m)
	if len(got) != 8 {
		t.Fatalf("got %d expected entries, want 4 items, 3 fees and 1 payout", len(got))
	}
	var balance money.Micros
	for _, e := range got {
		balance += e.Amount
	}
	if balance != 0 {
		t.Errorf("everything was paid out, but %s is left", balance)
	}
}

func TestVerify(t *testing.T) {
	m := november()
	if err := Verify(m); err != nil {
		t.Error(err)
	}
	m.Items = m.Items[1:]
	if Verify(m) == nil {
		t.Error("a payout with a missing item was accepted")
	}
	m = november()
	m.Entries = []books.Entry{{ID: "q"}, {ID: "q"}}
	if Verify(m) == nil {
		t.Error("two entries with the same ID were accepted")
	}
	m = november()
	m.Payouts = nil
	if Verify(m) == nil {
		t.Error("items from an unknown payout were accepted")
	}
}
