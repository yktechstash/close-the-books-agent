// Package office starts month ends on Temporal, and passes on the decisions people make about them.
package office

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/agent"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/history"
)

// Ledger is where the books live. Put replaces a client's month.
type Ledger interface {
	closing.Ledger
	Put(ctx context.Context, m books.Month) error
	Change(ctx context.Context, client string, change func(books.Month) books.Month) error
	Recall(ctx context.Context, client string, from, until time.Time) ([]history.Event, error)
}

// Office handles the month ends of one firm's clients.
type Office struct {
	Temporal client.Client
	Ledger   Ledger
	Clients  []books.Month   // each client's books as they are when a month end starts
	Live     map[string]Read // for clients whose records are read at that moment instead
	// Grow adds the records that are new by now to the month of an invented client.
	Grow map[string]func(m books.Month, now time.Time) books.Month
	// Send emails the people of the firm, once for each id. Without it, questions only go into the history.
	Send func(ctx context.Context, id, subject, text string) error
	Site string // the address for the email
	// SaveStatement keeps the bank lines of a client in Live.
	SaveStatement func(ctx context.Context, m books.Month, by string) error
}

// readLimit leaves time in one request to start the month end after the reading.
const readLimit = 30 * time.Second

// Read fills in the records of a client's month.
type Read func(ctx context.Context, m books.Month) (books.Month, error)

// ErrRefused means a request broke a rule. Its text says which, for the person who made it.
var ErrRefused = errors.New("refused")

type refusal struct{ error }

func (refusal) Is(target error) bool { return target == ErrRefused }

// Refuse returns an ErrRefused that gives the reason.
func Refuse(reason string) error { return refusal{errors.New(reason)} }

// Worker returns the worker that carries out the month ends. Nothing happens
// while none is running, but Temporal keeps every month end for the next one.
func (o *Office) Worker() worker.Worker {
	w := worker.New(o.Temporal, closing.TaskQueue, worker.Options{WorkerStopTimeout: 10 * time.Second})
	w.RegisterWorkflow(closing.CloseMonth)
	w.RegisterActivity(&closing.Activities{Ledger: growing{o.Ledger, o}})
	w.RegisterWorkflow(agent.Follow)
	w.RegisterActivity(&agent.Activities{Desk: o})
	return w
}

// growing adds the new records to a client in Grow before each check, so that a
// month end never closes without its last days.
type growing struct {
	Ledger
	o *Office
}

func (g growing) Load(ctx context.Context, name string) (books.Month, error) {
	if add := g.o.Grow[name]; add != nil {
		if err := g.Change(ctx, name, func(m books.Month) books.Month { return add(m, time.Now()) }); err != nil {
			return books.Month{}, err
		}
	}
	return g.Ledger.Load(ctx, name)
}

// Start puts a client's books back as they were and begins the month end. One
// that was started before is thrown away only if the caller says over. The
// history keeps what happened in it, and who started over.
func (o *Office) Start(ctx context.Context, name string, set flows.Set, over bool, by string) error {
	m, err := o.Month(name)
	if err != nil {
		return err
	}
	id := workflowID(m)
	if read := o.Live[name]; read != nil { // before anything is thrown away, because it can fail
		if !over {
			if err := o.unstarted(ctx, id); err != nil {
				return err
			}
		}
		once, cancel := context.WithTimeout(ctx, readLimit)
		m, err = read(once, m)
		cancel()
		if err != nil {
			return err
		}
		if _, err := check.Run(m); err != nil {
			return Refuse("these records cannot be checked: " + err.Error())
		}
	}
	if !over { // reading takes a while, so someone else may have started it meanwhile
		if err := o.unstarted(ctx, id); err != nil {
			return err
		}
	}
	if over {
		if err := o.discard(ctx, id, m, by); err != nil {
			return err
		}
	}
	if err := o.Ledger.Put(ctx, m); err != nil {
		return err
	}
	_, err = o.Temporal.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID: id, TaskQueue: closing.TaskQueue, WorkflowExecutionErrorWhenAlreadyStarted: true,
		WorkflowTaskTimeout: 3 * time.Second, // how long it takes to notice that another copy of the app dropped a step
	}, closing.CloseMonth, closing.Request{Client: m.Client, Flows: set})
	if temporal.IsWorkflowExecutionAlreadyStartedError(err) {
		return errStarted
	}
	return err
}

// discard ends a month end, if there is one, and says so in the history.
func (o *Office) discard(ctx context.Context, id string, m books.Month, by string) error {
	old, err := o.Temporal.DescribeWorkflowExecution(ctx, id, "")
	if notFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, a := range old.PendingActivities {
		if name := a.ActivityType.GetName(); name == "ApplyFix" || name == "Remember" { // ending it now would leave a gap in the history
			return Refuse("this month end is still saving its work, so try again in a moment")
		}
	}
	info := old.WorkflowExecutionInfo
	run := info.Execution.RunId
	if err := o.Ledger.Remember(ctx, []history.Event{{ // the ID keeps a second try from adding it twice
		ID: run + "/over", Client: m.Client, Month: m.Start, At: time.Now(), By: by, Kind: history.StartedOver,
	}}); err != nil {
		return err
	}
	err = o.Temporal.TerminateWorkflow(ctx, id, run, "started over")
	if notFound(err) && info.Status == enums.WORKFLOW_EXECUTION_STATUS_RUNNING {
		return errStarted // someone else ended it just now, and may have begun again
	}
	if err != nil && !notFound(err) {
		return err
	}
	// Its agent goes too, because what it asked about is gone. A new one starts fresh.
	if err = o.Temporal.TerminateWorkflow(ctx, closing.AgentID(id), "", "started over"); notFound(err) {
		return nil
	}
	return err
}

// unstarted refuses a month end that has been started before.
func (o *Office) unstarted(ctx context.Context, id string) error {
	_, err := o.Temporal.DescribeWorkflowExecution(ctx, id, "")
	if err == nil {
		return errStarted
	}
	if notFound(err) {
		return nil
	}
	return err
}

// State returns where a month end stands, or nil if it has not been started. It
// waits for work under way, but not longer than patience.
func (o *Office) State(ctx context.Context, name string, patience time.Duration) (*closing.State, error) {
	m, err := o.Month(name)
	if err != nil {
		return nil, err
	}
	failed := 0
	for end := time.Now().Add(patience); ; time.Sleep(100 * time.Millisecond) {
		once, cancel := context.WithTimeout(ctx, 3*time.Second)
		answer, err := o.Temporal.QueryWorkflow(once, workflowID(m), "", closing.StateQuery)
		cancel()
		if notFound(err) {
			return nil, nil
		}
		if err != nil && ctx.Err() == nil && failed < 5 {
			failed++
			continue // another copy of the app may have dropped the question, and asking again is safe
		}
		if err != nil {
			return nil, err
		}
		var s closing.State
		if err := answer.Get(&s); err != nil || !s.Busy || time.Now().After(end) {
			return &s, err
		}
	}
}

// Decide carries out one person's decision.
func (o *Office) Decide(ctx context.Context, name string, d closing.Decision) error {
	m, err := o.Month(name)
	if err != nil {
		return err
	}
	var broken *temporal.ApplicationError
	for end := time.Now().Add(decidePatience); ; time.Sleep(200 * time.Millisecond) {
		h, err := o.Temporal.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
			WorkflowID: workflowID(m), UpdateName: closing.DecideUpdate, Args: []any{d},
			WaitForStage: client.WorkflowUpdateStageCompleted,
		})
		if err == nil {
			err = h.Get(ctx, nil)
		}
		switch {
		case errors.As(err, &broken) && broken.Type() == closing.ErrBusyType && time.Now().Before(end) && ctx.Err() == nil:
			continue // the agent looks after each decision, and a person should not notice
		case errors.As(err, &broken):
			return Refuse(broken.Message())
		case notFound(err):
			return Refuse("this month end is over or has not started")
		}
		return err
	}
}

// decidePatience is how long a decision waits for a check that is under way.
const decidePatience = 15 * time.Second

var errStarted = Refuse("this month end has already been started")

// Month returns a client's month, as it is before a month end starts.
func (o *Office) Month(name string) (books.Month, error) {
	i := slices.IndexFunc(o.Clients, func(m books.Month) bool { return m.Client == name })
	if i < 0 {
		return books.Month{}, Refuse("there is no client with that name")
	}
	return o.Clients[i], nil
}

func notFound(err error) bool {
	var missing *serviceerror.NotFound
	return errors.As(err, &missing)
}

func workflowID(m books.Month) string {
	return "close-" + strings.ReplaceAll(strings.ToLower(m.Client), " ", "-") + m.Start.Format("-2006-01")
}
