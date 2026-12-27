package closing

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/flow"
)

// decide carries out a decision and returns what happened to each exception.
// Once started it finishes, even if the month end is cancelled, so that no
// change is missing from the audit trail.
func (r *run) decide(ctx workflow.Context, d Decision) ([]Event, error) {
	r.busy = true
	defer func() { r.busy = false }()
	ctx, _ = workflow.NewDisconnectedContext(ctx)
	from := len(r.state.Audit)
	if len(d.On) == 0 {
		r.failure = r.moveMonth(ctx, d.By, d.Move, d.Note)
	}
	for _, id := range d.On {
		if err := r.moveException(ctx, d, id); err != nil {
			r.failure = err
			return r.state.Audit[from:], err
		}
	}
	done := slices.Clone(r.state.Audit[from:])
	if len(d.On) > 0 {
		r.failure = r.check(ctx)
	}
	return done, r.failure
}

// moveException makes one move. When the move applies a fix, the state changes
// only if the ledger accepts it.
func (r *run) moveException(ctx workflow.Context, d Decision, id string) error {
	item, _ := r.find(id)
	f := r.flows.For(item.Type)
	to, err := f.Fire(item.State, d.Move)
	if err != nil {
		return err
	}
	e := Event{By: d.By, Action: d.Move, Exception: id, From: item.State, To: to, Note: d.Note}
	if m, _ := f.Find(item.State, d.Move); m.Does != flow.ApplyFix {
		r.record(ctx, e)
		return r.board.Move(item.Exception, d.Move)
	}
	var a *Activities
	// The audit length makes the key unique to this approval, and a retry reuses it.
	key := fmt.Sprintf("%s/%d", workflow.GetInfo(ctx).WorkflowExecution.RunID, len(r.state.Audit))
	err = workflow.ExecuteActivity(withOptions(ctx), a.ApplyFix, r.client, key, id).Get(ctx, nil)
	var refused *temporal.ApplicationError
	if errors.As(err, &refused) {
		e.Action, e.To, e.Note = d.Move+" (not applied)", item.State, refused.Message()
	} else if err != nil {
		return err
	} else if err := r.board.Move(item.Exception, d.Move); err != nil {
		return err
	}
	r.record(ctx, e)
	return nil
}

// moveMonth moves the month itself. Before it can finish, the books are checked
// once more, because someone may have edited them in the meantime.
func (r *run) moveMonth(ctx workflow.Context, by, move, note string) error {
	to, err := r.flows.Month.Fire(r.state.Month, move)
	if err != nil {
		return err
	}
	e := Event{By: by, Action: move, From: r.state.Month, To: to, Note: note}
	if r.flows.Month.Done(to) {
		if err := r.check(ctx); err != nil {
			return err
		}
		if len(r.state.Open) > 0 {
			e.Action, e.To, e.Note = move+" (not done)", e.From, "the books have changed and need another look"
		}
	}
	r.state.Month = e.To
	r.record(ctx, e)
	r.refresh()
	return nil
}

func (r *run) check(ctx workflow.Context) error {
	var a *Activities
	var report check.Report
	if err := workflow.ExecuteActivity(withOptions(ctx), a.Check, r.client).Get(ctx, &report); err != nil {
		return err
	}
	first := len(r.board.Records) == 0
	changes, err := r.board.Update(report)
	if err != nil {
		return err
	}
	if first {
		r.record(ctx, Event{By: agent, Action: "checked", Note: r.board.Summary()})
		changes = nil
	}
	for _, c := range changes {
		r.record(ctx, Event{By: agent, Action: "check: " + c.Found, Record: c.Record, From: c.From, To: c.To})
	}
	r.state.Report = report
	r.refresh()
	return nil
}

func (r *run) remind(ctx workflow.Context) error {
	var a *Activities
	r.record(ctx, Event{By: agent, Action: "reminded"})
	return workflow.ExecuteActivity(withOptions(ctx), a.Remind, r.client, r.state.Month, len(r.state.Open)).Get(ctx, nil)
}

func (r *run) record(ctx workflow.Context, e Event) {
	e.At = workflow.Now(ctx)
	r.state.Audit = append(r.state.Audit, e)
}

func withOptions(ctx workflow.Context) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 10 * time.Second})
}
