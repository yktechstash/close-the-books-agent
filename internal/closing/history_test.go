package closing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/workflow"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/history"
)

func (h *harness) past(client string) map[history.Kind][]history.Event {
	all, err := h.ledger.Recall(h.t.Context(), client, time.Time{}, time.Now().AddDate(100, 0, 0))
	require.NoError(h.t, err)
	out := map[history.Kind][]history.Event{}
	for _, e := range all {
		out[e.Kind] = append(out[e.Kind], e)
	}
	return out
}

func TestTheHistoryTellsTheWholeStory(t *testing.T) {
	h := newHarness(t)
	h.decide(remindEvery+time.Hour, true, func(s State) Decision {
		fixable, _ := sort(s.Open)
		return Decision{By: "Asha", Move: "approve", On: fixable}
	})
	h.decide(remindEvery+2*time.Hour, true, func(s State) Decision {
		_, other := sort(s.Open)
		return Decision{By: "Omar", Move: "dismiss", On: other, Note: "Confirmed with the client"}
	})
	s := h.finish(messy)

	past := h.past(messy)
	require.Len(t, past[history.Found], 8)
	require.Len(t, past[history.Gone], 6, "the approved fixes worked")
	require.Len(t, past[history.Decided], 8)
	require.Len(t, past[history.Reminded], 1)
	require.Len(t, past[history.MonthMoved], 1)
	require.Empty(t, past[history.Refused])

	checks := past[history.Checked]
	require.Len(t, checks, 4, "at the start, after each decision, and before closing")
	require.Equal(t, "674.96", checks[0].Difference.String())
	require.Equal(t, 8, checks[0].Open)
	require.Equal(t, 2, checks[1].Open)
	require.Zero(t, checks[3].Difference)

	last := past[history.Decided][7]
	require.Equal(t, []string{"Omar", "dismiss", "Confirmed with the client"}, []string{last.By, last.Move, last.Note})
	require.Equal(t, []string{"Needs review", "Dismissed"}, []string{last.From, last.To})
	closed := past[history.MonthMoved][0]
	require.Equal(t, []string{agent, "Reviewing", "Closed"}, []string{closed.By, closed.From, closed.To})
	require.NotEmpty(t, last.Title)
	require.NotEmpty(t, last.Expected)
	require.Equal(t, s.Report.Start, last.Month)
}

func TestTheHistorySaysWhenAFixWasNotMade(t *testing.T) {
	h := newHarness(t)
	h.decide(time.Hour, true, func(s State) Decision {
		h.ledger.Edit(messy, func([]books.Entry) []books.Entry { return nil })
		fixable, _ := sort(s.Open)
		return Decision{By: "Asha", Move: "approve", On: fixable[:1]}
	})
	h.RegisterDelayedCallback(h.CancelWorkflow, 2*time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
	past := h.past(messy)
	require.Empty(t, past[history.Decided])
	require.Len(t, past[history.Refused], 1)
	no := past[history.Refused][0]
	require.Contains(t, no.Note, "changed")
	require.Equal(t, no.From, no.To, "nothing moved")
}

// A month end from before the history must not get steps it never had.
func TestOlderMonthEndsGoOnWithoutHistory(t *testing.T) {
	h := newHarness(t)
	h.OnGetVersion("history", workflow.DefaultVersion, workflow.Version(1)).Return(workflow.DefaultVersion)
	require.Equal(t, "Closed", h.finish("Juniper Yoga").Month)
	require.Empty(t, h.past("Juniper Yoga"))
}
