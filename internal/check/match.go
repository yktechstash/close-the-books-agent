package check

import (
	"cmp"
	"slices"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// window is how many calendar days apart two dates can be and still count as a
// second proof.
const window = 3

// Match is an expected entry and the entry in the books proven to be the same money.
type Match struct {
	Expected books.Entry `json:"expected"`
	Actual   books.Entry `json:"actual"`
}

// match pairs entries that share a kind, an exact amount and a second proof. It
// returns what is left on each side, by date, so input order never matters.
func match(expected, actual []books.Entry) (matches []Match, missing, extra []books.Entry) {
	missing, extra = byDate(expected), byDate(actual)

	// The first proof to try is a shared reference. When an invoice has several
	// identical records only their dates differ, so the closest dates go together.
	var pairs []Match
	for _, e := range missing {
		for _, a := range extra {
			if e.Amount == a.Amount && sameReference(e, a) {
				pairs = append(pairs, Match{e, a})
			}
		}
	}
	slices.SortStableFunc(pairs, func(x, y Match) int { return cmp.Compare(daysApart(x), daysApart(y)) })
	for _, p := range pairs {
		i := slices.IndexFunc(missing, hasID(p.Expected.ID))
		j := slices.IndexFunc(extra, hasID(p.Actual.ID))
		if i >= 0 && j >= 0 {
			matches = append(matches, p)
			missing, extra = without(missing, i), without(extra, j)
		}
	}

	// The second is a close date, and only when neither side has another candidate.
	var unclaimed []books.Entry
	open := missing
	for _, a := range extra {
		forActual := filter(open, func(e books.Entry) bool { return closeInDate(e, a) })
		if len(forActual) == 1 {
			e := forActual[0]
			rivals := filter(extra, func(other books.Entry) bool { return closeInDate(e, other) })
			if len(rivals) == 1 {
				matches = append(matches, Match{e, a})
				missing = without(missing, slices.IndexFunc(missing, hasID(e.ID)))
				continue
			}
		}
		unclaimed = append(unclaimed, a)
	}
	return matches, missing, unclaimed
}

func sameReference(e, a books.Entry) bool {
	return e.Kind == a.Kind && e.Reference != "" && e.Reference == a.Reference
}

// closeInDate reports whether the date alone could link two entries. Two
// different references rule it out.
func closeInDate(e, a books.Entry) bool {
	if e.Kind != a.Kind || e.Amount != a.Amount || (e.Reference != "" && a.Reference != "") {
		return false
	}
	return daysApart(Match{e, a}) <= window
}

// daysApart counts calendar days in UTC, so the time of day never matters.
func daysApart(m Match) int {
	const day = 24 * time.Hour
	return int(m.Expected.Date.UTC().Truncate(day).Sub(m.Actual.Date.UTC().Truncate(day)).Abs() / day)
}

func byDate(in []books.Entry) []books.Entry {
	return slices.SortedFunc(slices.Values(in), func(a, b books.Entry) int {
		return cmp.Or(a.Date.Compare(b.Date), cmp.Compare(a.ID, b.ID))
	})
}

func hasID(id string) func(books.Entry) bool {
	return func(e books.Entry) bool { return e.ID == id }
}

func filter(in []books.Entry, ok func(books.Entry) bool) []books.Entry {
	var out []books.Entry
	for _, e := range in {
		if ok(e) {
			out = append(out, e)
		}
	}
	return out
}

// without returns a copy that leaves out the entry at i.
func without(in []books.Entry, i int) []books.Entry {
	out := make([]books.Entry, 0, len(in)-1)
	return append(append(out, in[:i]...), in[i+1:]...)
}
