package closing

import (
	"errors"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/yktechstash/close-the-books-agent/internal/check"
)

const (
	LookUpdate = "look" // checks the books again, because they may have changed elsewhere
	WakeSignal = "wake" // tells the agent of a month end that there is news
)

// AgentID names the agent's own workflow for a month end, which package agent runs.
func AgentID(monthEnd string) string { return "agent-" + monthEnd }

func (r *run) look(ctx workflow.Context) error {
	r.busy = true
	defer func() { r.busy = false }()
	ctx, _ = workflow.NewDisconnectedContext(ctx)
	// It gives up soon, because nobody can decide anything meanwhile, and tomorrow is another day.
	few := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Second, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 3},
	})
	var a *Activities
	var report check.Report
	if err := workflow.ExecuteActivity(few, a.Check, r.client).Get(ctx, &report); err != nil {
		return err
	}
	if err := r.take(ctx, report); err != nil {
		return err
	}
	return r.save(ctx)
}

func (r *run) canLook() error {
	if r.busy {
		return errors.New("the books are being checked already")
	}
	if r.flows.Month.Done(r.state.Month) {
		return errors.New("the month end is over")
	}
	return nil
}

// wake tells the agent that something was decided or the month is done, so that it goes on by
// itself. Not every month end has an agent, so nothing depends on it arriving.
func (r *run) wake(ctx workflow.Context) {
	if workflow.GetVersion(ctx, "agent", workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return
	}
	id := AgentID(workflow.GetInfo(ctx).WorkflowExecution.ID)
	// Waiting matters, because a month end that finishes first would never send it.
	_ = workflow.SignalExternalWorkflow(ctx, id, "", WakeSignal, nil).Get(ctx, nil)
}
