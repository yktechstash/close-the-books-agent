package office

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/agent"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/investigate"
)

// lookPatience is how long the agent waits for a check that is under way.
const lookPatience = 20 * time.Second

// Look implements agent.Desk.
func (o *Office) Look(ctx context.Context, name string, month time.Time) (agent.Sight, error) {
	m, err := o.Month(name)
	if err != nil || !m.Start.Equal(month) {
		return agent.Sight{Unseen: true, Over: true}, nil // no longer a client, or already in another month
	}
	id := workflowID(m)
	if err := o.unstarted(ctx, id); err == nil {
		// Temporal forgets old month ends. Starting one again would undo its fixes.
		past, err := o.Ledger.Recall(ctx, name, time.Time{}, time.Now())
		if err != nil {
			return agent.Sight{}, err
		}
		if slices.ContainsFunc(past, func(e history.Event) bool { return e.Kind == history.Checked && e.Month.Equal(m.Start) }) {
			return agent.Sight{Unseen: true, Over: true}, nil
		}
		set, err := flows.Default()
		if err == nil {
			err = o.Start(ctx, name, set, false, "agent")
		}
		if errors.Is(err, ErrRefused) && !errors.Is(err, errStarted) {
			return agent.Sight{Unseen: true}, nil // for example without a bank statement, so it tries again tomorrow
		}
		if err != nil && !errors.Is(err, errStarted) {
			return agent.Sight{}, err
		}
	} else if !errors.Is(err, errStarted) {
		return agent.Sight{}, err
	} else if err := o.grow(ctx, name, id); err != nil {
		return agent.Sight{}, err
	} else if err := o.checkAgain(ctx, id); err != nil {
		return agent.Sight{}, err
	}
	run, err := o.Temporal.DescribeWorkflowExecution(ctx, id, "")
	if err != nil {
		return agent.Sight{}, err
	}
	switch run.WorkflowExecutionInfo.Status {
	case enums.WORKFLOW_EXECUTION_STATUS_RUNNING, enums.WORKFLOW_EXECUTION_STATUS_COMPLETED:
	default: // it broke, and only a person can start over
		return agent.Sight{Unseen: true}, nil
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

// grow adds new records to the books, unless the month end is no longer running.
func (o *Office) grow(ctx context.Context, name, id string) error {
	add := o.Grow[name]
	if add == nil {
		return nil
	}
	run, err := o.Temporal.DescribeWorkflowExecution(ctx, id, "")
	if err != nil || run.WorkflowExecutionInfo.Status != enums.WORKFLOW_EXECUTION_STATUS_RUNNING {
		return err
	}
	return o.Ledger.Change(ctx, name, func(m books.Month) books.Month { return add(m, time.Now()) })
}

// checkAgain has a month end check its books, unless it is over or doing so already.
func (o *Office) checkAgain(ctx context.Context, id string) error {
	h, err := o.Temporal.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
		WorkflowID: id, UpdateName: closing.LookUpdate, WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err == nil {
		err = h.Get(ctx, nil)
	}
	var broken *temporal.ActivityError
	var refused *temporal.ApplicationError
	if notFound(err) || (errors.As(err, &refused) && !errors.As(err, &broken)) {
		return nil // what the last check found still stands
	}
	return err
}

// Tell implements agent.Desk.
func (o *Office) Tell(ctx context.Context, n agent.News) error {
	m, err := o.Month(n.Client)
	if err != nil {
		return nil // no longer a client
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
