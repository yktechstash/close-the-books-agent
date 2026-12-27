// Package investigate looks into the exceptions of a check the way a bookkeeper
// would before bringing them up. It only reads. Everything it says comes from
// the records, so it cannot make up an amount.
package investigate

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Grace is how long something may be missing before anyone hears about it.
const Grace = 3 * 24 * time.Hour

// Case is one or more exceptions with the same cause.
type Case struct {
	Title      string       `json:"title"`
	Exceptions []string     `json:"exceptions"` // their IDs
	Effect     money.Micros `json:"effect"`     // how far they move the books together
	Evidence   []string     `json:"evidence"`   // what the records show
	Next       string       `json:"next"`       // what it suggests that a person does
	Question   string       `json:"question"`   // a draft for the client, when only they can tell
	Early      bool         `json:"early"`      // still within Grace, so it may solve itself
}

// Look sorts the exceptions of a check into cases and collects the evidence.
func Look(m books.Month, r check.Report, now time.Time) []Case {
	var order []string
	groups := map[string][]check.Exception{}
	for _, e := range r.Exceptions {
		k := cause(e)
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], e)
	}
	var out []Case
	for _, k := range order {
		all := groups[k]
		c := Case{Title: explain.Plain(all[0]).Title, Early: true}
		for _, e := range all {
			c.Exceptions = append(c.Exceptions, e.ID)
			c.Effect += e.Effect
			c.Early = c.Early && early(e, now)
		}
		look{m, now}.into(&c, all)
		hold(&c, all)
		out = append(out, c)
	}
	return out
}

// cause is the same for exceptions that one mistake explains.
func cause(e check.Exception) string {
	switch e.Type {
	case check.AfterFees:
		return string(e.Type) // one habit
	case check.Missing:
		id, _, _ := strings.Cut(e.Expected[0].ID, "/") // an item and its fee
		return "missing:" + id
	}
	return e.ID
}

func early(e check.Exception, now time.Time) bool {
	return (e.Type == check.Missing || e.Type == check.NotReceived) && now.Before(e.Expected[0].Date.Add(Grace))
}

type look struct {
	books.Month
	now time.Time
}

func (l look) sum(a money.Micros) string { return l.Currency + " " + a.Abs().String() }

func (l look) into(c *Case, all []check.Exception) {
	add := func(format string, args ...any) { c.Evidence = append(c.Evidence, fmt.Sprintf(format, args...)) }
	e := all[0]
	var want, got books.Entry
	if len(e.Expected) > 0 {
		want = e.Expected[0]
	}
	if len(e.Actual) > 0 {
		got = e.Actual[0]
	}
	switch e.Type {
	case check.AfterFees:
		if len(all) > 1 {
			c.Title = fmt.Sprintf("%d sales entered after fees", len(all))
		}
		for _, x := range all {
			add("%s shows %s, which is the sale of %s less Stripe's fee of %s.", x.Actual[0].ID, l.sum(x.Actual[0].Amount), l.sum(x.Expected[0].Amount), l.sum(x.Expected[1].Amount))
		}
		c.Next = "Approve each fix, and ask whoever enters these sales to use the full amount."
	case check.Duplicate:
		for _, o := range l.Entries {
			if o.ID != got.ID && o.Kind == got.Kind && o.Amount == got.Amount && o.Reference == got.Reference {
				add("%s already records the same %s of %s, on %s.", o.ID, o.Kind, l.sum(o.Amount), day(o.Date))
			}
		}
		add("Stripe has no second one that is missing from the books.")
		c.Next = "Remove the extra entry, unless the customer paid again outside Stripe."
	case check.Missing:
		for _, x := range all {
			add("Stripe has a %s of %s on %s (%s), and nothing in the books matches it.", x.Expected[0].Kind, l.sum(x.Expected[0].Amount), day(x.Expected[0].Date), x.Expected[0].ID)
		}
		c.Next = "Approve the fix, which adds it to the books."
		if c.Early {
			c.Next = "Wait, because it is recent and may still be entered."
		}
	case check.WrongAmount:
		add("Stripe has %s and %s has %s, so they are %s apart.", l.sum(want.Amount), got.ID, l.sum(got.Amount), l.sum(want.Amount-got.Amount))
		c.Next = "Approve the fix, unless part of it was paid outside Stripe."
	case check.Unclear:
		l.unclear(c, add, e)
	case check.NotReceived:
		l.notReceived(c, add, want)
	case check.Unexpected:
		near := slices.ContainsFunc(l.Items, func(i books.StripeItem) bool { return i.Gross == got.Amount })
		add("%s has a %s of %s on %s.", got.ID, got.Kind, l.sum(got.Amount), day(got.Date))
		if !near {
			add("Nothing in Stripe this month has that amount.")
		}
		c.Next = "Ask the client where it came from."
		c.Question = fmt.Sprintf("Your books show a %s of %s on %s that Stripe has no record of. Was it paid another way?", got.Kind, l.sum(got.Amount), day(got.Date))
	case check.UnknownDeposit:
		add("The bank has %s on %s, and no Stripe payout has that amount.", l.sum(got.Amount), day(got.Date))
		c.Next = "Ask the client whether there is another Stripe account."
		c.Question = fmt.Sprintf("Your bank shows %s from Stripe on %s that is not in the Stripe account we see. Do you have another Stripe account?", l.sum(got.Amount), day(got.Date))
	}
}

// hold replaces advice to approve a fix that the check has withdrawn.
func hold(c *Case, all []check.Exception) {
	offers := all[0].Type == check.AfterFees || all[0].Type == check.WrongAmount || all[0].Type == check.Missing
	if offers && !c.Early && slices.ContainsFunc(all, func(e check.Exception) bool { return e.Fix == nil }) {
		c.Next = "Settle the unexplained entries first, because one of them may already be this."
	}
}

func day(t time.Time) string { return t.Format("2 January") }
