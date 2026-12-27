package ask

import (
	"fmt"
	"slices"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/history"
)

// Standing answers a question about what is open now. State is nil until the
// month end starts.
func Standing(q Question, b Books, state *closing.State, now time.Time) Answer {
	a := Answer{Title: b.Client + ", now"}
	if state == nil {
		a.Facts = []string{"This month end has not been started yet."}
		return a
	}
	if state.Report.Start.IsZero() {
		a.Facts = []string{"The first check is not finished yet."}
		return a
	}
	for _, i := range state.Open {
		line := history.Event{
			Client: b.Client, Month: state.Report.Start, Kind: history.Found, Exception: i.ID,
			Title: i.Explanation.Title, Effect: i.Effect, Expected: i.Expected, Actual: i.Actual, To: i.State,
		}
		if mentions(line, q.Find) {
			a.Lines = append(a.Lines, line)
		}
	}
	about := ""
	if q.Find != "" {
		about = " about " + q.Find
	} else {
		a.Facts = []string{fmt.Sprintf("The books for %s are %s.", state.Report.Start.Format("January 2006"), off(state.Report.Difference, b.Currency))}
	}
	switch n := len(a.Lines); n {
	case 0:
		a.Facts = append(a.Facts, "Nothing"+about+" is waiting for a decision.")
	case 1:
		a.Facts = append(a.Facts, "1 problem"+about+" is waiting for a decision.")
	default:
		a.Facts = append(a.Facts, fmt.Sprintf("%d problems%s are waiting for a decision.", n, about))
	}
	if state.Month != "" {
		a.Facts = append(a.Facts, fmt.Sprintf("The month end itself is at %q.", state.Month))
	}
	if q.Guessed {
		a.Notes = append(a.Notes, away)
	}
	if q.Person != "" {
		a.Notes = append(a.Notes, "Open problems do not belong to one person, so this covers everyone.")
	}
	for _, e := range slices.Backward(settle(b.Past)) {
		if e.Kind == history.Checked && e.Month.Equal(state.Report.Start) {
			a.Notes = append(a.Notes, "The last check was on "+e.At.In(now.Location()).Format("2 January 2006 at 15:04")+".")
			break
		}
	}
	if state.Busy {
		a.Notes = append(a.Notes, "The books are being checked right now, so this may be about to change.")
	}
	return a
}

// Refusal answers what the agent does not do.
func Refusal(q Question) Answer {
	says := "I can only answer questions about the reconciliation: what happened, and what is open now."
	if q.About == Order {
		says = "I can't change, approve or send anything. A person does that with the buttons on this page. I can tell you what happened, and what is open now."
	}
	return Answer{Title: "That is not something I do", Facts: []string{says}}
}
