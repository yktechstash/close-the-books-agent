package ask

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRanges(t *testing.T) {
	testWhen(t, time.Date(2026, 12, 27, 1, 30, 0, 0, dubai), []whenCase{
		{"What did Sam reject on 5 December?", "2026-12-05 2026-12-06", "What did Sam reject"},
		{"payments from Acme on Dec 5th", "2026-12-05 2026-12-06", "payments from Acme"},
		{"on 30 December", "2025-12-30 2025-12-31", ""},
		{"on 2026-11-30", "2026-11-30 2026-12-01", ""},
		{"on Monday 7 December", "2026-12-07 2026-12-08", ""},
		{"in November", "2026-11-01 2026-12-01", ""},
		{"November payments", "2026-11-01 2026-12-01", "payments"},
		{"May 2025", "2025-05-01 2025-06-01", ""},
		{"in may", "2026-05-01 2026-06-01", ""},
		{"the last week of November", "2026-11-01 2026-12-01", ""},
		{"since 5 December", "2026-12-05 2026-12-28", ""},
		{"until 5 December", "0001-01-01 2026-12-06", ""},
		{"on 29 February", "2024-02-29 2024-03-01", ""},

		{"1 December to 10 December", "2026-12-01 2026-12-11", ""},
		{"from 1 to 10 December", "2026-12-01 2026-12-11", ""},
		{"December 1-10", "2026-12-01 2026-12-11", ""},
		{"from 1 December to 31 December", "2026-12-01 2027-01-01", ""},
		{"from 1 November to 5 December 2025", "2025-11-01 2025-12-06", ""},
		{"between 20 December and 5 January 2026", "2025-12-20 2026-01-06", ""},
		{"between March and May", "2026-03-01 2026-06-01", ""},
		{"between March and June", "2026-03-01 2026-07-01", ""},
		{"paid last month through Stripe", "2026-11-01 2026-12-01", "paid through Stripe"},
		{"what happened to yesterday's payment", "2026-12-26 2026-12-27", "what happened to payment"},
		{"from Friday to Sunday", "2026-12-25 2026-12-28", ""},
		{"up to yesterday", "0001-01-01 2026-12-27", "up to"},
		{"the May invoices", "2026-05-01 2026-06-01", "invoices"},
		{"what was fixed a week ago", "2026-12-20 2026-12-21", "what was fixed"},
		{"did someone start over yesterday", "2026-12-26 2026-12-27", "did someone start over"},
		{"this year", "2026-01-01 2027-01-01", ""},
		{"June payments", "2026-06-01 2026-07-01", "payments"},
		{"payout 3 December", "2026-12-03 2026-12-04", "payout"},
		{"December 5 to 10", "2026-12-05 2026-12-11", ""},
		{"from the 1st to the 10th of December", "2026-12-01 2026-12-11", ""},
		{"from 1 December up to now", "2026-12-01 2026-12-28", ""},
		{"what did June approve in November", "2026-11-01 2026-12-01", "what did June approve"},
		{"from 5 December to today", "2026-12-05 2026-12-28", ""},
		{"since 1 December until yesterday", "2026-12-01 2026-12-27", ""},
		{"yesterday and today", "2026-12-26 2026-12-28", ""},
	})
	testWhen(t, time.Date(2027, 1, 2, 9, 0, 0, 0, dubai), []whenCase{{"from 20 December to 5 January", "2026-12-20 2027-01-06", ""}})

	now := time.Date(2026, 12, 27, 1, 30, 0, 0, dubai)
	for _, text := range []string{
		"may 3 invoices be closed", "invoice 12 may be wrong", "did they agree to march", "invoice INV-2026-11-30", "who approved 1040",
		"did June reject it", "the year end accrual", "what happened to the 2nd payout", "the Christmas party invoice", "invoice 2026", "what happened to invoices 12 and 15",
	} {
		p, rest, err := When(text, now)
		require.NoError(t, err, text)
		require.False(t, p.Said, text)
		require.Equal(t, text, rest)
	}
	for _, text := range []string{
		"on 30 February", "10 December to 1 December", "from today to yesterday", "since 5 December 2030",
		"this week and last week", "on Friday last week", "in November last month", "from 1 December to Friday 11 December",
		"since the end of November", "the week of 7 December", "list of changes at the end of November",
		"from 1 December to the end of the month", "in Q4", "last night", "at the weekend", "in the last hour", "changes for 12/5", "since Christmas", "in 2026", "on 12/5", "on the 5th", "in the last 2 hours", "1 December to the present",
	} {
		_, _, err := When(text, now)
		require.ErrorIs(t, err, ErrUnclear, text)
	}
}
