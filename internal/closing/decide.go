package closing

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
)

// decide carries out a decision, checks the books again and returns what
// happened to each exception. Once started it finishes, even if the month end is
// cancelled, so that no change is missing from the audit trail.
func (r *run) decide(ctx workflow.Context, d Decision) ([]Event, error) {
	r.busy = true
	defer func() { r.busy = false }()
	ctx, _ = workflow.NewDisconnectedContext(ctx)
	from := len(r.state.Audit)

	var a *Activities
	for _, id := range d.Approve {
		// The audit length makes the key unique to this approval, and a retry reuses it.
		key := fmt.Sprintf("%s/%d", workflow.GetInfo(ctx).WorkflowExecution.RunID, len(r.state.Audit))
		err := workflow.ExecuteActivity(withOptions(ctx), a.ApplyFix, r.client, key, id).Get(ctx, nil)
		var failed *temporal.ApplicationError
		if errors.As(err, &failed) {
			r.record(ctx, Event{By: d.By, Action: "not applied", Exception: id, Note: failed.Message()})
		} else if err != nil {
			r.failure = err
			return r.state.Audit[from:], err
		} else {
			r.record(ctx, Event{By: d.By, Action: "approved", Exception: id, Note: d.Note})
		}
	}
	for _, id := range d.Dismiss {
		r.dismissed[id] = true
		r.record(ctx, Event{By: d.By, Action: "dismissed", Exception: id, Note: d.Note})
	}
	done := slices.Clone(r.state.Audit[from:])
	r.failure = r.check(ctx)
	return done, r.failure
}

func (r *run) check(ctx workflow.Context) error {
	var a *Activities
	var report check.Report
	if err := workflow.ExecuteActivity(withOptions(ctx), a.Check, r.client).Get(ctx, &report); err != nil {
		return err
	}
	r.state.Report, r.state.Open = report, nil
	for _, e := range report.Exceptions {
		if !r.dismissed[e.ID] {
			r.state.Open = append(r.state.Open, Item{e, explain.Plain(e)})
		}
	}
	return nil
}

func (r *run) remind(ctx workflow.Context) error {
	var a *Activities
	r.record(ctx, Event{By: agent, Action: "reminded"})
	return workflow.ExecuteActivity(withOptions(ctx), a.Remind, r.client, len(r.state.Open)).Get(ctx, nil)
}

func (r *run) record(ctx workflow.Context, e Event) {
	e.At = workflow.Now(ctx)
	r.state.Audit = append(r.state.Audit, e)
}

func withOptions(ctx workflow.Context) workflow.Context {
	return workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: time.Minute})
}
