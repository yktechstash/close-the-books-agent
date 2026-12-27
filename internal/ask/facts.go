package ask

import (
	"fmt"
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
	type of struct{ month, name string }
	open, seen, over := map[of]history.Event{}, map[of]bool{}, map[string]string{}
	for len(past) > 0 {
		var fresh bool // the first check after starting over, which finds everything that is open
		var found, gone []history.Event
		e, n := past[0], 0
		month := e.Month.UTC().String()
		for ; n < len(past) && past[n].At.Equal(e.At) && past[n].Month.Equal(e.Month); n++ {
			switch line := past[n]; line.Kind {
			case history.Found:
				if _, still := open[of{month, line.Exception}]; !still {
					found = append(found, line)
				}
				continue
			case history.Gone:
				gone = append(gone, line)
				continue
			case history.StartedOver:
				over[month] = strings.TrimSuffix(line.ID, "over")
			case history.Checked:
				old, is := over[month]
				if is && old != "" && strings.HasPrefix(line.ID, old) {
					continue // a last check by the old month end does not count
				}
				if is {
					fresh = true
					delete(over, month)
				}
			}
			out = append(out, past[n])
		}
		if fresh {
			gone = nil
			for k, o := range open {
				if k.month == month && !slices.ContainsFunc(past[:n], func(l history.Event) bool { return l.Kind == history.Found && l.Exception == o.Exception }) {
					o.Kind, o.At, o.By = history.Gone, e.At, "agent"
					gone = append(gone, o)
				}
			}
			slices.SortFunc(gone, func(a, b history.Event) int { return strings.Compare(a.Exception, b.Exception) })
		}
		// Each new exception replaces one old exception at most.
		for _, same := range []func(a, b history.Event) bool{func(a, b history.Event) bool { return problem(a) == problem(b) }, related} {
			for i := range found {
				at := slices.IndexFunc(gone, func(g history.Event) bool { return same(g, found[i]) })
				if found[i].Kind == history.Found && at >= 0 {
					found[i].Kind = changed
					delete(open, of{month, gone[at].Exception})
					gone = slices.Delete(gone, at, at+1)
				}
			}
		}
		for _, g := range gone {
			delete(open, of{month, g.Exception})
			out = append(out, g)
		}
		for _, f := range found {
			open[of{month, f.Exception}] = f
			if name := (of{month, problem(f)}); f.Kind == history.Found && seen[name] {
				f.Kind = cameBack
			}
			seen[of{month, problem(f)}] = true
			out = append(out, f)
		}
		past = past[n:]
	}
	return out
}

// related says whether two exceptions share a record.
func related(a, b history.Event) bool {
	return slices.ContainsFunc(slices.Concat(a.Expected, a.Actual), func(x books.Entry) bool {
		return slices.ContainsFunc(slices.Concat(b.Expected, b.Actual), func(y books.Entry) bool { return x.ID == y.ID })
	})
}

// problem is the part of an exception's ID that stays when its details change.
func problem(e history.Event) string { id, _, _ := strings.Cut(e.Exception, "@"); return id }

// facts counts the lines.
func facts(lines []history.Event) (out []string) {
	count := map[history.Kind]int{}
	type about struct {
		kind    history.Kind
		problem string
	}
	seen := map[about]bool{}
	for _, e := range lines {
		// The agent asks again when a problem changes, but it is still one problem.
		if a := (about{e.Kind, problem(e)}); e.Kind != history.Asked && e.Kind != history.Followed || !seen[a] {
			seen[a] = true
			count[e.Kind]++
		}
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
		{history.Asked, "The agent asked people about 1 problem.", "The agent asked people about %d problems."},
		{history.Followed, "1 problem that the agent asked about was settled.", "%d problems that the agent asked about were settled."},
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
func difference(earlier, here []history.Event, currency string, in *time.Location) (out []string) {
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
		says := fmt.Sprintf("At the last check, on %s, the books for %s were %s, with %d still to decide.",
			last.At.In(in).Format("2 January"), last.Month.Format("January 2006"), off(last.Difference, currency), last.Open)
		if first.Difference != last.Difference {
			says += " They started at " + off(first.Difference, currency) + "."
		}
		out = append(out, says)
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
