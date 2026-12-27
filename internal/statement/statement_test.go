package statement

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// read returns the lines as "date amount description".
func read(t *testing.T, file string) []string {
	t.Helper()
	lines, err := Read(strings.NewReader(file), "SGD")
	require.NoError(t, err)
	var out []string
	for _, l := range lines {
		out = append(out, l.Date.Format(time.DateOnly)+" "+l.Amount.String()+" "+l.Description)
	}
	return out
}

func TestOneAmountColumn(t *testing.T) {
	require.Equal(t, []string{"2026-12-30 1207.08 STRIPE po_1", "2026-12-31 -1800.00 RENT, DECEMBER"}, read(t,
		"\ufeff\"Date\",Description,Amount\n2026-12-30,STRIPE po_1,\"1,207.08\"\n\n2026-12-31,\"RENT, DECEMBER\",-1800\n"))
}

func TestMoneyInAndOutColumns(t *testing.T) {
	require.Equal(t, []string{"2026-12-30 207.08 GIRO STRIPE", "2026-12-31 -18.50 FEE"}, read(t,
		"Account:,000\n\nTransaction Date,Reference,Debit Amount,Credit Amount,Transaction Ref1\n"+
			"30 Dec 2026,GIRO,,207.08,STRIPE,\n31 Dec 2026,FEE,18.50,0.00,\n"))
}

func TestTheSameFileGivesTheSameIDs(t *testing.T) {
	file := "Date,Description,Amount\n2026-12-30,STRIPE,5.00\n2026-12-30,STRIPE,5.00\n"
	one, err := Read(strings.NewReader(file), "SGD")
	require.NoError(t, err)
	two, err := Read(strings.NewReader(file), "SGD")
	require.NoError(t, err)
	require.Equal(t, one, two)
	require.NotEqual(t, one[0].ID, one[1].ID, "two equal deposits are still two deposits")
}

func TestFilesThatAreNotUnderstood(t *testing.T) {
	const one = "Date,Description,Amount\n"
	for file, says := range map[string]string{
		"":                                 "no row names",
		"Date,Amount\n2026-12-30,5\n":      "no row names",
		one + "2026-12-30,STRIPE,\n":       `line 2: "" is not an amount`,
		one + "2026-12-30,STRIPE,1,234.50": "more cells",
		"Date,Description,Amount,Currency\n2026-12-30,STRIPE,5,USD":   "is in USD, but the books are in SGD",
		"Date,Description,Amount,Status\n2026-12-30,STRIPE,5,Pending": `is marked "Pending"`,
		one + "Closing balance,,5.00":                                 "cannot be read",
	} {
		_, err := Read(strings.NewReader(file), "SGD")
		require.ErrorContains(t, err, says, file)
	}
	_, err := Read(strings.NewReader(one), "CHF")
	require.ErrorContains(t, err, "not supported")
}

func TestDuring(t *testing.T) {
	lines, err := Read(strings.NewReader("Date,Description,Amount\n2026-11-30,A,1\n2026-12-01,B,2\n2026-12-31,C,3\n2027-01-01,D,4\n"), "SGD")
	require.NoError(t, err)
	december := books.Month{Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	got, err := During(december, lines)
	require.NoError(t, err)
	require.Equal(t, lines[1:3], got)
	_, err = During(december, lines[:1])
	require.ErrorContains(t, err, "December 2026")
}
