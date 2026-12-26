package closing

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
)

func TestBadDecisionsAreRefused(t *testing.T) {
	h := newHarness(t)
	for i, make := range []func(fixable, other []string) Decision{
		func(f, _ []string) Decision { return Decision{Approve: f} },                               // no name
		func(_, _ []string) Decision { return Decision{By: "Asha"} },                               // nothing chosen
		func(_, o []string) Decision { return Decision{By: "Asha", Approve: o} },                   // no fix to approve
		func(_, o []string) Decision { return Decision{By: "Asha", Dismiss: o} },                   // no note
		func(f, _ []string) Decision { return Decision{By: "Asha", Approve: append(f[:1], f[0])} }, // listed twice
		func(_, _ []string) Decision { return Decision{By: "Asha", Approve: []string{"nope"}} },    // not open
	} {
		h.decide(time.Duration(i+1)*time.Hour, false, func(s State) Decision { return make(sort(s.Open)) })
	}
	h.RegisterDelayedCallback(func() {
		require.Empty(t, h.state().Audit)
		h.CancelWorkflow()
	}, 24*time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
}

func TestOnlyOneDecisionAtATime(t *testing.T) {
	h := newHarness(t)
	approve := func(s State) Decision {
		fixable, _ := sort(s.Open)
		return Decision{By: "Asha", Approve: fixable[:1]}
	}
	h.decide(time.Hour, true, approve)
	h.decide(time.Hour, false, approve)
	h.RegisterDelayedCallback(func() {
		require.Len(t, h.state().Audit, 1)
		h.CancelWorkflow()
	}, 2*time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
}

// If someone edits the books after the check, the approved fix must not be forced in.
func TestStaleFixIsNotApplied(t *testing.T) {
	h := newHarness(t)
	h.decide(time.Hour, true, func(s State) Decision {
		h.ledger.Edit(messy, func(in []books.Entry) []books.Entry {
			return slices.DeleteFunc(in, func(e books.Entry) bool { return e.ID == "qb_ch_20_again" })
		})
		i := slices.IndexFunc(s.Open, func(e Item) bool { return e.Type == check.Duplicate })
		return Decision{By: "Asha", Approve: []string{s.Open[i].ID}}
	})
	h.RegisterDelayedCallback(func() {
		s := h.state()
		require.Len(t, s.Audit, 1)
		require.Equal(t, "not applied", s.Audit[0].Action)
		require.Len(t, s.Open, 7, "the duplicate is gone, because it was removed by hand")
		h.CancelWorkflow()
	}, 2*time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
}

// Cancelling while a reminder is being sent must not cut off a decision under way.
func TestCancellingFinishesTheDecision(t *testing.T) {
	h := newHarness(t)
	var a *Activities
	h.OnActivity(a.ApplyFix, mock.Anything, mock.Anything, mock.Anything, mock.Anything).After(3 * time.Hour).Return(nil)
	h.OnActivity(a.Remind, mock.Anything, mock.Anything, mock.Anything).After(2 * time.Hour).Return(nil)
	h.decide(remindEvery-time.Hour, true, func(s State) Decision {
		fixable, _ := sort(s.Open)
		return Decision{By: "Asha", Approve: fixable[:1]}
	})
	h.RegisterDelayedCallback(h.CancelWorkflow, remindEvery+time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
	require.Error(t, h.GetWorkflowError())
	audit := h.state().Audit
	require.Equal(t, "approved", audit[len(audit)-1].Action)
}

// A client the ledger does not know must fail at once instead of retrying forever.
func TestUnknownClientFails(t *testing.T) {
	h := newHarness(t)
	h.ExecuteWorkflow(CloseMonth, standard(t, "nobody"))
	require.ErrorContains(t, h.GetWorkflowError(), "no books for this client")
}
