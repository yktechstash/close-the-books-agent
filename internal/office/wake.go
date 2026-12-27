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

// WakeAll wakes every agent for its daily look. Clients in Grow get an agent if
// they have none. The others get one when a person starts their month end.
func (o *Office) WakeAll(ctx context.Context) error {
	var all []error
	for _, m := range o.Clients {
		if err := o.wakeDaily(ctx, m); err != nil {
			all = append(all, fmt.Errorf("%s: %w", m.Client, err))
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
	err := o.Temporal.SignalWorkflow(ctx, closing.AgentID(workflowID(m)), "", closing.WakeSignal, nil)
	if notFound(err) {
		return nil // it has no agent, or its agent is done
	}
	return err
}

// Agent returns what the agent of a client knows, or nil if there is none. It
// waits until the agent has looked since a moment, but not longer than patience.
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
		if err := answer.Get(&s); err != nil || late || (!s.Busy && !s.Looked.Before(since)) {
			return &s, err
		}
	}
}
