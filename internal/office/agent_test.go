package office

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	"github.com/yktechstash/close-the-books-agent/internal/agent"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

// Nobody starts the month end here, or tells the agent to go on after a decision.
func TestTheAgentWorksThroughAMonth(t *testing.T) {
	ctx := t.Context()
	server, err := testsuite.StartDevServer(ctx, testsuite.DevServerOptions{ExistingPath: os.Getenv("TEMPORAL_CLI"), LogLevel: "error"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Stop() })
	month := sample.Firm()[1].Month
	o := &Office{Temporal: server.Client(), Ledger: ledger.NewMemory(), Clients: []books.Month{month}}
	w := o.Worker()
	require.NoError(t, w.Start())
	t.Cleanup(w.Stop)
	see := func(after func() error) *agent.State {
		t.Helper()
		began := time.Now()
		require.NoError(t, after())
		s, err := o.Agent(ctx, month.Client, began, 30*time.Second)
		require.NoError(t, err)
		require.False(t, s.Busy)
		return s
	}
	wake := func() error { return o.Wake(ctx, month.Client) }
	approve := func(q agent.Question) func() error {
		return func() error {
			return o.Decide(ctx, month.Client, closing.Decision{By: "Asha", Move: "approve", On: []string{q.Parts[0].ID}})
		}
	}

	require.Len(t, see(wake).Asked, 2, "it started the month end and brought up both problems")
	s := see(wake)
	require.Len(t, s.Asked, 2, "it does not ask twice")

	s = see(approve(s.Asked[0]))
	require.Len(t, s.Asked, 2)
	require.False(t, s.Asked[0].Settled.IsZero(), "the decision woke it")
	require.True(t, s.Asked[1].Settled.IsZero())
	require.False(t, see(approve(s.Asked[1])).Asked[1].Settled.IsZero())

	past, err := o.Ledger.Recall(ctx, month.Client, time.Time{}, time.Now().Add(time.Hour))
	require.NoError(t, err)
	asked, followed := 0, 0
	for _, e := range past {
		switch e.Kind {
		case history.Asked:
			asked++
		case history.Followed:
			followed++
		case history.Decided:
			require.Equal(t, "Asha", e.By, "the agent decides nothing")
		}
	}
	require.Equal(t, []int{2, 2}, []int{asked, followed})
}
