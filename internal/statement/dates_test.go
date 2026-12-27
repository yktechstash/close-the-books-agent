package statement

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDays(t *testing.T) {
	for name, texts := range map[string][]string{
		"year first":      {"2026-12-03", "2026-12-31"},
		"no separators":   {"20261203", "20261231"},
		"day first":       {"03/12/2026", "31/12/2026"},
		"month first":     {"12/3/2026", "12/31/2026"},
		"short year":      {"3.12.26", "31.12.26"},
		"month as a word": {"03-Dec-2026", "31 Dec 2026"},
		"full month":      {"3 December 2026", "31 December 2026"},
	} {
		got, err := days([]date{{2, texts[0]}, {3, texts[1]}})
		require.NoError(t, err, name)
		require.Equal(t, []string{"2026-12-03", "2026-12-31"}, []string{got[0].Format(time.DateOnly), got[1].Format(time.DateOnly)}, name)
	}
}

func TestDaysThatCannotBeTrusted(t *testing.T) {
	_, err := days([]date{{2, "03/12/2026"}, {3, "04/12/2026"}})
	require.ErrorContains(t, err, "day first or month first")

	same, err := days([]date{{2, "12/12/2026"}})
	require.NoError(t, err, "it is the same day both ways")
	require.Len(t, same, 1)

	_, err = days([]date{{2, "31/12/2026"}, {7, "12/31/2026"}})
	require.ErrorContains(t, err, `line 7: the date "12/31/2026"`)

	_, err = days([]date{{2, "2026-12-03"}, {3, ""}})
	require.ErrorContains(t, err, "line 3")

	none, err := days(nil)
	require.NoError(t, err)
	require.Empty(t, none)
}
