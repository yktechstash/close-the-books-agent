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
		if a.Reference != "" && !slices.ContainsFunc(l.Items, func(i books.StripeItem) bool { return i.Reference == a.Reference }) {
			add("%s is for invoice %s, which is not in Stripe.", a.ID, a.Reference)
		}
	}
	if len(e.Actual) != 1 || len(e.Expected) == 0 || e.Expected[0].Kind != e.Actual[0].Kind {
		add("The books have %d records and Stripe has %d, and nothing proves which belong together.", len(e.Actual), len(e.Expected))
		return
	}
	got, want := e.Actual[0], e.Expected[0]
	if got.Amount != want.Amount || len(slices.DeleteFunc(slices.Clone(e.Expected), func(x books.Entry) bool { return x.Kind != want.Kind })) != 1 {
		add("The amounts alone do not say which records belong together.")
		return
	}
	add("Both are a %s of %s.", got.Kind, l.sum(got.Amount))
	if day(got.Date) == day(want.Date) {
		add("Both are on %s.", day(got.Date))
	} else {
		add("Stripe has it on %s and the books on %s.", day(want.Date), day(got.Date))
	}
	if n := l.sales(want); n > 1 {
		add("Stripe has %d with that amount, so the amount alone proves nothing.", n)
	} else {
		add("Nothing else in Stripe this month has that amount.")
	}
	if got.Reference == "" || want.Reference == "" || got.Reference == want.Reference {
		return
	}
	c.Next = fmt.Sprintf("Ask whether invoice %s should be %s.", got.Reference, want.Reference)
	c.Question = fmt.Sprintf("Stripe shows a %s of %s for invoice %s on %s. Your books have the same amount under invoice %s. Are they the same %s?",
		want.Kind, l.sum(want.Amount), want.Reference, day(want.Date), got.Reference, want.Kind)
}

// sales counts what Stripe has of the same kind and amount.
func (l look) sales(e books.Entry) (n int) {
	for _, i := range l.Items {
		if i.Kind == e.Kind && i.Gross == e.Amount {
			n++
		}
	}
	return n
}

// notReceived looks into a payout that the bank does not show.
func (l look) notReceived(c *Case, add func(string, ...any), want books.Entry) {
	add("Stripe expected %s (%s) to arrive by %s.", l.sum(want.Amount), want.ID, day(want.Date))
	var last books.BankLine
	for _, b := range l.Bank {
		if b.Date.After(last.Date) {
			last = b
		}
	}
	if last.Date.Before(want.Date) {
		if last.ID != "" {
			add("The bank statement ends on %s, before it was due.", day(last.Date))
		}
		c.Next = "Upload a newer bank statement first."
		return
	}
	add("The bank statement goes on to %s and has no deposit of that amount.", day(last.Date))
	if c.Early {
		c.Next = "Wait, because it is only just due."
		return
	}
	c.Next = "Ask the client to look for it, and check in Stripe whether the payout failed."
	c.Question = fmt.Sprintf("Stripe sent you %s, due on %s, but your bank statement does not show it. Can you check whether it arrived, perhaps in another account?", l.sum(want.Amount), day(want.Date))
}
