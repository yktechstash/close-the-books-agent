package office

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/agent"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/investigate"
)

// lookPatience is how long the agent waits for a check that is under way.
const lookPatience = 20 * time.Second

// Wake has the agent look at a client's books now. If the client has no agent
// yet, it gets one, which also starts the month end if nobody has.
func (o *Office) Wake(ctx context.Context, name string) error {
	m, err := o.Month(name)
	if err != nil {
		return err
	}
	id := closing.AgentID(workflowID(m))
	_, err = o.Temporal.SignalWithStartWorkflow(ctx, id, closing.WakeSignal, nil,
		client.StartWorkflowOptions{TaskQueue: closing.TaskQueue, WorkflowTaskTimeout: 3 * time.Second}, agent.Follow, agent.Request{Client: name})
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

// Look implements agent.Desk.
func (o *Office) Look(ctx context.Context, name string) (agent.Sight, error) {
	m, err := o.Month(name)
	if err != nil {
		return agent.Sight{}, err
	}
	set, err := flows.Default()
	if err == nil {
		err = o.Start(ctx, name, set, false, "agent")
	}
	if errors.Is(err, errStarted) {
		err = o.checkAgain(ctx, workflowID(m))
	}
	if errors.Is(err, ErrRefused) {
		return agent.Sight{}, nil // it cannot start yet, for example without a bank statement, so it tries again tomorrow
	}
	if err != nil {
		return agent.Sight{}, err
	}
	s, err := o.State(ctx, name, lookPatience)
	if err != nil {
		return agent.Sight{}, err
	}
	if s == nil || s.Busy {
		return agent.Sight{}, fmt.Errorf("the books of %s are still being checked", name)
	}
	if m, err = o.Ledger.Load(ctx, name); err != nil {
		return agent.Sight{}, err
	}
	r := s.Report
	r.Exceptions = slices.DeleteFunc(slices.Clone(r.Exceptions), func(e check.Exception) bool { // people have settled the others
		return !slices.ContainsFunc(s.Open, func(i closing.Item) bool { return i.ID == e.ID })
	})
	return agent.Sight{Cases: investigate.Look(m, r, time.Now()), Over: s.Over}, nil
}

// checkAgain has a month end check its books, unless it is over or doing so already.
func (o *Office) checkAgain(ctx context.Context, id string) error {
	h, err := o.Temporal.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
		WorkflowID: id, UpdateName: closing.LookUpdate, WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err == nil {
		err = h.Get(ctx, nil)
	}
	var refused *temporal.ApplicationError
	if notFound(err) || errors.As(err, &refused) {
		return nil // what the last check found still stands
	}
	return err
}

// Tell implements agent.Desk.
func (o *Office) Tell(ctx context.Context, n agent.News) error {
	m, err := o.Month(n.Client)
	if err != nil {
		return err
	}
	var lines []history.Event
	add := func(kind history.Kind, all []agent.Question, at func(agent.Question) time.Time) {
		for i, q := range all {
			lines = append(lines, history.Event{
				ID: fmt.Sprintf("%s/%d/%s/%d", n.Key, n.Look, kind, i), Client: m.Client, Month: m.Start, At: at(q), By: "agent",
				Kind: kind, Exception: q.Parts[0].ID, Title: q.Title, Effect: q.Effect, Note: q.Next, Open: n.Waiting,
			})
		}
	}
	add(history.Followed, n.Settled, func(q agent.Question) time.Time { return q.Settled })
	add(history.Asked, n.Asked, func(q agent.Question) time.Time { return q.At })
	if len(lines) == 0 {
		return nil
	}
	return o.Ledger.Remember(ctx, lines)
}
