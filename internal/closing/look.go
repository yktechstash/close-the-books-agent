package closing

import (
	"errors"

	"go.temporal.io/sdk/workflow"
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
	if err := r.check(ctx); err != nil {
		return err // records that cannot be read now may be fine tomorrow, so the month end goes on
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

// wake tells the agent that a person has decided something, so that it goes on by
// itself. Not every month end has an agent, so nothing depends on it arriving.
func (r *run) wake(ctx workflow.Context) {
	if workflow.GetVersion(ctx, "agent", workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return
	}
	id := AgentID(workflow.GetInfo(ctx).WorkflowExecution.ID)
	workflow.SignalExternalWorkflow(ctx, id, "", WakeSignal, nil)
}
