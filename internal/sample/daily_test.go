package sample

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
)

func TestBakery(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 6, 0, 0, 0, time.UTC) }
	m := Bakery(day(1))
	require.Equal(t, "Corner Bakery December", m.Client)
	for d := 1; d <= 31; d++ {
		m = Bake(m, day(d))
		require.Equal(t, Bakery(day(d)), m, "day by day comes to the same as all at once")
		r, err := check.Run(m)
		require.NoError(t, err, "day %d", d)
		mistakes := d/5 + (d+1)/5 + 2*((d+2)/5) + (d+3)/5 // one of each kind every five days, and a forgotten sale also lacks its fee
		if d%7 == 4 || d%7 == 5 {
			mistakes += 2 // the one that is entered late
		}
		if d > 2 && d < 28 && (d%7 == 1 || d%7 == 2) {
			mistakes++ // the payout that is still on its way, which the last week of a month allows for
		}
		require.Len(t, r.Exceptions, mistakes, "day %d", d)
	}
	require.Equal(t, m, Bake(m, m.End.AddDate(0, 0, 5)), "nothing is added after the month")

	early := time.Date(2027, 1, 1, 5, 0, 0, 0, time.FixedZone("Singapore", 8*60*60))
	require.Equal(t, m, Bakery(early), "it is still December")

	fixed := append([]books.Entry(nil), m.Entries[1:]...)
	m.Entries = fixed
	require.Equal(t, fixed, Bake(m, day(31)).Entries, "what people changed stays")
}

// Someone who approves every fix on the day it comes up never sees the same sale again.
func TestBakeryAfterFixes(t *testing.T) {
	start := time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	m := Bakery(start)
	for d := range 31 {
		m = Bake(m, start.AddDate(0, 0, d))
		fixed := 0
		for more := true; more; { // some fixes only come up after others
			r, err := check.Run(m)
			require.NoError(t, err)
			more = false
			for _, e := range r.Exceptions {
				if e.Fix != nil {
					m.Entries, more = e.Fix.Apply(m.Entries), true
					fixed++
				}
			}
		}
		require.LessOrEqual(t, fixed, 4, "day %d", d+1)
	}
	require.Len(t, m.Entries, 2*len(m.Items)+len(m.Payouts), "every sale, fee and payout is there once")
}
