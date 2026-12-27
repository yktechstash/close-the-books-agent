package closing

import (
	"fmt"
	"slices"

	"go.temporal.io/sdk/workflow"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
	"github.com/yktechstash/close-the-books-agent/internal/history"
)

// tell adds a line for the history. It is kept in r until save sends it off.
func (r *run) tell(ctx workflow.Context, e history.Event) {
	e.ID = fmt.Sprintf("%s/%d", workflow.GetInfo(ctx).WorkflowExecution.RunID, r.told)
	e.Client, e.Month, e.At = r.client, r.state.Report.Start, workflow.Now(ctx)
	r.told++
	r.unsaved = append(r.unsaved, e)
}

// tellCheck says how far off the books are, and which exceptions came and went.
func (r *run) tellCheck(ctx workflow.Context, before []check.Exception) {
	now := r.state.Report.Exceptions
	r.tell(ctx, history.Event{By: agent, Kind: history.Checked, Difference: r.state.Report.Difference, Open: len(r.state.Open)})
	for _, e := range without(before, now) {
		r.tell(ctx, about(e, history.Event{By: agent, Kind: history.Gone}))
	}
	for _, e := range without(now, before) {
		r.tell(ctx, about(e, history.Event{By: agent, Kind: history.Found}))
	}
}

// save sends the new lines to the history. Month ends that started before there
// was a history have to repeat their old steps exactly, so they go on without it.
// It finishes even when the month end is cancelled, and waits for as long as the
// database is away, because a gap in the history would go unnoticed.
func (r *run) save(ctx workflow.Context) error {
	lines := r.unsaved
	r.unsaved = nil
	if workflow.GetVersion(ctx, "history", workflow.DefaultVersion, 1) == workflow.DefaultVersion || len(lines) == 0 {
		return nil
	}
	ctx, _ = workflow.NewDisconnectedContext(ctx)
	var a *Activities
	return workflow.ExecuteActivity(withOptions(ctx), a.Remember, lines).Get(ctx, nil)
}

// about fills in what an exception is.
func about(x check.Exception, e history.Event) history.Event {
	e.Exception, e.Title, e.Effect = x.ID, explain.Plain(x).Title, x.Effect
	e.Expected, e.Actual = x.Expected, x.Actual
	return e
}

// without returns the exceptions in all that are not in others.
func without(all, others []check.Exception) (out []check.Exception) {
	for _, e := range all {
		if !slices.ContainsFunc(others, func(o check.Exception) bool { return o.ID == e.ID }) {
			out = append(out, e)
		}
	}
	return out
}
