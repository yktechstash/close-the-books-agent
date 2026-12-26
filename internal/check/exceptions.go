package check

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Type says what is wrong.
type Type string

const (
	Duplicate   Type = "duplicate"    // entered again after it was already matched
	AfterFees   Type = "after_fees"   // a sale entered as what was left after the fee
	WrongAmount Type = "wrong_amount" // the reference is right but the amount is not
	Missing     Type = "missing"      // in Stripe but not in the books
	Unexpected  Type = "unexpected"   // in the books but not in Stripe
	Unclear     Type = "unclear"      // records that may belong together, without proof

	NotReceived    Type = "not_received"    // a payout the bank never got
	UnknownDeposit Type = "unknown_deposit" // a Stripe deposit that no payout explains
)

// Types lists every type of exception.
var Types = []Type{Duplicate, AfterFees, WrongAmount, Missing, Unexpected, Unclear, NotReceived, UnknownDeposit}

// AtBank reports whether the problem is between Stripe and the bank. All others
// are between Stripe and the books.
func (t Type) AtBank() bool { return t == NotReceived || t == UnknownDeposit }

// Exception is a difference that a person needs to look at. Its ID covers what
// it says, so a decision about one version never applies to a changed one.
type Exception struct {
	ID       string        `json:"id"`
	Type     Type          `json:"type"`
	Expected []books.Entry `json:"expected"`
	Actual   []books.Entry `json:"actual"`
	Effect   money.Micros  `json:"effect"` // how far it moves the books from what they should say
	Fix      *Fix          `json:"fix"`    // nil when only a person can tell what is right
}

// Fix is a proposed change to the books.
type Fix struct {
	Remove []books.Entry `json:"remove"`
	Add    []books.Entry `json:"add"`
}

// newException gives an exception its ID, such as "missing:re_1@5f0c21ab". The
// part before the @ names the problem and stays the same when details change.
func newException(t Type, expected, actual []books.Entry, effect money.Micros, fix *Fix) Exception {
	h := fnv.New32a()
	for _, side := range [][]books.Entry{expected, actual} {
		for _, e := range side {
			fmt.Fprintf(h, "%q %q %q %d %d;", e.ID, e.Kind, e.Reference, e.Amount, e.Date.UnixMicro())
		}
		fmt.Fprint(h, "|")
	}
	first := slices.Concat(actual, expected)[0]
	return Exception{
		ID:   fmt.Sprintf("%s:%s@%08x", t, first.ID, h.Sum32()),
		Type: t, Expected: expected, Actual: actual, Effect: effect, Fix: fix,
	}
}

// Problem returns the part of the ID that stays the same when details change.
func (e Exception) Problem() string {
	problem, _, _ := strings.Cut(e.ID, "@")
	return problem
}

// Apply returns the entries as they would be after the fix.
func (f Fix) Apply(entries []books.Entry) []books.Entry {
	kept := slices.DeleteFunc(slices.Clone(entries), func(e books.Entry) bool {
		return slices.ContainsFunc(f.Remove, hasID(e.ID))
	})
	return append(kept, f.Add...)
}

func total(entries []books.Entry) money.Micros {
	var sum money.Micros
	for _, e := range entries {
		sum += e.Amount
	}
	return sum
}
