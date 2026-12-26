package closing

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
)

// step is a decision by one person about every open exception that allows it.
type step struct {
	by, move string
	ok       bool
}

func (h *harness) play(steps []step) {
	for i, s := range steps {
		h.decide(time.Duration(i+1)*time.Hour, s.ok, func(state State) Decision {
			d := Decision{By: s.by, Move: s.move, Note: "Checked"}
			for _, item := range state.Open {
				if slices.Contains(item.Moves, s.move) {
					d.On = append(d.On, item.ID)
				}
			}
			return d
		})
	}
}

func partnerReview(t *testing.T, client string) Request {
	set, err := flows.Open("../../flows/partner-review.json")
	require.NoError(t, err)
	return Request{Client: client, Flows: set}
}

func TestFirmWithPartnerReview(t *testing.T) {
	h := newHarness(t)
	h.play([]step{
		{"Asha", "propose fix", true},
		{"Asha", "approve", false}, // proposed it, so somebody else has to approve
		{" asha ", "approve", false},
		{"Asha", "sign off", false}, // the month has not been submitted
		{"Omar", "approve", true},
		{"Asha", "call the bank", true},
		{"Asha", "client replied", true},
		{"Asha", "submit", true}, // allowed, but the month cannot finish yet
		{"Omar", "sign off", false},
		{"Asha", "resolve", true},
		{"Asha", "dismiss", true},
		{"Asha", "sign off", false}, // submitted it herself
		{"Omar", "sign off", true},
	})
	h.ExecuteWorkflow(CloseMonth, partnerReview(t, messy))
	require.NoError(t, h.GetWorkflowError())
	s := h.state()
	require.Equal(t, "Closed", s.Month)
	require.Zero(t, s.Report.Difference)
	require.Len(t, people(s), 6+6+1+1+1+1+1+1)
	last := s.Audit[len(s.Audit)-1]
	require.Equal(t, []string{"Omar", "sign off", "Waiting for sign-off", "Closed"}, []string{last.By, last.Action, last.From, last.To})
}

// Sending work back must not leave a firm of two with nobody who can approve.
func TestTwoPeopleCanAlwaysFinish(t *testing.T) {
	h := newHarness(t)
	h.play([]step{
		{"Asha", "propose fix", true},
		{"Omar", "send back", true},
		{"Asha", "propose fix", true},
		{"Asha", "approve", false},
		{"Omar", "approve", true},
		{"Asha", "submit", true},
		{"Omar", "send back", true},
		{"Asha", "submit", true},
		{"Asha", "sign off", false},
		{"Omar", "sign off", true},
	})
	h.ExecuteWorkflow(CloseMonth, partnerReview(t, "Harbor Coffee"))
	require.NoError(t, h.GetWorkflowError())
	require.Equal(t, "Closed", h.state().Month)
}

// When the month submits itself, whoever settled the last problem cannot sign it off.
func TestAutomaticSubmitStillNeedsAnotherPerson(t *testing.T) {
	h := newHarness(t)
	q := standard(t, messy)
	q.Flows.Month = partnerReview(t, messy).Flows.Month
	q.Flows.Month.Moves = slices.Clone(q.Flows.Month.Moves[:2])
	q.Flows.Month.Moves[0].Auto = true
	h.play([]step{{"Asha", "approve", true}, {"Asha", "dismiss", true}, {"Asha", "sign off", false}, {"Omar", "sign off", true}})
	h.ExecuteWorkflow(CloseMonth, q)
	require.NoError(t, h.GetWorkflowError())
	require.Equal(t, "Closed", h.state().Month)
}

// Books edited after the last check must not slip through a sign-off.
func TestSignOffChecksTheBooksAgain(t *testing.T) {
	h := newHarness(t)
	h.decide(time.Hour, true, func(State) Decision { return Decision{By: "Asha", Move: "submit"} })
	h.decide(2*time.Hour, true, func(State) Decision {
		h.ledger.Edit("Juniper Yoga", func(in []books.Entry) []books.Entry { return in[1:] })
		return Decision{By: "Omar", Move: "sign off"}
	})
	h.RegisterDelayedCallback(func() {
		s := h.state()
		require.Equal(t, "Waiting for sign-off", s.Month)
		require.Len(t, s.Open, 1)
		require.Equal(t, check.Missing, s.Open[0].Type)
		require.Equal(t, "sign off (not done)", people(s)[1].Action)
		h.CancelWorkflow()
	}, 3*time.Hour)
	h.ExecuteWorkflow(CloseMonth, partnerReview(t, "Juniper Yoga"))
}

func TestUnsafeStatesStopTheMonthEnd(t *testing.T) {
	h := newHarness(t)
	q := standard(t, messy)
	q.Flows.Month.States[1].Done = false
	h.ExecuteWorkflow(CloseMonth, q)
	require.ErrorContains(t, h.GetWorkflowError(), "these states cannot be used")
}
