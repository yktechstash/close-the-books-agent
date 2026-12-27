package office

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

func TestMonthEnd(t *testing.T) {
	ctx := t.Context()
	server, err := testsuite.StartDevServer(ctx, testsuite.DevServerOptions{
		ExistingPath: os.Getenv("TEMPORAL_CLI"), // downloads one when empty
		LogLevel:     "error",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Stop() })

	month := sample.Firm()[1].Month
	o := &Office{Temporal: server.Client(), Ledger: ledger.NewMemory(), Clients: []books.Month{month}}
	w := o.Worker()
	require.NoError(t, w.Start())
	t.Cleanup(func() { w.Stop() })
	state := func() *closing.State {
		t.Helper()
		s, err := o.State(ctx, month.Client, time.Minute)
		require.NoError(t, err)
		return s
	}
	require.Nil(t, state(), "nothing has started")

	set, _ := flows.Default()
	o.Live = map[string]Read{month.Client: func(context.Context, books.Month) (books.Month, error) {
		return books.Month{}, Refuse("no statement")
	}}
	require.ErrorContains(t, o.Start(ctx, month.Client, set, false, "Asha"), "no statement")
	require.Nil(t, state(), "nothing starts with books that could not be read")
	o.Clients[0] = books.Month{Client: month.Client, Start: month.Start, End: month.End}
	o.Live[month.Client] = func(context.Context, books.Month) (books.Month, error) { return month, nil }
	for _, over := range []bool{false, true} {
		require.NoError(t, o.Start(ctx, month.Client, set, over, "Asha"))
		require.ErrorIs(t, o.Start(ctx, month.Client, set, false, "Asha"), ErrRefused, "it must not wipe someone's work")
		s := state()
		require.Equal(t, "Reviewing", s.Month)
		require.Len(t, s.Open, 2)

		approve := closing.Decision{By: "Asha", Move: "approve", On: []string{s.Open[0].ID, s.Open[1].ID}}
		err = o.Decide(ctx, month.Client, closing.Decision{By: " ", Move: "approve", On: approve.On})
		require.ErrorIs(t, err, ErrRefused)
		require.ErrorContains(t, err, "needs the name of the person")

		require.NoError(t, o.Decide(ctx, month.Client, approve))
		s = state()
		require.Equal(t, "Closed", s.Month)
		require.Zero(t, s.Report.Difference)

		err = o.Decide(ctx, month.Client, approve)
		require.ErrorIs(t, err, ErrRefused, "the month is over")
	}
	past, err := o.Ledger.(*ledger.Memory).Recall(ctx, month.Client, time.Time{}, time.Now().Add(time.Hour))
	require.NoError(t, err)
	var kinds []history.Kind
	for _, e := range past {
		kinds = append(kinds, e.Kind)
	}
	first := []history.Kind{history.Checked, history.Found, history.Found, history.Decided, history.Decided,
		history.Checked, history.Gone, history.Gone, history.Checked, history.MonthMoved}
	require.Equal(t, slices.Concat(first, []history.Kind{history.StartedOver}, first), kinds, "starting over erases nothing")
	require.Equal(t, "Asha", past[len(first)].By)

	for range 2 { // the second one ends a month end that is still open
		require.NoError(t, o.Start(ctx, month.Client, set, true, "Omar"))
		require.Equal(t, "Reviewing", state().Month)
	}
	past, err = o.Ledger.(*ledger.Memory).Recall(ctx, month.Client, time.Time{}, time.Now().Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, past, 2*len(first)+1+2*(1+3), "each adds who started over, a check and two exceptions")
	require.NoError(t, o.Decide(ctx, month.Client, closing.Decision{By: "Omar", Move: "approve", On: []string{state().Open[0].ID, state().Open[1].ID}}))

	o.Live[month.Client] = func(context.Context, books.Month) (books.Month, error) { return month, Refuse("offline") }
	require.ErrorContains(t, o.Start(ctx, month.Client, set, true, "Asha"), "offline")
	require.Equal(t, "Closed", state().Month, "what was there is not thrown away")
	require.ErrorIs(t, o.Start(ctx, "Nobody", set, true, "Asha"), ErrRefused)
}
