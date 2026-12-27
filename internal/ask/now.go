package ask

import (
	"fmt"

	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/history"
)

// Standing answers a question about what is open now. State is nil until the
// month end starts.
func Standing(b Books, state *closing.State) Answer {
	a := Answer{Title: b.Client + ", now"}
	if state == nil {
		a.Facts = []string{"This month end has not been started yet."}
		return a
	}
	month := state.Report.Start.Format("January 2006")
	if state.Report.Start.IsZero() {
		a.Facts = []string{"The first check is not finished yet."}
		return a
	}
	a.Facts = []string{fmt.Sprintf("The books for %s are %s.", month, off(state.Report.Difference, b.Currency))}
	switch n := len(state.Open); n {
	case 0:
		a.Facts = append(a.Facts, "Nothing is waiting for a decision.")
	case 1:
		a.Facts = append(a.Facts, "1 problem is waiting for a decision.")
	default:
		a.Facts = append(a.Facts, fmt.Sprintf("%d problems are waiting for a decision.", n))
	}
	for _, i := range state.Open {
		a.Lines = append(a.Lines, history.Event{
			Client: b.Client, Month: state.Report.Start, Kind: history.Found, Exception: i.ID,
			Title: i.Explanation.Title, Effect: i.Effect, Expected: i.Expected, Actual: i.Actual, To: i.State,
		})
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
