package office

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"

	"github.com/yktechstash/close-the-books-agent/internal/agent"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
)

// Wake has the agent look at a client's books now. If the client has no agent
// yet, it gets one, which also starts the month end if nobody has.
func (o *Office) Wake(ctx context.Context, name string) error {
	m, err := o.Month(name)
	if err != nil {
		return err
	}
	id := closing.AgentID(workflowID(m))
	_, err = o.Temporal.SignalWithStartWorkflow(ctx, id, closing.WakeSignal, nil,
		client.StartWorkflowOptions{TaskQueue: closing.TaskQueue, WorkflowTaskTimeout: 3 * time.Second}, agent.Follow, agent.Request{Client: name, Month: m.Start})
	return err
}

// WakeAll wakes every agent for its daily look, and returns their clients. Clients in Grow get an agent if
// they have none. The others get one when a person starts their month end.
func (o *Office) WakeAll(ctx context.Context) (awake []string, err error) {
	var all []error
	for _, m := range o.Clients {
		switch err := o.wakeDaily(ctx, m); {
		case err == nil:
			awake = append(awake, m.Client)
		case !notFound(err): // otherwise it has no agent, or its agent is done
			all = append(all, fmt.Errorf("%s: %w", m.Client, err))
		}
	}
	return awake, errors.Join(all...)
}

// Round wakes every agent and waits until all of them have looked, because their
// work stops when the visit ends. What is left goes on at the next one.
func (o *Office) Round(ctx context.Context, patience time.Duration) error {
	began := time.Now()
	awake, err := o.WakeAll(ctx)
	all := []error{err}
	for _, name := range awake {
		s, err := o.Agent(ctx, name, began, max(0, patience-time.Since(began)))
		switch {
		case err != nil || s == nil:
		case s.Busy || s.Tried.Before(began):
			err = errors.New("the agent is still looking")
		case s.Unseen:
			err = errors.New("the agent could not see the books")
		}
		if err != nil {
			all = append(all, fmt.Errorf("%s: %w", name, err))
		}
	}
	return errors.Join(all...)
}

func (o *Office) wakeDaily(ctx context.Context, m books.Month) error {
	if o.Grow[m.Client] != nil {
		run, err := o.Temporal.DescribeWorkflowExecution(ctx, workflowID(m), "")
		if notFound(err) || (err == nil && run.WorkflowExecutionInfo.Status == enums.WORKFLOW_EXECUTION_STATUS_RUNNING) {
			return o.Wake(ctx, m.Client)
		}
		if err != nil {
			return err
		}
	}
	return o.Temporal.SignalWorkflow(ctx, closing.AgentID(workflowID(m)), "", closing.WakeSignal, nil)
}

// Agent returns what the agent of a client knows, or nil if there is none. It
// waits until the agent has tried to look since a moment, but not longer than patience.
func (o *Office) Agent(ctx context.Context, name string, since time.Time, patience time.Duration) (*agent.State, error) {
	m, err := o.Month(name)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(patience); ; time.Sleep(200 * time.Millisecond) {
		once, cancel := context.WithTimeout(ctx, 3*time.Second)
		answer, err := o.Temporal.QueryWorkflow(once, closing.AgentID(workflowID(m)), "", agent.StateQuery)
		cancel()
		if notFound(err) {
			return nil, nil
		}
		late := time.Now().After(end)
		if err != nil {
			if late || ctx.Err() != nil {
				return nil, err
			}
			continue
		}
		var s agent.State
		if err := answer.Get(&s); err != nil || late || (!s.Busy && !s.Tried.Before(since)) {
			return &s, err
		}
	}
}
