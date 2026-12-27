package sample

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// Bakery returns a client that gets new invented records every day, for the
// month that now is in. A day's records are always the same.
func Bakery(now time.Time) books.Month {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	m := books.Month{
		Client: "Corner Bakery " + start.Format("January"), Currency: "USD", Start: start, End: start.AddDate(0, 1, 0),
	}
	return Bake(m, now)
}

// Bake adds the records of every day since the last one in m. Fixes and other
// changes that people made to the books stay.
func Bake(m books.Month, now time.Time) books.Month {
	from, until := 1, now.UTC().Day()
	if now.Before(m.Start) {
		return m
	}
	if !now.Before(m.End) {
		until = m.End.AddDate(0, 0, -1).Day()
	}
	for _, i := range m.Items {
		from = max(from, i.Created.Day()+1)
	}
	m.Entries = append([]books.Entry(nil), m.Entries...)
	for day := from; day <= until; day++ {
		for _, e := range enter(m.Start, day) {
			// A fix has the ID of its Stripe record. The bakery sees that one and does not enter it again.
			fix := strings.TrimPrefix(e.ID, "qb_")
			if !slices.ContainsFunc(m.Entries, func(old books.Entry) bool { return old.ID == fix }) {
				m.Entries = append(m.Entries, e)
			}
		}
	}
	m.Items, m.Payouts, m.Bank = nil, nil, nil
	for day := 1; day <= until; day++ {
		m.Items = append(m.Items, sell(m.Start, day)...)
		if day%7 != 1 || day == 1 {
			continue
		}
		// Once a week, Stripe pays out the seven days before.
		p := payout(m.Start, day)
		for i := range m.Items {
			if d := m.Items[i].Created.Day(); d >= day-7 && d < day {
				m.Items[i].PayoutID = p.ID
			}
		}
		m.Payouts = append(m.Payouts, p)
		if p.Arrives.Day() <= until && p.Arrives.Before(m.End) {
			m.Bank = append(m.Bank, books.BankLine{ID: "bank_" + p.ID, Description: "STRIPE TRANSFER " + p.ID, Amount: p.Amount, Date: p.Arrives})
		}
	}
	return m
}

// sell returns the four sales of a day.
func sell(start time.Time, day int) (out []books.StripeItem) {
	r := rand.New(rand.NewPCG(uint64(start.Unix()), uint64(day)))
	for i := 1; i <= 4; i++ {
		cents := 1500 + r.Int64N(30_000)
		out = append(out, books.StripeItem{
			ID: fmt.Sprintf("ch_%d_%d", day, i), Kind: books.Sale, Reference: fmt.Sprint(5000 + 10*day + i),
			Gross: usd(cents), Fee: usd((cents*29+500)/1000 + 30), Created: start.AddDate(0, 0, day-1).Add(time.Duration(8+i) * time.Hour),
		})
	}
	return out
}

func payout(start time.Time, day int) books.StripePayout {
	at := start.AddDate(0, 0, day-1)
	p := books.StripePayout{ID: fmt.Sprintf("po_%d", day), Created: at, Arrives: at.AddDate(0, 0, 2)}
	for d := day - 7; d < day; d++ {
		for _, i := range sell(start, d) {
			p.Amount += i.Gross - i.Fee
		}
	}
	return p
}

// enter returns what the bakery enters in its books on a day, mistakes included.
func enter(start time.Time, day int) (out []books.Entry) {
	add := func(i books.StripeItem, amount, fee bool) {
		e := books.Entry{ID: "qb_" + i.ID, Kind: books.Sale, Reference: i.Reference, Amount: i.Gross, Date: i.Created}
		if !fee {
			e.Amount -= i.Fee
		}
		if !amount {
			e.Amount += usd(900)
		}
		out = append(out, e)
		if fee {
			out = append(out, books.Entry{ID: e.ID + "/fee", Kind: books.Fee, Reference: i.Reference, Amount: -i.Fee, Date: i.Created})
		}
	}
	for n, i := range sell(start, day) {
		switch {
		case n == 0 && day%5 == 3: // forgotten
		case n == 1 && day%7 == 4: // entered two days later, so it solves itself
		case n == 2 && day%5 == 0:
			add(i, true, false) // after fees
		case n == 3 && day%5 == 4:
			add(i, false, true) // the wrong amount
		default:
			add(i, true, true)
		}
	}
	if day > 2 && (day-2)%7 == 4 {
		add(sell(start, day-2)[1], true, true)
	}
	if day%5 == 2 { // entered twice
		again := out[0]
		again.ID += "_again"
		out = append(out, again)
	}
	if day%7 == 1 && day > 1 {
		p := payout(start, day)
		out = append(out, books.Entry{ID: "qb_" + p.ID, Kind: books.Payout, Reference: p.ID, Amount: -p.Amount, Date: p.Created})
	}
	return out
}
