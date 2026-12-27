package closing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/history"
)

// look checks the books again after a delay and says whether that was accepted.
func (h *harness) look(after time.Duration, accepted bool) {
	h.RegisterDelayedCallback(func() {
		h.UpdateWorkflow(LookUpdate, "", &testsuite.TestUpdateCallback{
			OnAccept:   func() { require.True(h.t, accepted) },
			OnReject:   func(err error) { require.False(h.t, accepted, "refused: %v", err) },
			OnComplete: func(_ any, err error) { require.NoError(h.t, err) },
		})
	}, after)
}

func TestLookingAgainFindsWhatChanged(t *testing.T) {
	h := newHarness(t)
	h.RegisterDelayedCallback(func() {
		h.ledger.Edit(messy, func(all []books.Entry) []books.Entry { return all[1:] })
	}, time.Hour)
	h.look(2*time.Hour, true)
	h.RegisterDelayedCallback(func() {
		require.Len(t, h.state().Open, 9)
		require.Len(t, h.past(messy)[history.Found], 9)
		h.CancelWorkflow()
	}, 3*time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
}

func TestAMonthThatIsNotOverStaysOpen(t *testing.T) {
	h := newHarness(t)
	m, err := h.ledger.Load(t.Context(), "Juniper Yoga")
	require.NoError(t, err)
	h.SetStartTime(m.End.AddDate(0, 0, -10))
	h.RegisterDelayedCallback(func() { require.Equal(t, "Reviewing", h.state().Month) }, 9*24*time.Hour)
	s := h.finish("Juniper Yoga")
	require.Equal(t, "Closed", s.Month)
	require.Len(t, s.Audit, 2, "no reminders, because nothing waits for a person")
	require.Equal(t, m.End.Format(time.DateOnly), s.Audit[1].At.UTC().Format(time.DateOnly))
	require.Equal(t, 1, h.woken)
}

func TestOlderMonthEndsStillCloseEarly(t *testing.T) {
	h := newHarness(t)
	h.OnGetVersion("after-month", workflow.DefaultVersion, workflow.Version(1)).Return(workflow.DefaultVersion)
	for _, step := range []string{"history", "agent"} {
		h.OnGetVersion(step, workflow.DefaultVersion, workflow.Version(1)).Return(workflow.Version(1))
	}
	m, err := h.ledger.Load(t.Context(), "Juniper Yoga")
	require.NoError(t, err)
	h.SetStartTime(m.End.AddDate(0, 0, -10))
	s := h.finish("Juniper Yoga")
	require.Equal(t, m.End.AddDate(0, 0, -10).Format(time.DateOnly), s.Audit[1].At.UTC().Format(time.DateOnly))
}
