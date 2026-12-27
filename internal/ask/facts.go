package ask

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// More kinds of lines, which are worked out here and never stored.
const (
	changed  history.Kind = "changed"   // still wrong, but its details are different
	cameBack history.Kind = "came_back" // found again after it went away
)

// settle works out what is really new. An exception gets a new ID when its
// details change, and a month end that is started over finds everything again.
func settle(past []history.Event) (out []history.Event) {
	type key struct{ month, problem string }
	of := func(e history.Event) key { return key{e.Month.String(), problem(e)} }
	same := func(e history.Event, kind history.Kind) bool { // in the same check
		return slices.ContainsFunc(past, func(o history.Event) bool {
			return o.Kind == kind && o.At.Equal(e.At) && o.Month.Equal(e.Month) && related(o, e)
		})
	}
	open, seen, over := map[key]history.Event{}, map[key]bool{}, map[string]bool{}
	for _, e := range past {
		k := of(e)
		switch e.Kind {
		case history.StartedOver:
			over[k.month] = true
		case history.Checked:
			if !over[k.month] {
				break
			}
			over[k.month] = false
			for _, o := range slices.SortedFunc(maps.Values(open), func(a, b history.Event) int { return strings.Compare(a.Exception, b.Exception) }) {
				o.Kind, o.At, o.By = history.Gone, e.At, e.By
				if of(o).month == k.month && !same(o, history.Found) { // this check says nothing about it
					delete(open, of(o))
					out = append(out, o)
				}
			}
		case history.Found:
			old, isOpen := open[k]
			open[k] = e
			switch {
			case isOpen && old.Exception == e.Exception:
				continue
			case isOpen, same(e, history.Gone):
				e.Kind = changed
			case seen[k]:
				e.Kind = cameBack
			}
			seen[k] = true
		case history.Gone:
			delete(open, k)
			if same(e, history.Found) {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// related says whether two exceptions are about the same thing.
func related(a, b history.Event) bool {
	return problem(a) == problem(b) || slices.ContainsFunc(slices.Concat(a.Expected, a.Actual), func(x books.Entry) bool {
		return slices.ContainsFunc(slices.Concat(b.Expected, b.Actual), func(y books.Entry) bool { return x.ID == y.ID })
	})
}

// problem is the part of an exception's ID that stays when its details change.
func problem(e history.Event) string { id, _, _ := strings.Cut(e.Exception, "@"); return id }

// facts counts the lines.
func facts(lines []history.Event) (out []string) {
	count := map[history.Kind]int{}
	for _, e := range lines {
		count[e.Kind]++
	}
	for _, f := range []struct {
		kind      history.Kind
		one, many string
	}{
		{history.Found, "1 problem was found.", "%d problems were found."},
		{changed, "1 problem changed, and is still there.", "%d problems changed, and are still there."},
		{cameBack, "1 problem came back.", "%d problems came back."},
		{history.Gone, "1 problem went away.", "%d problems went away."},
		{history.Decided, "People made 1 decision about a problem.", "People made %d decisions about problems."},
		{history.Refused, "1 decision could not be carried out.", "%d decisions could not be carried out."},
		{history.MonthMoved, "The month end moved on once.", "The month end moved on %d times."},
		{history.StartedOver, "The month end was started over once.", "The month end was started over %d times."},
		{history.Reminded, "1 reminder was sent.", "%d reminders were sent."},
	} {
		switch n := count[f.kind]; {
		case n == 1:
			out = append(out, f.one)
		case n > 1:
			out = append(out, fmt.Sprintf(f.many, n))
		}
	}
	return out
}

// difference says how far off each month's books were, before and after. After a
// fresh start it only looks at what came since, because that puts the books back.
func difference(earlier, here []history.Event, currency string) (out []string) {
	var months []time.Time
	checks := map[time.Time][]history.Event{}
	for i, e := range slices.Concat(earlier, here) {
		m := e.Month.UTC()
		switch {
		case e.Kind == history.StartedOver, e.Kind == history.Checked && i < len(earlier):
			checks[m] = nil // only the last check from before counts
		}
		if e.Kind == history.Checked {
			checks[m] = append(checks[m], e)
		}
		if e.Kind == history.Checked && i >= len(earlier) && !slices.Contains(months, m) {
			months = append(months, m)
		}
	}
	for _, m := range months {
		if len(checks[m]) == 0 {
			continue // started over, and not checked since
		}
		first, last := checks[m][0], checks[m][len(checks[m])-1]
		says := "went from " + off(first.Difference, currency) + " to " + off(last.Difference, currency)
		if first.Difference == last.Difference {
			says = "are " + off(last.Difference, currency)
		}
		out = append(out, fmt.Sprintf("The books for %s %s, with %d still to decide.", last.Month.Format("January 2006"), says, last.Open))
	}
	return out
}

func off(by money.Micros, currency string) string {
	way := "off"
	if by > 0 {
		way = "too high"
	} else if by < 0 {
		way = "too low"
	}
	return fmt.Sprintf("%s %s %s", currency, by.Abs(), way)
}

// mentions says whether a line is about a record or an amount.
func mentions(e history.Event, find string) bool {
	if find == "" {
		return true
	}
	find = strings.TrimSuffix(strings.ToLower(strings.ReplaceAll(find, ",", "")), ".00")
	text := []string{e.Exception, e.Title, e.Note, e.Effect.Abs().String()}
	for _, r := range slices.Concat(e.Expected, e.Actual) {
		text = append(text, r.ID, r.Reference, r.Amount.Abs().String())
	}
	word := func(r rune) bool { return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789_.-", r) }
	for _, w := range strings.FieldsFunc(strings.ToLower(strings.Join(text, " ")), word) {
		if strings.TrimSuffix(strings.Trim(w, ".-"), ".00") == find {
			return true
		}
	}
	return false
}
