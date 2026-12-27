package ask

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReadDate(t *testing.T) {
	for text, want := range map[string]date{
		"5 December":         {0, 12, 5, 5},
		"5th of December":    {0, 12, 5, 5},
		"Dec 5th":            {0, 12, 5, 5},
		"Sept. 5, 2025":      {2025, 9, 5, 5},
		"2026-11-30":         {2026, 11, 30, 30},
		"November":           {0, 11, 0, 0},
		"May 2025":           {2025, 5, 0, 0},
		"1-10 December":      {0, 12, 1, 10},
		"1 to 10 December":   {0, 12, 1, 10},
		"December 1-10 2025": {2025, 12, 1, 10},
	} {
		words := strings.Fields(text)
		got, n := readDate(words, 0)
		require.Equal(t, want, got, text)
		require.Equal(t, len(words), n, text)
	}
	for _, text := range []string{"may 3 invoices be closed", "12 may be wrong", "march on", "INV-2026-11-30", "1040", "32 December", "5 invoices", ""} {
		_, n := readDate(strings.Fields(text), 0)
		require.Zero(t, n, text)
	}
	_, n := readDate(strings.Fields("in may"), 1)
	require.Equal(t, 1, n)
}

func TestBegun(t *testing.T) {
	now := time.Date(2026, 12, 27, 1, 30, 0, 0, dubai)
	for want, d := range map[string]date{
		"2026-12-05 2026-12-06": {0, 12, 5, 5},
		"2025-12-30 2025-12-31": {0, 12, 30, 30},
		"2026-12-01 2027-01-01": {0, 12, 0, 0},
		"2024-02-29 2024-03-01": {0, 2, 29, 29},
		"2030-05-01 2030-05-11": {2030, 5, 1, 10},
	} {
		p, ok := d.begun(calendar{now}, now)
		require.True(t, ok, want)
		require.Equal(t, want, p.From.Format(time.DateOnly)+" "+p.Until.Format(time.DateOnly))
	}
	_, ok := date{0, 2, 30, 30}.begun(calendar{now}, now)
	require.False(t, ok, "there is no 30 February")
}
