package investigate

import (
	"fmt"
	"slices"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
)

// unclear compares records that may be the same money.
func (l look) unclear(c *Case, add func(string, ...any), e check.Exception) {
	c.Next = "Compare the records and ask the client."
	for _, a := range e.Actual {
		known := func(i books.StripeItem) bool { return i.Reference == a.Reference }
		if a.Reference != "" && a.Kind != books.Payout && !slices.ContainsFunc(l.Items, known) {
			add("%s is for invoice %s, which is not in this month's Stripe records.", a.ID, a.Reference)
		}
	}
	add("This involves %s in the books and %s in Stripe.", count(len(e.Actual), "entry", "entries"), count(len(e.Expected), "record", "records"))
	if len(e.Actual) != 1 || len(e.Expected) == 0 {
		return
	}
	got, want := e.Actual[0], e.Expected[0]
	fee := func(x books.Entry) bool { return x.ID == want.ID+"/fee" }
	if got.Amount != want.Amount || got.Kind != want.Kind || len(slices.DeleteFunc(slices.Clone(e.Expected), fee)) != 1 {
		return
	}
	add("Both are a %s of %s.", got.Kind, l.sum(got.Amount))
	if l.day(got.Date) == l.day(want.Date) {
		add("Both are on %s.", l.day(got.Date))
	} else {
		add("Stripe has it on %s and the books on %s.", l.day(want.Date), l.day(got.Date))
	}
	if n := len(l.alike(want.Amount)); n > 1 {
		add("Stripe has %d records with that amount, so the amount alone proves nothing.", n)
	} else {
		add("Nothing else in this month's Stripe records has that amount.")
	}
	if got.Kind == books.Payout || got.Reference == "" || want.Reference == "" || got.Reference == want.Reference {
		return
	}
	c.Next = fmt.Sprintf("Ask whether invoice %s should be %s.", got.Reference, want.Reference)
	c.Question = fmt.Sprintf("Stripe shows a %s of %s for invoice %s on %s. Your books have the same amount under invoice %s. Are they the same %s?",
		want.Kind, l.sum(want.Amount), want.Reference, l.day(want.Date), got.Reference, want.Kind)
}

// notReceived looks into a payout that the bank does not show.
func (l look) notReceived(c *Case, add func(string, ...any), want books.Entry) {
	add("Stripe expected %s (%s) to arrive by %s.", l.sum(want.Amount), want.ID, l.day(want.Date))
	var last books.BankLine
	for _, b := range l.Bank {
		if b.Date.After(last.Date) {
			last = b
		}
		used := slices.ContainsFunc(l.report.BankMatches, func(m check.Match) bool { return m.Actual.ID == b.ID })
		if b.Amount == want.Amount && !used {
			add("The bank has the same amount on %s, but nothing on that line proves it is this payout.", l.day(b.Date))
			c.Next = "Check whether that bank line is this payout."
		}
	}
	switch {
	case c.Next != "":
	case last.Date.Before(want.Date.AddDate(0, 0, check.Window)):
		if last.ID != "" {
			add("The last line on the bank statement is from %s, which is too early to be sure.", l.day(last.Date))
		}
		c.Next = "Upload a newer bank statement first."
	case c.Early:
		c.Next = "Wait, because it is only just due."
	default:
		add("The bank statement goes on to %s, and no line with that amount is left over.", l.day(last.Date))
		c.Next = "Ask the client to look for it, and check in Stripe whether the payout failed."
		if want.Amount > 0 {
			c.Question = fmt.Sprintf("Stripe sent you %s, due on %s, but we could not find it on your bank statement. Can you check whether it arrived, perhaps in another account?", l.sum(want.Amount), l.day(want.Date))
		}
	}
}

// deposit looks into money from Stripe that no payout explains.
func (l look) deposit(c *Case, add func(string, ...any), got books.Entry) {
	add("The bank has %s from Stripe %s on %s.", l.sum(got.Amount), way(got.Amount), l.day(got.Date))
	for _, p := range l.Payouts {
		if p.Amount == got.Amount {
			add("Payout %s has the same amount and was due on %s.", p.ID, l.day(p.Arrives))
			c.Next = "Check whether it is that payout, or a second copy of it."
		}
	}
	if c.Next != "" {
		return
	}
	add("None of this month's payouts has that amount.")
	c.Next = "Ask the client whether there is another Stripe account."
	if got.Amount > 0 {
		c.Question = fmt.Sprintf("Your bank shows %s from Stripe on %s that we could not find in your Stripe account. Do you have another one?", l.sum(got.Amount), l.day(got.Date))
	}
}

// unexpected looks into an entry that the check could not tie to Stripe.
func (l look) unexpected(c *Case, add func(string, ...any), got books.Entry) {
	add("%s has a %s of %s on %s.", got.ID, got.Kind, l.sum(got.Amount), l.day(got.Date))
	if like := l.alike(got.Amount); len(like) > 0 {
		for _, e := range like {
			add("Stripe has a %s of that amount on %s (%s).", e.Kind, l.day(e.Date), e.ID)
		}
		c.Next = "Check whether it was entered twice or under the wrong kind."
		return
	}
	add("Nothing in this month's Stripe records has that amount.")
	c.Next = "Ask the client where it came from."
	c.Question = fmt.Sprintf("Your books show a %s of %s on %s that we could not find in Stripe. Was it paid another way?", got.Kind, l.sum(got.Amount), l.day(got.Date))
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
