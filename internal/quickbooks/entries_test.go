package quickbooks

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// ledger is shaped like a real answer from a test company.
const ledger = `{"Header":{"ReportName":"GeneralLedger","StartPeriod":"2026-12-01","EndPeriod":"2026-12-31","Currency":"AUD"},
"Columns":{"Column":[COLS]},"Rows":{"Row":[{"Header":{"ColData":[{"value":"Stripe","id":"99"}]},"Rows":{"Row":[
{"ColData":[{"value":"Beginning Balance"},{"value":""},{"value":""},{"value":""},{"value":""},{"value":""},{"value":""},{"value":"10.00"}],"type":"Data"},
LINES]},"Summary":{"ColData":[{"value":"Total for Stripe"}]},"type":"Section"}]}}`

// read answers with a ledger that has these lines, after changing some of it.
func read(t *testing.T, lines []string, change ...string) ([]books.Entry, error) {
	t.Helper()
	var cols, rows []string
	for name := range strings.SplitSeq(columns, ",") {
		cols = append(cols, `{"MetaData":[{"Name":"ColKey","Value":"`+name+`"}]}`)
	}
	for _, line := range lines {
		f := strings.Split(line, "|")
		rows = append(rows, `{"ColData":[{"value":"`+f[0]+`"},{"value":"`+f[1]+`","id":"`+f[2]+`"},{"value":"`+
			strings.Join(f[3:], `"},{"value":"`)+`"}],"type":"Data"}`)
	}
	body := strings.NewReplacer("COLS", strings.Join(cols, ","), "LINES", strings.Join(rows, ",")).Replace(ledger)
	c := company(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		require.Equal(t, "99 2026-12-01 2026-12-31", q.Get("account")+" "+q.Get("start_date")+" "+q.Get("end_date"))
		_, _ = w.Write([]byte(strings.NewReplacer(change...).Replace(body)))
	})
	return c.Entries(t.Context(), books.Month{
		Currency: "SGD", Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
	}, Accounts{Stripe: "99", Fees: "Stripe fees", Bank: "DBS", Disputes: "Disputes"})
}

func TestEntries(t *testing.T) {
	got, err := read(t, []string{
		"2026-12-05|Journal Entry|7|T-1|sale|Sales|SGD|1,240.00|1,050.10",
		"2026-12-05|Journal Entry|7|T-1||Stripe fees|SGD|-3.00|-2.14",
		"2026-12-06|Expense|8||T-1|Sales|SGD|-11.00|-10.00",
		"2026-12-07|Transfer|9|X|Payout po_1 to DBS|DBS|SGD|-20.00|-18.00",
		"2026-12-08|Journal Entry|11|||Exchange Gain or Loss|SGD|1.00|0.00",
		"2026-12-08|Expense|10|||Disputes|SGD|-20.00|-18.00",
	})
	require.NoError(t, err)
	var lines []string
	for _, e := range got {
		lines = append(lines, strings.Join([]string{e.ID, string(e.Kind), e.Reference, e.Amount.String(), e.Date.Format(time.DateOnly)}, " "))
	}
	require.Equal(t, []string{
		"JournalEntry:7 sale T-1 1050.10 2026-12-05",
		"JournalEntry:7#2 fee T-1 -2.14 2026-12-05",
		"Expense:8 refund  -10.00 2026-12-06",
		"Transfer:9 payout po_1 -18.00 2026-12-07",
		"Expense:10 dispute  -18.00 2026-12-08",
	}, lines)
}

func TestEntriesThatCannotBeTrusted(t *testing.T) {
	good := "2026-12-05|Journal Entry|7|T-1||Sales|SGD|12.00|8.00"
	for says, change := range map[string][]string{
		"but got 2026-12-02":    {`"StartPeriod":"2026-12-01"`, `"StartPeriod":"2026-12-02"`},
		"no nat_foreign_amount": {"nat_foreign_amount", "other"},
		`is in "USD"`:           {`"SGD"`, `"USD"`},
		"asked for account 99":  {`"id":"99"`, `"id":"13"`},
		"has no date":           {"2026-12-05", "Unable to display more data"},
		"is not a decimal":      {`"8.00"`, `"ten"`},
	} {
		got, err := read(t, []string{good}, change...)
		require.ErrorContains(t, err, says)
		require.Nil(t, got, "part of the books could look like all of them")
	}
}
