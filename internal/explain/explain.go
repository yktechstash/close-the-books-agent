// Package explain puts an exception into words for the person who decides.
package explain

import (
	"fmt"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
)

// Explanation is what a person reads before deciding.
type Explanation struct {
	Title      string `json:"title"`
	Why        string `json:"why"`
	Proposal   string `json:"proposal"`    // empty when there is no fix
	CheckFirst string `json:"check_first"` // what could make the fix wrong
}

// Plain explains an exception with fixed wording. It never adds a fact that is
// not in the exception, and it proposes something only when there is a fix.
func Plain(e check.Exception) Explanation {
	x := describe(e)
	if e.Fix == nil {
		x.Proposal, x.CheckFirst = "", ""
	}
	return x
}

func describe(e check.Exception) Explanation {
	var expected, actual books.Entry
	if len(e.Expected) > 0 {
		expected = e.Expected[0]
	}
	if len(e.Actual) > 0 {
		actual = e.Actual[0]
	}
	switch e.Type {
	case check.Duplicate:
		x := Explanation{
			Title:    "Entered twice: " + name(actual),
			Why:      "Everything Stripe recorded for this already matches other entries in the books.",
			Proposal: fmt.Sprintf("Remove the extra entry of %s.", actual.Amount),
		}
		if actual.Kind == books.Sale {
			x.CheckFirst = "The customer may have paid again by cash or bank transfer."
		}
		return x
	case check.AfterFees:
		return Explanation{
			Title: "Entered after fees: " + name(actual),
			Why: fmt.Sprintf("The sale was %s, but the books show %s, which is what was left after Stripe's fee. "+
				"The total looks right, so sales and fees are both too low.", expected.Amount, actual.Amount),
			Proposal: fmt.Sprintf("Record the full sale of %s and the fee of %s.", expected.Amount, e.Expected[1].Amount.Abs()),
		}
	case check.WrongAmount:
		return Explanation{
			Title:      "Wrong amount: " + name(actual),
			Why:        fmt.Sprintf("Stripe says %s and the books say %s.", expected.Amount, actual.Amount),
			Proposal:   fmt.Sprintf("Change the entry to %s.", expected.Amount),
			CheckFirst: "Part of it may have been paid outside Stripe.",
		}
	case check.Missing:
		return Explanation{
			Title:    "Missing from the books: " + name(expected),
			Why:      fmt.Sprintf("Stripe recorded %s on %s, and nothing in the books matches it.", expected.Amount, expected.Date.Format("2 January")),
			Proposal: fmt.Sprintf("Add the entry for %s.", expected.Amount),
		}
	case check.Unexpected:
		return Explanation{
			Title: "Not in Stripe: " + name(actual),
			Why:   fmt.Sprintf("The books show %s, but Stripe has no record of it.", actual.Amount),
		}
	case check.NotReceived:
		return Explanation{
			Title: "Never reached the bank: " + name(expected),
			Why:   fmt.Sprintf("Stripe sent %s, due on %s, but the bank statement does not show it.", expected.Amount, expected.Date.Format("2 January")),
		}
	case check.UnknownDeposit:
		title, verb := "Unknown deposit from Stripe", "received"
		if actual.Amount < 0 {
			title, verb = "Unknown withdrawal by Stripe", "paid out"
		}
		return Explanation{
			Title: title,
			Why:   fmt.Sprintf("The bank %s %s on %s, and no payout explains it.", verb, actual.Amount.Abs(), actual.Date.Format("2 January")),
		}
	}
	return Explanation{
		Title: "Could not be proven: " + name(actual),
		Why:   fmt.Sprintf("The books have %s. Stripe has %s. They may be the same money, but nothing proves it.", list(e.Actual), list(e.Expected)),
	}
}

func name(e books.Entry) string {
	if e.Reference == "" {
		return fmt.Sprintf("%s of %s", e.Kind, e.Amount.Abs())
	}
	if e.Kind == books.Payout {
		return "payout " + e.Reference
	}
	return fmt.Sprintf("%s on invoice %s", e.Kind, e.Reference)
}

func list(entries []books.Entry) string {
	var parts []string
	for _, e := range entries {
		parts = append(parts, fmt.Sprintf("a %s (%s)", name(e), e.Amount))
	}
	return strings.Join(parts, " and ")
}
