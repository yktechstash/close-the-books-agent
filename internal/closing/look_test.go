package closing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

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
	h.SetStartTime(m.End.AddDate(0, 0, -5))
	h.RegisterDelayedCallback(func() { require.Equal(t, "Reviewing", h.state().Month) }, 4*24*time.Hour)
	require.Equal(t, "Closed", h.finish("Juniper Yoga").Month, "it closes by itself after the month")
}
