package agent

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/yktechstash/close-the-books-agent/internal/closing"
)

const (
	// StateQuery returns the State.
	StateQuery = "state"

	// The site wakes it every day at a set time. This is for when that fails.
	restless = 25 * time.Hour

	looksPerRun = 100 // then it starts a new run, because Temporal limits how long one gets
)

// Request names the month end that an agent follows.
type Request struct {
	Client string    `json:"client"`
	Month  time.Time `json:"month"` // when it starts
	State  State     `json:"state"` // from its earlier run
}

// emails says whether a look can send emails. Agents that started before there were
// any must repeat their earlier looks without them.
func emails(ctx workflow.Context, look int) bool {
	return workflow.GetVersion(ctx, fmt.Sprintf("email-%d", look), workflow.DefaultVersion, 1) == 1
}

// Follow follows one month end until it is over.
func Follow(ctx workflow.Context, q Request) error {
	s := q.State
	s.Busy = true
	if err := workflow.SetQueryHandler(ctx, StateQuery, func() (State, error) { return s, nil }); err != nil {
		return err
	}
	wake := workflow.GetSignalChannel(ctx, closing.WakeSignal)
	var a *Activities
	o := workflow.ActivityOptions{StartToCloseTimeout: 45 * time.Second}
	telling := workflow.WithActivityOptions(ctx, o) // it never gives up, because history must be complete
	o.RetryPolicy = &temporal.RetryPolicy{MaximumAttempts: 4}
	writing := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{ // what fails goes out with the next look
		StartToCloseTimeout: 12 * time.Second, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 2},
	})
	looking := workflow.WithActivityOptions(ctx, o)
	for i := range looksPerRun {
		for wake.ReceiveAsync(nil) { // this look answers all of them
		}
		s.Busy = true
		var sight Sight
		if err := workflow.ExecuteActivity(looking, a.Look, q.Client, q.Month).Get(ctx, &sight); err != nil {
			if temporal.IsCanceledError(err) {
				return err
			}
			sight = Sight{Unseen: true} // it tries again when it wakes
		}
		var n News
		if !sight.Unseen {
			n = s.take(sight, workflow.Now(ctx))
		}
		n.Client, n.Key = q.Client, workflow.GetInfo(ctx).WorkflowExecution.RunID
		if len(n.Asked)+len(n.Settled) > 0 || n.Over {
			if err := workflow.ExecuteActivity(telling, a.Tell, n).Get(ctx, nil); err != nil {
				return err
			}
		}
		if n.Asked = s.unsent(); len(n.Asked) > 0 && !sight.Unseen && emails(ctx, i) {
			var sent bool
			if err := workflow.ExecuteActivity(writing, a.Write, n).Get(ctx, &sent); err == nil && sent {
				for i := range s.Asked {
					s.Asked[i].Sent = true
				}
			}
		}
		s.Busy, s.Tried, s.Unseen = false, workflow.Now(ctx), sight.Unseen
		if sight.Over {
			return nil
		}
		if _, err := workflow.AwaitWithTimeout(ctx, restless, func() bool { return wake.Len() > 0 }); err != nil {
			return err
		}
	}
	q.State = s
	return workflow.NewContinueAsNewError(ctx, Follow, q)
}
