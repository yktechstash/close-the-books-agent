package ask

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
	"github.com/yktechstash/close-the-books-agent/internal/history"
)

func TestStanding(t *testing.T) {
	november := time.Date(2026, 11, 1, 0, 0, 0, 0, dubai)
	b := Books{Client: "Harbor Coffee", Currency: "USD", Past: []history.Event{{Kind: history.Checked, Month: november, At: time.Date(2026, 12, 3, 5, 0, 0, 0, time.UTC)}}}
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, dubai)
	require.Equal(t, []string{"This month end has not been started yet."}, Standing(Question{}, b, nil, now).Facts)
	require.Equal(t, []string{"The first check is not finished yet."}, Standing(Question{}, b, &closing.State{Busy: true}, now).Facts)

	s := closing.State{Report: check.Report{Start: november, Difference: -12_500_000}, Open: []closing.Item{{
		Exception: check.Exception{ID: "missing:re_1@1", Effect: -12_500_000}, Explanation: explain.Explanation{Title: "Missing refund"}, State: "open",
	}}}
	a := Standing(Question{}, b, &s, now)
	require.Equal(t, "Harbor Coffee, now", a.Title)
	require.Equal(t, []string{"The books for November 2026 are USD 12.50 too low.", "1 problem is waiting for a decision."}, a.Facts)
	require.Len(t, a.Lines, 1)
	require.Equal(t, "Missing refund", a.Lines[0].Title)
	require.Equal(t, []string{"The last check was on 3 December 2026 at 09:00."}, a.Notes)

	require.Equal(t, []string{"1 problem about re_1 is waiting for a decision."}, Standing(Question{Find: "re_1"}, b, &s, now).Facts)
	require.Equal(t, []string{"Nothing about 1040 is waiting for a decision."}, Standing(Question{Find: "1040"}, b, &s, now).Facts)

	s.Open, s.Busy, s.Month = nil, true, "Waiting for sign-off"
	a = Standing(Question{Person: "Priya"}, b, &s, now)
	require.Contains(t, a.Facts, `The month end itself is at "Waiting for sign-off".`)
	require.Contains(t, a.Notes[0], "everyone")
	require.Contains(t, a.Facts, "Nothing is waiting for a decision.")
	require.Contains(t, a.Notes[2], "being checked")
}

func TestRefusal(t *testing.T) {
	require.Contains(t, Refusal(Question{About: Order}).Facts[0], "can't change, approve or send")
	require.Contains(t, Refusal(Question{About: Other}).Facts[0], "only answer questions")
}
