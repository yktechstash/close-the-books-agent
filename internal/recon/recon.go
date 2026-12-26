// Package recon follows every record through its reconciliation. Each one has a
// state from the firm's flow. The check moves it when it finds something new,
// and people move the records behind a problem.
package recon

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/flow"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Record is one line being reconciled. Its ID says where it comes from, such as
// "books/stripe:ch_12" or "bank/statement:line_3".
type Record struct {
	ID        string       `json:"id"`
	Kind      books.Kind   `json:"kind"`
	Reference string       `json:"reference"`
	Amount    money.Micros `json:"amount"`
	State     string       `json:"state"`
	Found     string       `json:"found"`               // what the last check said about it
	Exception string       `json:"exception,omitempty"` // the problem it is part of
}

// Change is one record entering a state because of a check.
type Change struct{ Record, Found, From, To string }

// Board holds every record of one month end.
type Board struct {
	flows   flows.Set
	Records []Record
}

// NewBoard returns an empty board that uses a firm's flows.
func NewBoard(set flows.Set) *Board { return &Board{flows: set} }

// sighting is what a check says about one record.
type sighting struct {
	id        string
	entry     books.Entry
	found     string
	exception string
}

// Update takes in a new check. A record moves only when the check says something
// new about it, so work under way on an unchanged problem keeps its state.
func (b *Board) Update(r check.Report) ([]Change, error) {
	var changes []Change
	all, seen := b.sightings(r), map[string]bool{}
	for _, s := range all {
		seen[s.id] = true
	}
	for _, old := range b.Records {
		if !seen[old.ID] {
			gone := books.Entry{Kind: old.Kind, Reference: old.Reference, Amount: old.Amount}
			all = append(all, sighting{old.ID, gone, flow.Removed, ""})
		}
	}
	for _, s := range all {
		f := b.flow(s.id)
		i := b.index(s.id)
		if i < 0 {
			i = len(b.Records)
			b.Records = append(b.Records, Record{ID: s.id, State: f.Start})
		}
		old := b.Records[i]
		if old.Found == s.found && old.Exception == s.exception {
			continue
		}
		to, err := f.Check(old.State, s.found)
		if err != nil {
			return nil, err
		}
		b.Records[i] = Record{s.id, s.entry.Kind, s.entry.Reference, s.entry.Amount, to, s.found, s.exception}
		changes = append(changes, Change{s.id, s.found, old.State, to})
	}
	return changes, nil
}

// sightings lists what a check says about each record, in the report's order.
func (b *Board) sightings(r check.Report) []sighting {
	var out []sighting
	matched := func(matches []check.Match, expected, actual string) {
		for _, m := range matches {
			out = append(out, sighting{expected + m.Expected.ID, m.Expected, flow.Matched, ""})
			// The other half gets its own record only if it was a problem before.
			if id := actual + m.Actual.ID; b.index(id) >= 0 {
				out = append(out, sighting{id, m.Actual, flow.Matched, ""})
			}
		}
	}
	matched(r.Matches, inStripe, inBooks)
	matched(r.BankMatches, sent, received)
	for _, e := range r.InTransit {
		out = append(out, sighting{sent + e.ID, e, flow.InTransit, ""})
	}
	for _, x := range r.Exceptions {
		expected, actual := inStripe, inBooks
		if x.Type.AtBank() {
			expected, actual = sent, received
		}
		for _, e := range x.Expected {
			out = append(out, sighting{expected + e.ID, e, string(x.Type), x.ID})
		}
		for _, e := range x.Actual {
			out = append(out, sighting{actual + e.ID, e, string(x.Type), x.ID})
		}
	}
	return out
}

// State returns where a problem stands. Its records always share one state,
// because they enter it together and every move takes them all.
func (b *Board) State(exceptionID string) string {
	i := slices.IndexFunc(b.Records, func(r Record) bool { return r.Exception == exceptionID })
	if i < 0 {
		return ""
	}
	return b.Records[i].State
}

// Move takes every record behind a problem to the state a person's move leads to.
// After a fix, the next check has to speak for each record again. If the problem
// is still there, it is raised once more instead of counting as fixed.
func (b *Board) Move(x check.Exception, move string) error {
	for i, r := range b.Records {
		if r.Exception != x.ID {
			continue
		}
		to, err := b.flows.For(x.Type).Fire(r.State, move)
		if err != nil {
			return err
		}
		b.Records[i].State = to
		if m, _ := b.flows.For(x.Type).Find(r.State, move); m.Does == flow.ApplyFix {
			b.Records[i].Found = ""
		}
	}
	return nil
}

// Where a record comes from, as the start of its ID.
const (
	bank     = "bank/"
	inStripe = "books/stripe:"
	inBooks  = "books/quickbooks:"
	sent     = bank + "stripe:"
	received = bank + "statement:"
)

// flow returns the state machine a record belongs to.
func (b *Board) flow(id string) flow.Flow {
	if strings.HasPrefix(id, bank) {
		return b.flows.Bank
	}
	return b.flows.Books
}

func (b *Board) index(id string) int {
	return slices.IndexFunc(b.Records, func(r Record) bool { return r.ID == id })
}

// Summary counts the records in each state, such as "179 Matched, 4 Needs review".
func (b *Board) Summary() string {
	var states []string
	count := map[string]int{}
	for _, r := range b.Records {
		if count[r.State] == 0 {
			states = append(states, r.State)
		}
		count[r.State]++
	}
	for i, s := range states {
		states[i] = fmt.Sprintf("%d %s", count[s], s)
	}
	return strings.Join(states, ", ")
}
