package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/investigate"
)

// desk is a month end with one problem, until someone settles it.
type desk struct {
	settled, over bool
	broken        bool
	looks         int
	told          []News
	written       []News
}

func (d *desk) Look(context.Context, string, time.Time) (Sight, error) {
	d.looks++
	if d.broken {
		return Sight{}, errors.New("the database is away")
	}
	if d.settled {
		return Sight{Over: d.over}, nil
	}
	return Sight{Cases: []investigate.Case{about("fee:1@a")}}, nil
}

func (d *desk) Tell(_ context.Context, n News) error {
	d.told = append(d.told, n)
	return nil
}

func (d *desk) Write(_ context.Context, n News) (bool, error) {
	if d.written = append(d.written, n); len(d.written) < 3 { // both tries on the first day
		return false, errors.New("the mail server is away")
	}
	return len(d.written) > 3, nil // and emails were off on the second
}

func TestItWaitsForAPersonAndThenGoesOnByItself(t *testing.T) {
	env := (&testsuite.WorkflowTestSuite{}).NewTestWorkflowEnvironment()
	d := &desk{}
	env.RegisterActivity(&Activities{Desk: d})
	env.RegisterDelayedCallback(func() { d.broken = true }, 5*24*time.Hour)
	env.RegisterDelayedCallback(func() {
		require.Len(t, d.told, 1, "what it cannot see is not settled")
		answer, err := env.QueryWorkflow(StateQuery)
		require.NoError(t, err)
		var s State
		require.NoError(t, answer.Get(&s))
		require.True(t, s.Unseen)
		d.broken = false
	}, 7*24*time.Hour)
	env.RegisterDelayedCallback(func() {
		require.GreaterOrEqual(t, d.looks, 9, "it looked every day")
		require.Len(t, d.told, 1, "but asked once")
		require.Len(t, d.told[0].Asked, 1)
		require.Len(t, d.written, 4, "the email goes out as soon as it can, and only once")
		require.Len(t, d.written[3].Asked, 1)
		d.settled = true
		env.SignalWorkflow(closing.WakeSignal, nil)
	}, 10*24*time.Hour)
	env.RegisterDelayedCallback(func() {
		require.Len(t, d.told, 2, "the decision woke it at once")
		require.Len(t, d.told[1].Settled, 1)
		require.False(t, d.told[1].Over)
		v, err := env.QueryWorkflow(StateQuery)
		require.NoError(t, err)
		var s State
		require.NoError(t, v.Get(&s))
		require.False(t, s.Busy)
		d.over = true
	}, 10*24*time.Hour+time.Minute)
	env.ExecuteWorkflow(Follow, Request{Client: "Harbor Coffee"})
	require.NoError(t, env.GetWorkflowError())
	require.Len(t, d.told, 3)
	require.True(t, d.told[2].Over, "it stops with the month end")
}
