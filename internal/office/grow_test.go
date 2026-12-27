package office

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

func TestTheAgentSeesNewRecords(t *testing.T) {
	ctx := t.Context()
	server, err := testsuite.StartDevServer(ctx, testsuite.DevServerOptions{ExistingPath: os.Getenv("TEMPORAL_CLI"), LogLevel: "error"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Stop() })
	// This month is far away, so that it is not over whenever the test runs.
	day := time.Date(2090, 1, 1, 6, 0, 0, 0, time.UTC)
	month, still := sample.Bakery(day), sample.Firm()[1].Month
	o := &Office{Temporal: server.Client(), Ledger: ledger.NewMemory(), Clients: []books.Month{month, still}}
	o.Grow = map[string]func(books.Month, time.Time) books.Month{
		month.Client: func(m books.Month, _ time.Time) books.Month { return sample.Bake(m, day) },
	}
	w := o.Worker()
	require.NoError(t, w.Start())
	t.Cleanup(w.Stop)
	broken := false
	visit := func() int {
		began := time.Now()
		err := o.Round(ctx, 30*time.Second)
		if broken {
			require.ErrorContains(t, err, "could not see")
		} else {
			require.NoError(t, err)
		}
		s, err := o.Agent(ctx, month.Client, began, 0)
		require.NoError(t, err)
		require.False(t, s.Busy)
		return len(s.Asked)
	}

	require.Zero(t, visit(), "the first day has no mistakes")
	day = day.AddDate(0, 0, 1)
	require.Equal(t, 1, visit(), "the second day has a sale that was entered twice")

	require.NoError(t, o.Temporal.TerminateWorkflow(ctx, workflowID(month), "", "test"))
	broken = true
	require.Equal(t, 1, visit(), "its agent still knows what it asked")

	s, err := o.Agent(ctx, still.Client, time.Time{}, time.Second)
	require.NoError(t, err)
	require.Nil(t, s, "nobody has started this month end")
}
