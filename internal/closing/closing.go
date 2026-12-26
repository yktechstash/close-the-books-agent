package closing

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/yktechstash/close-the-books-agent/internal/recon"
)

const (
	TaskQueue    = "closing"
	DecideUpdate = "decide" // sends a Decision and returns what was done about it
	StateQuery   = "state"  // returns the State

	remindEvery = 3 * 24 * time.Hour
)

// CloseMonth checks a client's books, then waits until a person has dealt with
// every exception. If nobody answers it sends reminders and keeps waiting.
func CloseMonth(ctx workflow.Context, q Request) (State, error) {
	if err := q.Flows.Validate(); err != nil {
		return State{}, temporal.NewNonRetryableApplicationError("these states cannot be used: "+err.Error(), badData, err)
	}
	r := &run{client: q.Client, flows: q.Flows, busy: true, board: recon.NewBoard(q.Flows)}
	if err := workflow.SetQueryHandler(ctx, StateQuery, func() (State, error) { return r.state, nil }); err != nil {
		return State{}, err
	}
	err := workflow.SetUpdateHandlerWithOptions(ctx, DecideUpdate, r.decide,
		workflow.UpdateHandlerOptions{Validator: r.validate})
	if err != nil {
		return r.state, err
	}
	if err := r.check(ctx); err != nil {
		return r.state, err
	}
	r.busy = false

	err = r.wait(ctx)
	// Even when cancelled, let a decision that is under way finish, so the audit trail is true.
	finish, _ := workflow.NewDisconnectedContext(ctx)
	_ = workflow.Await(finish, func() bool { return workflow.AllHandlersFinished(finish) })
	if err == nil {
		err = r.failure
	}
	return r.state, err
}

// wait returns once nothing is left to decide, sending reminders until then.
func (r *run) wait(ctx workflow.Context) error {
	settled := func() bool { return !r.busy && (len(r.state.Open) == 0 || r.failure != nil) }
	for {
		done, err := workflow.AwaitWithTimeout(ctx, remindEvery, settled)
		if err != nil || done {
			return err
		}
		if err := r.remind(ctx); err != nil {
			return err
		}
	}
}
