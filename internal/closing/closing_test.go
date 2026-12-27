package closing

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

const messy = "Fable Print Shop"

type harness struct {
	*testsuite.TestWorkflowEnvironment
	t      *testing.T
	ledger *ledger.Memory
	woken  int // how often it told the agent
}

func newHarness(t *testing.T) *harness {
	var months []books.Month
	for _, c := range sample.Firm() {
		months = append(months, c.Month)
	}
	h := &harness{(&testsuite.WorkflowTestSuite{}).NewTestWorkflowEnvironment(), t, ledger.NewMemory(months...), 0}
	h.OnSignalExternalWorkflow(mock.Anything, "agent-default-test-workflow-id", "", WakeSignal, nil).
		Return(func(string, string, string, string, any) error {
			h.woken++
			return errors.New("there is no agent, which must not matter")
		}).Maybe()
	h.RegisterActivity(&Activities{Ledger: h.ledger})
	return h
}

// decide sends a decision after a delay and checks whether it was accepted.
func (h *harness) decide(after time.Duration, accepted bool, make func(State) Decision) {
	h.RegisterDelayedCallback(func() {
		h.UpdateWorkflow(DecideUpdate, "", &testsuite.TestUpdateCallback{
			OnAccept:   func() { require.True(h.t, accepted, "the decision should have been refused") },
			OnReject:   func(err error) { require.False(h.t, accepted, "refused: %v", err) },
			OnComplete: func(_ any, err error) { require.NoError(h.t, err) },
		}, make(h.state()))
	}, after)
}

func (h *harness) state() (s State) {
	v, err := h.QueryWorkflow(StateQuery)
	require.NoError(h.t, err)
	require.NoError(h.t, v.Get(&s))
	return s
}

// standard asks for a month end with the default states.
func standard(t *testing.T, client string) Request {
	set, err := flows.Default()
	require.NoError(t, err)
	return Request{Client: client, Flows: set}
}

func (h *harness) finish(client string) (s State) {
	h.ExecuteWorkflow(CloseMonth, standard(h.t, client))
	require.True(h.t, h.IsWorkflowCompleted())
	require.NoError(h.t, h.GetWorkflowError())
	require.NoError(h.t, h.GetWorkflowResult(&s))
	return s
}

// people returns the audit lines for what a person did.
func people(s State) (out []Event) {
	for _, e := range s.Audit {
		if e.By != agent {
			out = append(out, e)
		}
	}
	return out
}

func sort(open []Item) (fixable, other []string) {
	for _, e := range open {
		if e.Fix != nil {
			fixable = append(fixable, e.ID)
		} else {
			other = append(other, e.ID)
		}
	}
	return fixable, other
}

func TestCleanBooksNeedNobody(t *testing.T) {
	s := newHarness(t).finish("Juniper Yoga")
	require.Equal(t, "Closed", s.Month)
	require.Len(t, s.Audit, 2, "the agent checks, then closes the month")
}

func TestApprovingAndDismissingFinishesTheMonth(t *testing.T) {
	h := newHarness(t)
	h.decide(time.Hour, true, func(s State) Decision {
		fixable, _ := sort(s.Open)
		return Decision{By: "Asha", Move: "approve", On: fixable}
	})
	h.decide(2*time.Hour, true, func(s State) Decision {
		_, other := sort(s.Open)
		return Decision{By: "Asha", Move: "dismiss", On: other, Note: "Confirmed with the client"}
	})
	s := h.finish(messy)
	require.Empty(t, s.Open)
	require.Zero(t, s.Report.Difference)
	require.Len(t, s.Settled, 2)
	require.Len(t, people(s), 8, "every exception needs its own line")
	require.Equal(t, 3, h.woken, "for each decision and at the end")
	for _, r := range s.Records {
		require.NotEqual(t, "Fix applied", r.State, "the next check should have confirmed %s", r.ID)
	}
}

func TestSilenceIsNeverApproval(t *testing.T) {
	h := newHarness(t)
	h.RegisterDelayedCallback(func() {
		s := h.state()
		require.Len(t, s.Open, 8)
		require.Empty(t, people(s))
		require.Len(t, s.Audit, 1+9, "one check, and a reminder every three days")
		h.CancelWorkflow()
	}, 28*24*time.Hour)
	h.ExecuteWorkflow(CloseMonth, standard(t, messy))
	require.Error(t, h.GetWorkflowError())
}
