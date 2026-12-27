package ask

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/yktechstash/close-the-books-agent/internal/history"
)

// Answer is written by code, from the history alone.
type Answer struct {
	Title string          `json:"title"` // whose books, and which days
	Facts []string        `json:"facts"` // what it comes down to
	Notes []string        `json:"notes"` // what to know before relying on it
	Lines []history.Event `json:"lines"` // what the facts are based on, oldest first
}

// away is a note for when code sorted the question, which cannot spot names.
const away = "The AI model is away, so this may not be quite what you asked, and it covers everyone."

// Books are the facts about a client that an answer needs.
type Books struct {
	Client, Currency string
	Past             []history.Event // everything there is, oldest first
}

// kinds are the lines that belong to each part of what happened.
var kinds = map[string][]history.Kind{
	New:       {history.Found, cameBack},
	Solved:    {history.Gone},
	Decisions: {history.Decided, history.Refused},
	Restarts:  {history.StartedOver},
	Everything: {history.Found, changed, cameBack, history.Gone, history.Decided, history.Refused, history.MonthMoved,
		history.StartedOver, history.Reminded, history.Asked, history.Followed},
}

// Tell answers a question about the past.
func Tell(q Question, b Books, now time.Time) Answer {
	if q.Find != "" && !q.Said {
		q.From = time.Time{} // the whole story of a record
	}
	past := settle(b.Past)
	checks := q.Person != "" && (q.Only == New || q.Only == Solved) // which only checks can do
	if checks {
		q.Only = Decisions
	}
	at := func(when time.Time) int {
		i := slices.IndexFunc(past, func(e history.Event) bool { return !e.At.Before(when) })
		if i < 0 {
			return len(past)
		}
		return i
	}
	since, until := at(q.From), at(q.Until)
	a := Answer{Title: b.Client + ", " + title(q.Period, past, now), Notes: notes(q, past, now)}
	for _, e := range past[since:until] {
		moved := q.Only == Decisions && e.Kind == history.MonthMoved && e.By != "agent" // a person moved it
		if (moved || slices.Contains(kinds[q.Only], e.Kind)) && mentions(e, q.Find) && by(e, q.Person) {
			a.Lines = append(a.Lines, e)
		}
	}
	if checks {
		a.Notes = append(a.Notes, "Checks find problems and see when they are gone. People decide what to do, so this covers decisions by "+q.Person+".")
	}
	a.Facts = facts(a.Lines)
	if len(a.Facts) == 0 {
		a.Facts = []string{"Nothing like that happened."}
	}
	if q.Find == "" && q.Person == "" && q.Only == Everything {
		a.Facts = append(a.Facts, difference(past[:since], past[since:until], b.Currency, now.Location())...)
	}
	if slices.ContainsFunc(a.Lines, func(e history.Event) bool { return e.Kind == history.StartedOver }) {
		a.Notes = append(a.Notes, "Starting over puts the books back as they were, so earlier fixes had to be approved again.")
	}
	return a
}

// by says whether a person did it. A name can be part of an email address.
func by(e history.Event, person string) bool {
	words := func(s string) []string {
		s, _, _ = strings.Cut(strings.ToLower(s), "@")
		return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	}
	in := words(e.By)
	return !slices.ContainsFunc(words(person), func(w string) bool { return !slices.Contains(in, w) })
}

func notes(q Question, past []history.Event, now time.Time) (out []string) {
	if !q.Said && q.Find == "" {
		out = append(out, "You named no time, so this covers the last 15 days.")
	}
	if len(past) == 0 {
		return append(out, "There is no history for this client yet.")
	}
	if first := past[0].At.In(now.Location()); !q.From.IsZero() && first.After(q.From) {
		out = append(out, "The history starts on "+first.Format("2 January 2006")+", so nothing is known from before that.")
	}
	if q.Open {
		out = append(out, "This is what happened on those days. To see what is open now, ask without a time.")
	}
	if q.Guessed {
		out = append(out, away)
	}
	return out
}

// title names a period, such as 13 to 27 December 2026.
func title(p Period, past []history.Event, now time.Time) string {
	from, last := p.From, p.Until.AddDate(0, 0, -1)
	if from.IsZero() && len(past) > 0 {
		from = past[0].At.In(now.Location())
	}
	end := last.Format("2 January 2006")
	switch {
	case from.IsZero():
		return "until " + end
	case from.Format(time.DateOnly) == last.Format(time.DateOnly):
		return end
	}
	layout := "2"
	if from.Year() != last.Year() {
		layout = "2 January 2006"
	} else if from.Month() != last.Month() {
		layout = "2 January"
	}
	return from.Format(layout) + " to " + end
}
