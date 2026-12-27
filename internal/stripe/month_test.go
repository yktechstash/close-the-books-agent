package stripe

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
)

const (
	refund = `{"id":"txn_2","type":"refund","amount":-1000,"currency":"sgd","created":1798718400,"source":{"id":"re_1","charge":"ch_1"}}`
	inside = refund + `,
		{"id":"txn_1","type":"charge","amount":4210,"fee":214,"currency":"sgd","created":1795953600,"source":{"id":"ch_1","metadata":{"invoice":"T-1001"}}},
		{"id":"txn_5","type":"payout","amount":-2996,"currency":"sgd","created":1798718400,"source":"po_1"}`
	before = `{"id":"po_0","amount":500,"currency":"sgd","created":1795953600,"arrival_date":1796126400,"automatic":true,"status":"paid"}`
	first  = `{"id":"txn_0","type":"charge","amount":500,"currency":"sgd","created":1795953600,"source":{"id":"ch_0"}}`
	moved  = refund + `,{"id":"txn_6","type":"payment","amount":900,"fee":60,"currency":"sgd","created":1798718400,"source":{"id":"py_1"}}`
	sent   = `{"id":"po_1","amount":2996,"currency":"sgd","created":1798718400,"arrival_date":1798804800,"automatic":true,"status":"paid"}`
)

// december reads a month from a stand-in for Stripe, after changing some of its answers.
func december(t *testing.T, change ...string) (books.Month, error) {
	t.Helper()
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		q, body := r.URL.Query(), "not expected"
		during := q.Get("created[gte]") == "1796083200" && q.Get("created[lt]") == "1798761600"
		whole := q.Get("expand[]") == "data.source" // without it, sources are only IDs
		switch {
		case r.URL.Path == "/v1/payouts" && q.Get("created[lt]") == "1796083200" && q.Get("arrival_date[gte]") == "1796083200":
			body = before
		case q.Get("payout") == "po_0" && whole:
			body = first
		case r.URL.Path == "/v1/payouts" && during:
			body = sent
		case q.Get("payout") == "po_1" && whole:
			body = inside
		case during && whole:
			body = moved
		}
		body = strings.NewReplacer(change...).Replace(body)
		_, _ = w.Write([]byte(`{"object":"list","has_more":false,"data":[` + body + `]}`))
	})
	return c.Month(t.Context(), books.Month{
		Client: "Test", Currency: "SGD",
		Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
	})
}

func TestAMonthFromStripe(t *testing.T) {
	m, err := december(t)
	require.NoError(t, err)
	require.NoError(t, check.Verify(m), "each payout equals what is inside it")
	m.Bank = []books.BankLine{{ID: "b", Description: "STRIPE po_0", Amount: 5_000_000, Date: m.Start}}
	r, err := check.Run(m)
	require.NoError(t, err)
	require.Len(t, r.BankMatches, 1, "sent in November, but received in December")
	var got []string
	for _, i := range m.Items {
		got = append(got, strings.Join([]string{i.ID, i.Reference, i.PayoutID, i.Created.Format(time.DateOnly)}, " "))
	}
	require.Equal(t, []string{
		"ch_0  po_0 2026-11-29",
		"re_1 T-1001 po_1 2026-12-31", // in both lists, but counted once
		"ch_1 T-1001 po_1 2026-11-29", // from an earlier month
		"py_1   2026-12-31",           // not paid out yet
	}, got)
}

func TestWhatCannotBeCheckedStopsTheMonth(t *testing.T) {
	for says, change := range map[string][]string{
		"sent by hand":       {`"automatic":true`, `"automatic":false`},
		"it is failed":       {`"status":"paid"`, `"status":"failed"`},
		"it is canceled":     {`"status":"paid"`, `"status":"canceled"`},
		"books are in SGD":   {`"sgd"`, `"usd"`},
		`calls this "topup"`: {`"type":"payment"`, `"type":"topup"`},
	} {
		m, err := december(t, change...)
		require.ErrorContains(t, err, says)
		require.Empty(t, m, "half a month could look like a whole one")
	}
}
