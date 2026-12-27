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
		s.Busy, s.Over = r.busy, r.flows.Month.Done(r.state.Month)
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

// wait returns once the month is done, sending reminders until then. With
// nothing left to decide it stays quiet until the month has passed, because more
// can still go wrong before that.
func (r *run) wait(ctx workflow.Context) error {
	// Month ends from before this rule have to repeat their old steps exactly.
	old := workflow.GetVersion(ctx, "after-month", workflow.DefaultVersion, 1) == workflow.DefaultVersion
	done := func() bool { return r.failure != nil || r.flows.Month.Done(r.state.Month) }
	quiet := func() bool {
		_, auto := r.automatic()
		return !old && auto && workflow.Now(ctx).Before(r.state.Report.End)
	}
	for {
		was, limit := quiet(), remindEvery
		if was {
			limit = r.state.Report.End.Sub(workflow.Now(ctx))
		}
		ready, err := workflow.AwaitWithTimeout(ctx, limit, func() bool {
			_, auto := r.automatic()
			return !r.busy && (done() || (auto && !quiet()) || quiet() != was)
		})
		if err != nil || (ready && done()) {
			return err
		}
		if !ready && !was {
			if err := r.remind(ctx); err != nil {
				return err
			}
			continue
		}
		move, auto := r.automatic()
		if r.busy || !auto || quiet() {
			continue
		}
		r.busy = true
		if err = r.moveMonth(ctx, agent, move, ""); err == nil {
			err = r.save(ctx)
		}
		r.busy = false
		if err != nil {
			return err
		}
		r.wake(ctx)
	}
}

// automatic returns the move the month makes by itself, once no exception is open.
func (r *run) automatic() (string, bool) {
	for _, m := range r.flows.Month.From(r.state.Month) {
		if m.Auto && len(r.state.Open) == 0 {
			return m.Name, true
		}
	}
	return "", false
}
