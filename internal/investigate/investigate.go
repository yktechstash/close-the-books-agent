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
	Title    string       `json:"title"`
	Parts    []Part       `json:"parts"`    // the exceptions
	Effect   money.Micros `json:"effect"`   // how far they move the books together
	Evidence []string     `json:"evidence"` // what the records show
	Next     string       `json:"next"`     // what it suggests that a person does
	Question string       `json:"question"` // a draft for the client, when only they can tell
	Early    bool         `json:"early"`    // still within Grace, so it may solve itself
}

// Part is one exception in a case. Its ID changes with its details, and even its
// type can change, but the records behind it stay.
type Part struct {
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Effect  money.Micros `json:"effect"`
	Records []string     `json:"records"`
}

func part(e check.Exception) Part {
	p := Part{ID: e.ID, Title: explain.Plain(e).Title, Effect: e.Effect}
	for _, r := range slices.Concat(e.Expected, e.Actual) {
		id := r.ID
		if e.Type.AtBank() {
			id = "bank:" + id // the books can be wrong about the same payout, and that is another problem
		}
		p.Records = append(p.Records, id)
	}
	return p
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
			c.Parts = append(c.Parts, part(e))
			c.Effect += e.Effect
			c.Early = c.Early && early(e, now)
		}
		look{m, r, now}.into(&c, all)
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
	report check.Report
	now    time.Time
}

func (l look) sum(a money.Micros) string { return l.Currency + " " + a.Abs().String() }

func (l look) day(t time.Time) string { return t.In(l.Start.Location()).Format("2 January") }

// alike returns what the books should have of an amount, whatever its sign.
func (l look) alike(a money.Micros) (out []books.Entry) {
	for _, e := range check.Expected(l.Month) {
		if e.Amount.Abs() == a.Abs() {
			out = append(out, e)
		}
	}
	return out
}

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
				add("%s already records the same %s of %s, on %s.", o.ID, o.Kind, l.sum(o.Amount), l.day(o.Date))
			}
		}
		c.Next = "Approve the fix, which removes the extra entry."
		if got.Kind == books.Sale {
			c.Next = "Approve the fix, unless the customer paid again outside Stripe."
		}
		for _, o := range l.alike(got.Amount) {
			if o.Kind == got.Kind && !slices.ContainsFunc(l.report.Matches, func(m check.Match) bool { return m.Expected.ID == o.ID }) {
				add("Stripe also has a %s of that amount that is not matched yet (%s).", o.Kind, o.ID)
				c.Next = "Settle that one first, because this entry may belong to it."
			}
		}
	case check.Missing:
		for _, x := range all {
			add("Stripe has a %s of %s on %s (%s), and nothing in the books matches it.", x.Expected[0].Kind, l.sum(x.Expected[0].Amount), l.day(x.Expected[0].Date), x.Expected[0].ID)
		}
		c.Next = "Approve the fix, which adds it to the books."
		if c.Early {
			c.Next = "Wait, because it is recent and may still be entered."
		}
	case check.WrongAmount:
		if (want.Amount > 0) != (got.Amount > 0) {
			add("Stripe has %s %s, but %s records it as %s.", l.sum(want.Amount), way(want.Amount), got.ID, l.sum(got.Amount)+" "+way(got.Amount))
			c.Next = "Approve the fix."
			break
		}
		add("Stripe has %s and %s has %s, so they are %s apart.", l.sum(want.Amount), got.ID, l.sum(got.Amount), l.sum(want.Amount-got.Amount))
		c.Next = "Approve the fix, unless part of it was paid outside Stripe."
	case check.Unclear:
		l.unclear(c, add, e)
	case check.NotReceived:
		l.notReceived(c, add, want)
	case check.Unexpected:
		l.unexpected(c, add, got)
	case check.UnknownDeposit:
		l.deposit(c, add, got)
	}
}

func way(a money.Micros) string {
	if a < 0 {
		return "going out"
	}
	return "coming in"
}

// hold replaces advice to approve a fix that the check has withdrawn.
func hold(c *Case, all []check.Exception) {
	offers := all[0].Type == check.AfterFees || all[0].Type == check.WrongAmount || all[0].Type == check.Missing
	if offers && !c.Early && slices.ContainsFunc(all, func(e check.Exception) bool { return e.Fix == nil }) {
		c.Next = "Settle the unexplained entries first, because one of them may already be this."
	}
}
