package closing

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.temporal.io/sdk/temporal"

	"github.com/yktechstash/close-the-books-agent/internal/flow"
	"github.com/yktechstash/close-the-books-agent/internal/signin"
)

// agent is the name the audit trail uses for what happens without a person.
const agent = "agent"

// ErrBusyType marks a decision that was refused only for now.
const ErrBusyType = "Busy"

var errBusy = temporal.NewApplicationError("the books are being checked, so look at the new state and try again", ErrBusyType)

// validate refuses a bad decision before anything is recorded, and says why.
func (r *run) validate(d Decision) error {
	if r.busy {
		return errBusy
	}
	if r.flows.Month.Done(r.state.Month) {
		return errors.New("the month end is over")
	}
	if strings.TrimSpace(d.By) == "" || same(d.By, agent) {
		return errors.New("a decision needs the name of the person making it")
	}
	if len(d.On) == 0 {
		if err := r.allowed(d, r.flows.Month, r.state.Month, ""); err != nil {
			return err
		}
		if m, _ := r.flows.Month.Find(r.state.Month, d.Move); r.flows.Month.Done(m.To) && len(r.state.Open) > 0 {
			return fmt.Errorf("%d exceptions are still open, so the month cannot finish", len(r.state.Open))
		}
		return nil
	}
	for i, id := range d.On {
		if slices.Contains(d.On[:i], id) {
			return fmt.Errorf("%s is listed twice", id)
		}
		item, ok := r.find(id)
		if !ok {
			return fmt.Errorf("%s is not open, or has changed since you saw it", id)
		}
		f := r.flows.For(item.Type)
		if err := r.allowed(d, f, item.State, id); err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		if m, _ := f.Find(item.State, d.Move); m.Requires(flow.Fix) && item.Fix == nil {
			return fmt.Errorf("%s has no proposed fix, so %q is not possible", id, d.Move)
		}
	}
	return nil
}

// allowed checks a decision against the flow and what the move needs.
func (r *run) allowed(d Decision, f flow.Flow, state, id string) error {
	if _, err := f.Fire(state, d.Move); err != nil {
		return err
	}
	m, ok := f.Find(state, d.Move)
	if !ok {
		return fmt.Errorf("the flow has no move %q", d.Move)
	}
	if m.Auto {
		return fmt.Errorf("%q happens by itself once every exception is settled", d.Move)
	}
	// Without sign-in there are no roles, and everyone may approve.
	if m.Does == flow.ApplyFix && d.Role != "" && d.Role != signin.Partner {
		return fmt.Errorf("%q changes the books, so it needs a partner", d.Move)
	}
	if m.Requires(flow.Note) && strings.TrimSpace(d.Note) == "" {
		return fmt.Errorf("%q needs a note", d.Move)
	}
	if m.Requires(flow.AnotherPerson) && same(r.lastMover(id), d.By) {
		return fmt.Errorf("%q needs another person, because %s made the last move", d.Move, d.By)
	}
	return nil
}

// lastMover returns the last person who moved an exception, or the month. Looking further back could leave a firm of two with nobody to approve.
func (r *run) lastMover(id string) string {
	for _, e := range slices.Backward(r.state.Audit) {
		if e.By != agent && e.Exception == id && e.From != e.To {
			return e.By
		}
	}
	if id != "" {
		return ""
	}
	// The month has only moved by itself, so what counts is who last moved a problem.
	for _, e := range slices.Backward(r.state.Audit) {
		if e.By != agent && e.From != e.To {
			return e.By
		}
	}
	return ""
}

// same compares two names the way a person would.
func same(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}
