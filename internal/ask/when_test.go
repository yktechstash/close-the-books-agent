package ask

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The question, the period that ends before the second date, and the words left.
type whenCase struct{ text, period, rest string }

func testWhen(t *testing.T, now time.Time, cases []whenCase) {
	for _, c := range cases {
		p, rest, err := When(c.text, now)
		require.NoError(t, err, c.text)
		require.Equal(t, c.period, p.From.Format(time.DateOnly)+" "+p.Until.Format(time.DateOnly), c.text)
		require.Equal(t, c.rest, rest, c.text)
		require.Equal(t, now.Location(), p.Until.Location(), c.text)
		require.True(t, p.Said, c.text)
	}
}

func TestWhen(t *testing.T) {
	now := time.Date(2026, 12, 27, 1, 30, 0, 0, dubai) // a Sunday, and still Saturday in UTC
	testWhen(t, now, []whenCase{
		{"What happened to PO_2 in the last 15 days?", "2026-12-13 2026-12-28", "What happened to PO_2"},
		{"show over the past fifteen days", "2026-12-13 2026-12-28", "show"},
		{"did anyone start over in this month", "2026-12-01 2027-01-01", "did anyone start over"},
		{"the past week", "2026-12-21 2026-12-28", ""},
		{"past 2 months", "2026-10-28 2026-12-28", ""},
		{"everything since 3 days ago", "2026-12-24 2026-12-28", "everything"},
		{"what changed today?", "2026-12-27 2026-12-28", "what changed"},
		{"since yesterday", "2026-12-26 2026-12-28", ""},
		{"the day before yesterday", "2026-12-25 2026-12-26", ""},
		{"the fixes from last month", "2026-11-01 2026-12-01", "the fixes"},
		{"this week", "2026-12-21 2026-12-28", ""},
		{"last week", "2026-12-14 2026-12-21", ""},
		{"since last month", "2026-11-01 2026-12-28", ""},
		{"this month", "2026-12-01 2027-01-01", ""},
		{"on Tuesday", "2026-12-22 2026-12-23", ""},
		{"last Sunday", "2026-12-20 2026-12-21", ""},
		{"since Friday", "2026-12-25 2026-12-28", ""},
		{"before yesterday", "0001-01-01 2026-12-26", ""},
		{"has it ever been wrong", "0001-01-01 2026-12-28", "has it ever been wrong"},
	})
	testWhen(t, time.Date(2026, 5, 31, 9, 0, 0, 0, dubai), []whenCase{{"since 3 months ago", "2026-02-28 2026-06-01", ""}})

	p, rest, err := When("what happened every 3 days?", now)
	require.NoError(t, err)
	require.Equal(t, Period{From: time.Date(2026, 12, 13, 0, 0, 0, 0, dubai), Until: time.Date(2026, 12, 28, 0, 0, 0, 0, dubai)}, p)
	require.Equal(t, "what happened every 3 days?", rest)
}
