package ask

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
)

func TestStanding(t *testing.T) {
	b := Books{Client: "Harbor Coffee", Currency: "USD"}
	require.Equal(t, []string{"This month end has not been started yet."}, Standing(b, nil).Facts)
	require.Equal(t, []string{"The first check is not finished yet."}, Standing(b, &closing.State{Busy: true}).Facts)

	s := closing.State{Report: check.Report{Start: time.Date(2026, 11, 1, 0, 0, 0, 0, dubai), Difference: -12_500_000}, Open: []closing.Item{{
		Exception: check.Exception{ID: "missing:re_1@1", Effect: -12_500_000}, Explanation: explain.Explanation{Title: "Missing refund"}, State: "open",
	}}}
	a := Standing(b, &s)
	require.Equal(t, "Harbor Coffee, now", a.Title)
	require.Equal(t, []string{"The books for November 2026 are USD 12.50 too low.", "1 problem is waiting for a decision."}, a.Facts)
	require.Len(t, a.Lines, 1)
	require.Equal(t, "Missing refund", a.Lines[0].Title)
	require.Empty(t, a.Notes)

	s.Open, s.Busy = nil, true
	a = Standing(b, &s)
	require.Contains(t, a.Facts, "Nothing is waiting for a decision.")
	require.Contains(t, a.Notes[0], "being checked")
}

func TestRefusal(t *testing.T) {
	require.Contains(t, Refusal(Question{About: Order}).Facts[0], "can't change, approve or send")
	require.Contains(t, Refusal(Question{About: Other}).Facts[0], "only answer questions")
}
