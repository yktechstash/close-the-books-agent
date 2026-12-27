package closing

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/signin"
)

func TestBadDecisionsAreRefused(t *testing.T) {
	h := newHarness(t)
	for i, make := range []func(fixable, other []string) Decision{
		func(f, _ []string) Decision { return Decision{Move: "approve", On: f} },                               // no name
		func(_, _ []string) Decision { return Decision{By: "Asha", Move: "close"} },                            // closes by itself
		func(_, o []string) Decision { return Decision{By: "Asha", Move: "approve", On: o} },                   // no fix to approve
		func(_, o []string) Decision { return Decision{By: "Asha", Move: "dismiss", On: o} },                   // no note
		func(f, _ []string) Decision { return Decision{By: "Asha", Move: "approve", On: append(f[:1], f[0])} }, // listed twice
		func(_, _ []string) Decision { return Decision{By: "Asha", Move: "approve", On: []string{"nope"}} },    // not open
		func(f, _ []string) Decision { return Decision{By: "Asha", Move: "matched", On: f} },                   // only the check can say so
		func(f, _ []string) Decision { return Decision{By: "Asha", Move: "check: matched", On: f} },
	} {
		h.decide(time.Duration(i+1)*time.Hour, false, func(s State) Decision { return make(sort(s.Open)) })
	}
	h.RegisterDelayedCallback(func() {
		require.Empty(t, people(h.state()))
		h.CancelWorkflow()
	}, 24*time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
}

func TestOnlyAPartnerCanApprove(t *testing.T) {
	h := newHarness(t)
	as := func(role signin.Role, move string) func(State) Decision {
		return func(s State) Decision {
			fixable, _ := sort(s.Open)
			return Decision{By: "asha@example.com", Role: role, Move: move, On: fixable[:1], Note: "why"}
		}
	}
	h.decide(1*time.Hour, false, as(signin.Preparer, "approve"))
	h.decide(2*time.Hour, false, as("someone", "approve"))
	h.decide(3*time.Hour, true, as(signin.Preparer, "dismiss"))
	h.decide(4*time.Hour, true, as(signin.Partner, "approve"))
	h.RegisterDelayedCallback(h.CancelWorkflow, 24*time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
	require.Len(t, people(h.state()), 2)
}

func TestOnlyOneDecisionAtATime(t *testing.T) {
	h := newHarness(t)
	approve := func(s State) Decision {
		fixable, _ := sort(s.Open)
		return Decision{By: "Asha", Move: "approve", On: fixable[:1]}
	}
	h.decide(time.Hour, true, approve)
	h.decide(time.Hour, false, approve)
	h.RegisterDelayedCallback(func() {
		require.Len(t, people(h.state()), 1)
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
		return Decision{By: "Asha", Move: "approve", On: []string{s.Open[i].ID}}
	})
	h.RegisterDelayedCallback(func() {
		s := h.state()
		require.Len(t, people(s), 1)
		require.Equal(t, "approve (not applied)", people(s)[0].Action)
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
	h.OnActivity(a.Remind, mock.Anything, mock.Anything, mock.Anything, mock.Anything).After(2 * time.Hour).Return(nil)
	h.decide(remindEvery-time.Hour, true, func(s State) Decision {
		fixable, _ := sort(s.Open)
		return Decision{By: "Asha", Move: "approve", On: fixable[:1]}
	})
	h.RegisterDelayedCallback(h.CancelWorkflow, remindEvery+time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
	require.Error(t, h.GetWorkflowError())
	require.Equal(t, "approve", people(h.state())[0].Action)
}

// A client the ledger does not know must fail at once instead of retrying forever.
func TestUnknownClientFails(t *testing.T) {
	h := newHarness(t)
	h.ExecuteWorkflow(CloseMonth, standard(t, "nobody"))
	require.ErrorContains(t, h.GetWorkflowError(), "no books for this client")
}
