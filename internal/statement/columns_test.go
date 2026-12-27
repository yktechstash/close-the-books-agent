package statement

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWhichWayTheMoneyWent(t *testing.T) {
	head := []string{"amount", "debit", "credit", "type", "dr/cr"}
	for want, cells := range map[string][]string{
		"1207.08": {"1,207.08", "", "", "Credit"},
		"-18.50":  {"", "18.50", "0.00", ""},
		"5.00":    {"", "", "5", ""},
		"-5.00":   {"-5.00", "5.00", "", "DR"},
		"6.00":    {"6.00", "", "", "", "CR"},
	} {
		got, err := moved(head, cells, "SGD")
		require.NoError(t, err)
		require.Equal(t, want, got.String())
	}
	for says, cells := range map[string][]string{
		`"" is not an amount`:    {"", "", "", ""},
		"is not an amount":       {"1.234,5", "", "", ""},
		"not marked as money in": {"5.00", "", "", "DR"},
		"has no minus sign":      {"5.00", "", "", "", "D"},
		"both in and out":        {"", "5", "5", ""},
		"has a minus sign":       {"", "-5", "", ""},
	} {
		_, err := moved(head, cells, "SGD")
		require.ErrorContains(t, err, says)
	}
	_, err := moved(head, []string{"5.50"}, "JPY")
	require.ErrorContains(t, err, "not a whole amount in JPY")
}
