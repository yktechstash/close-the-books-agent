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

// CloseMonth checks a client's books, then waits for people to take every
// exception, and the month itself, through the states the firm chose. If nobody
// answers it sends reminders and keeps waiting.
func CloseMonth(ctx workflow.Context, q Request) (State, error) {
	if err := q.Flows.Validate(); err != nil {
		return State{}, temporal.NewNonRetryableApplicationError("these states cannot be used: "+err.Error(), badData, err)
	}
	r := &run{client: q.Client, flows: q.Flows, busy: true, board: recon.NewBoard(q.Flows)}
	r.state.Month = q.Flows.Month.Start
	if err := workflow.SetQueryHandler(ctx, StateQuery, func() (State, error) {
		s := r.state
		s.Busy = r.busy
		return s, nil
	}); err != nil {
		return State{}, err
	}
	err := workflow.SetUpdateHandlerWithOptions(ctx, DecideUpdate, r.decide,
		workflow.UpdateHandlerOptions{Validator: r.validate})
	if err != nil {
		return r.state, err
	}
	err = workflow.SetUpdateHandlerWithOptions(ctx, LookUpdate, r.look,
		workflow.UpdateHandlerOptions{Validator: r.canLook})
	if err != nil {
		return r.state, err
	}
	if err := r.check(ctx); err != nil {
		return r.state, err
	}
	if err := r.save(ctx); err != nil {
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

// wait returns once the month is done, sending reminders until then.
func (r *run) wait(ctx workflow.Context) error {
	done := func() bool { return r.failure != nil || r.flows.Month.Done(r.state.Month) }
	for {
		ready, err := workflow.AwaitWithTimeout(ctx, remindEvery, func() bool {
			_, auto := r.automatic()
			over := !workflow.Now(ctx).Before(r.state.Report.End) // more can still go wrong before that
			return !r.busy && (done() || (auto && over))
		})
		if err != nil || (ready && done()) {
			return err
		}
		if !ready {
			if err := r.remind(ctx); err != nil {
				return err
			}
			continue
		}
		move, _ := r.automatic()
		r.busy = true
		if err = r.moveMonth(ctx, agent, move, ""); err == nil {
			err = r.save(ctx)
		}
		r.busy = false
		if err != nil {
			return err
		}
	}
}

// automatic returns the move the month makes by itself, once it has passed and no exception is open.
func (r *run) automatic() (string, bool) {
	for _, m := range r.flows.Month.From(r.state.Month) {
		if m.Auto && len(r.state.Open) == 0 {
			return m.Name, true
		}
	}
	return "", false
}
