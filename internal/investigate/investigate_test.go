package investigate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

func TestLook(t *testing.T) {
	m := sample.Firm()[2].Month
	r, err := check.Run(m)
	require.NoError(t, err)
	cases := Look(m, r, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	require.Len(t, r.Exceptions, 8)
	require.Len(t, cases, 6, "two sales after fees are one habit, and a dispute goes with its fee")

	fees := cases[0]
	require.Equal(t, "2 sales entered after fees", fees.Title)
	require.Len(t, fees.Parts, 2)
	require.Equal(t, []string{"ch_12", "ch_12/fee", "qb_ch_12"}, fees.Parts[0].Records)
	require.Equal(t, "qb_ch_12 shows USD 386.72, which is the sale of USD 398.58 less Stripe's fee of USD 11.86.", fees.Evidence[0])

	require.Equal(t, []string{"bank:po_2"}, cases[len(cases)-1].Parts[0].Records)

	soon := Look(m, r, time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC))
	for _, c := range soon {
		if c.Title == "Missing from the books: refund on invoice 1003" {
			require.True(t, c.Early, "2 days old")
			require.Contains(t, c.Next, "Wait")
		}
	}
}
