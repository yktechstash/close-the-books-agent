package ask

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWhen(t *testing.T) {
	dubai := time.FixedZone("Dubai", 4*60*60)
	now := time.Date(2026, 12, 27, 1, 30, 0, 0, dubai) // a Sunday, and still Saturday in UTC
	for text, want := range map[string]string{
		"what happened in last 15 days": "2026-12-12 2026-12-28",
		"over the past fifteen days":    "2026-12-12 2026-12-28",
		"the past week":                 "2026-12-20 2026-12-28",
		"the last couple of weeks":      "2026-12-13 2026-12-28",
		"since 3 days ago":              "2026-12-24 2026-12-28",
		"past 2 months":                 "2026-10-27 2026-12-28",
		"what changed today?":           "2026-12-27 2026-12-28",
		"and yesterday":                 "2026-12-26 2026-12-27",
		"this week":                     "2026-12-21 2026-12-28",
		"last week":                     "2026-12-14 2026-12-21",
		"on Tuesday":                    "2026-12-22 2026-12-23",
		"last Sunday":                   "2026-12-20 2026-12-21",
		"since Friday":                  "2026-12-25 2026-12-28",
		"this month":                    "2026-12-01 2027-01-01",
		"last month":                    "2026-11-01 2026-12-01",
		"has it ever been wrong":        "0001-01-01 2026-12-28",
	} {
		p, _ := When(text, now)
		require.True(t, p.Said, text)
		require.Equal(t, want, p.From.Format(time.DateOnly)+" "+p.Until.Format(time.DateOnly), text)
		require.Equal(t, dubai, p.Until.Location(), text)
	}
	for _, text := range []string{"what happened?", "who may approve", "every 3 days"} {
		p, _ := When(text, now)
		require.False(t, p.Said, text)
		require.Equal(t, "2026-12-12", p.From.Format(time.DateOnly), "the usual 15 days")
	}
}
