// Package sample invents a bookkeeping firm with three clients. Their books
// contain known mistakes, so the check can be scored against the truth.
package sample

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Case is one client's month and the exceptions that a correct check must find.
type Case struct {
	Month books.Month
	Want  []string // the problems, as Exception.Problem names them
}

// Firm returns the three clients. The result is the same every time.
func Firm() []Case {
	clean := newCase("Juniper Yoga", 1, 24)

	slight := newCase("Harbor Coffee", 2, 60)
	slight.enterTwice("ch_9")
	slight.leaveOut("re_1")

	messy := newCase("Fable Print Shop", 3, 90)
	messy.enterTwice("ch_20")
	messy.enterAfterFees("ch_12")
	messy.enterAfterFees("ch_33")
	messy.leaveOut("re_1")
	messy.leaveOut("dp_1")
	messy.leaveOut("dp_1/fee")
	messy.loseAtBank("po_2")
	messy.mistype("ch_40")

	return []Case{*clean, *slight, *messy}
}

// newCase builds a month in which everything is recorded correctly. It has two
// traps that are not mistakes: twin sales on one day, and money still in transit.
func newCase(client string, seed uint64, sales int) *Case {
	r := rand.New(rand.NewPCG(seed, 0))
	m := books.Month{Client: client, Currency: "USD", Start: date(1), End: date(31)}
	add := func(id string, kind books.Kind, ref string, cents, fee int64, day int) {
		item := books.StripeItem{
			ID: id, Kind: kind, Reference: ref, Gross: usd(cents), Fee: usd(fee), Created: date(day).Add(15 * time.Hour),
		}
		if week := (day-1)/7 + 1; week <= 4 { // sales after the 28th are paid out next month
			item.PayoutID = fmt.Sprintf("po_%d", week)
		}
		m.Items = append(m.Items, item)
	}
	cents := int64(0)
	for i := 1; i <= sales; i++ {
		day := 1 + (i-1)*30/sales
		if i == 6 {
			day = 1 + 4*30/sales // the twin of sale 5
		} else {
			cents = 2000 + r.Int64N(48000)
		}
		add(fmt.Sprintf("ch_%d", i), books.Sale, fmt.Sprint(1000+i), cents, (cents*29+500)/1000+30, day)
	}
	add("re_1", books.Refund, "1003", -1500, 0, 16)
	add("dp_1", books.Dispute, "1004", -int64(m.Items[3].Gross)/10_000, 1500, 18)

	for week := 1; week <= 4; week++ {
		p := books.StripePayout{ID: fmt.Sprintf("po_%d", week), Created: date(7*week + 1), Arrives: date(7*week + 3)}
		for _, item := range m.Items {
			if item.PayoutID == p.ID {
				p.Amount += item.Gross - item.Fee
			}
		}
		m.Payouts = append(m.Payouts, p)
		if p.Arrives.Before(m.End) {
			m.Bank = append(m.Bank, books.BankLine{
				ID: "bank_" + p.ID, Description: "STRIPE TRANSFER " + p.ID, Amount: p.Amount, Date: p.Arrives,
			})
		}
	}
	m.Bank = append(m.Bank, books.BankLine{ID: "bank_rent", Description: "RENT", Amount: -usd(180000), Date: date(3)})
	for i, e := range check.Expected(m) {
		e.ID = "qb_" + e.ID
		if e.Kind == books.Sale && i%10 == 0 {
			e.Reference = "" // people often forget the invoice number
		}
		m.Entries = append(m.Entries, e)
	}
	return &Case{Month: m}
}

func (c *Case) enterTwice(id string) {
	again := c.Month.Entries[c.find(id)]
	again.ID += "_again"
	c.Month.Entries = append(c.Month.Entries, again)
	c.Want = append(c.Want, "duplicate:"+again.ID)
}

func (c *Case) enterAfterFees(id string) {
	fee := c.remove(id + "/fee")
	c.Month.Entries[c.find(id)].Amount += fee.Amount
	c.Want = append(c.Want, "after_fees:qb_"+id)
}

// mistype gives a sale the wrong invoice number, which only a person can confirm.
func (c *Case) mistype(id string) {
	c.Month.Entries[c.find(id)].Reference = "9999"
	c.Want = append(c.Want, "unclear:qb_"+id)
}

func (c *Case) leaveOut(id string) {
	c.remove(id)
	c.Want = append(c.Want, "missing:"+id)
}

func (c *Case) loseAtBank(payout string) {
	c.Month.Bank = slices.DeleteFunc(c.Month.Bank, func(b books.BankLine) bool { return b.ID == "bank_"+payout })
	c.Want = append(c.Want, "not_received:"+payout)
}

func (c *Case) remove(id string) books.Entry {
	i := c.find(id)
	e := c.Month.Entries[i]
	c.Month.Entries = slices.Delete(c.Month.Entries, i, i+1)
	return e
}

func (c *Case) find(id string) int {
	i := slices.IndexFunc(c.Month.Entries, func(e books.Entry) bool { return e.ID == "qb_"+id })
	if i < 0 {
		panic("the sample has no entry " + id)
	}
	return i
}

func date(day int) time.Time { return time.Date(2026, time.November, day, 0, 0, 0, 0, time.UTC) }

func usd(cents int64) money.Micros { return money.Micros(cents * 10_000) }
