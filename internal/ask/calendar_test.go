package ask

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var dubai = time.FixedZone("Dubai", 4*60*60)

func TestCalendar(t *testing.T) {
	sunday := calendar{time.Date(2026, 12, 27, 1, 30, 0, 0, dubai)} // still Saturday in UTC
	for text, want := range map[string]string{
		"Today?":               "2026-12-27 2026-12-28",
		"yesterday":            "2026-12-26 2026-12-27",
		"day before yesterday": "2026-12-25 2026-12-26",
		"last 15 days":         "2026-12-13 2026-12-28",
		"last 15 dayss":        "2026-12-13 2026-12-28",
		"last 15 ddays":        "2026-12-13 2026-12-28",
		"past fifteen days":    "2026-12-13 2026-12-28",
		"last couple of weeks": "2026-12-14 2026-12-28",
		"yesterday's":          "2026-12-26 2026-12-27",
		"past week":            "2026-12-21 2026-12-28",
		"past 2 months":        "2026-10-28 2026-12-28",
		"3 days ago":           "2026-12-24 2026-12-25",
		"3 dayss ago":          "2026-12-24 2026-12-25",
		"this week":            "2026-12-21 2026-12-28",
		"last week":            "2026-12-14 2026-12-21",
		"this month":           "2026-12-01 2027-01-01",
		"last month":           "2026-11-01 2026-12-01",
		"Tuesday":              "2026-12-22 2026-12-23",
		"last Sunday":          "2026-12-20 2026-12-21",
	} {
		words := strings.Fields(text)
		s, ok := sunday.read(words, 0)
		require.True(t, ok, text)
		require.Equal(t, len(words), s.words, text)
		require.Equal(t, want, s.From.Format(time.DateOnly)+" "+s.Until.Format(time.DateOnly), text)
		require.Equal(t, dubai, s.Until.Location(), text)
	}
	for _, text := range []string{"last", "last 0 days", "15 days", "week", "last invoice", "every 3 days", ""} {
		_, ok := sunday.read(strings.Fields(text), 0)
		require.False(t, ok, text)
	}

	require.Equal(t, "2026-02-28", calendar{time.Date(2026, 5, 31, 0, 0, 0, 0, dubai)}.ago(3, "month").Format(time.DateOnly))
}
