package ask

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/history"
)

// facts counts the lines, and each problem only once.
func facts(lines []history.Event) (out []string) {
	count := map[history.Kind]int{}
	seen := map[string]bool{}
	for _, e := range lines {
		id := string(e.Kind) + e.Exception
		if e.Kind != history.Found && e.Kind != history.Gone || !seen[id] {
			count[e.Kind]++
		}
		seen[id] = true
	}
	for _, f := range []struct {
		kind      history.Kind
		one, many string
	}{
		{history.Found, "1 problem was found.", "%d problems were found."},
		{history.Gone, "1 problem went away.", "%d problems went away."},
		{history.Decided, "People made 1 decision.", "People made %d decisions."},
		{history.Refused, "1 decision could not be carried out.", "%d decisions could not be carried out."},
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

// difference says how far off the books were, before and after.
func difference(earlier, here []history.Event, currency string) []string {
	checks := func(of []history.Event) (out []history.Event) {
		return slices.DeleteFunc(slices.Clone(of), func(e history.Event) bool { return e.Kind != history.Checked })
	}
	before, during := checks(earlier), checks(here)
	if len(during) == 0 {
		return nil
	}
	first, last := during[0], during[len(during)-1]
	if len(before) > 0 {
		first = before[len(before)-1]
	}
	if first.Difference == last.Difference {
		return []string{fmt.Sprintf("The books stayed %s %s off.", currency, last.Difference.Abs())}
	}
	return []string{fmt.Sprintf("The books went from %s %s off to %s %s off.", currency, first.Difference.Abs(), currency, last.Difference.Abs())}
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
