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
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
)

// Ledger is where the books live. Put replaces a client's month.
type Ledger interface {
	closing.Ledger
	Put(ctx context.Context, m books.Month) error
}

// Office handles the month ends of one firm's clients.
type Office struct {
	Temporal client.Client
	Ledger   Ledger
	Clients  []books.Month // each client's books as they are when a month end starts
}

// ErrRefused means a request broke a rule. Its text says which, for the person who made it.
var ErrRefused = errors.New("refused")

type refusal struct{ error }

func (refusal) Is(target error) bool { return target == ErrRefused }

// Refuse returns an ErrRefused that gives the reason.
func Refuse(reason string) error { return refusal{errors.New(reason)} }

// Worker returns the worker that carries out the month ends. One must be running
// for anything to happen.
func (o *Office) Worker() worker.Worker {
	w := worker.New(o.Temporal, closing.TaskQueue, worker.Options{})
	w.RegisterWorkflow(closing.CloseMonth)
	w.RegisterActivity(&closing.Activities{Ledger: o.Ledger})
	return w
}

// Start puts a client's books back as they were and begins the month end again.
func (o *Office) Start(ctx context.Context, name string, set flows.Set) error {
	m, err := o.month(name)
	if err != nil {
		return err
	}
	id := workflowID(m)
	var missing *serviceerror.NotFound
	if err := o.Temporal.TerminateWorkflow(ctx, id, "", "started over"); err != nil && !errors.As(err, &missing) {
		return err
	}
	if err := o.Ledger.Put(ctx, m); err != nil {
		return err
	}
	_, err = o.Temporal.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID: id, TaskQueue: closing.TaskQueue,
		WorkflowIDConflictPolicy: enums.WORKFLOW_ID_CONFLICT_POLICY_TERMINATE_EXISTING,
	}, closing.CloseMonth, closing.Request{Client: m.Client, Flows: set})
	return err
}

// State returns where a month end stands once it has finished what it is doing,
// or nil if it has not been started.
func (o *Office) State(ctx context.Context, name string) (*closing.State, error) {
	m, err := o.month(name)
	if err != nil {
		return nil, err
	}
	for {
		answer, err := o.Temporal.QueryWorkflow(ctx, workflowID(m), "", closing.StateQuery)
		var missing *serviceerror.NotFound
		if errors.As(err, &missing) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		var s closing.State
		if err := answer.Get(&s); err != nil || !s.Busy {
			return &s, err
		}
		time.Sleep(100 * time.Millisecond) // the next query fails if the caller gave up
	}
}

// Decide carries out one person's decision.
func (o *Office) Decide(ctx context.Context, name string, d closing.Decision) error {
	m, err := o.month(name)
	if err != nil {
		return err
	}
	h, err := o.Temporal.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
		WorkflowID: workflowID(m), UpdateName: closing.DecideUpdate, Args: []any{d},
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err == nil {
		err = h.Get(ctx, nil)
	}
	var broken *temporal.ApplicationError
	var missing *serviceerror.NotFound
	switch {
	case errors.As(err, &broken):
		return Refuse(broken.Message())
	case errors.As(err, &missing):
		return Refuse("this month end is over or has not started")
	}
	return err
}

func (o *Office) month(name string) (books.Month, error) {
	i := slices.IndexFunc(o.Clients, func(m books.Month) bool { return m.Client == name })
	if i < 0 {
		return books.Month{}, Refuse("there is no client with that name")
	}
	return o.Clients[i], nil
}

func workflowID(m books.Month) string {
	return "close-" + strings.ReplaceAll(strings.ToLower(m.Client), " ", "-") + m.Start.Format("-2006-01")
}
