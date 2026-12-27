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
	noon = "1798718400" // 31 December 2026, 12:00 UTC
	// An invoice from an earlier month, refunded and paid out in this one.
	inside = `{"id":"txn_1","type":"charge","amount":4210,"fee":214,"currency":"sgd","created":` + noon + `,"source":{"id":"ch_1","metadata":{"invoice":"T-1001"}}},
		{"id":"txn_2","type":"refund","amount":-1000,"fee":0,"currency":"sgd","created":` + noon + `,"source":{"id":"re_1","charge":"ch_0","metadata":{}}},
		{"id":"txn_3","type":"adjustment","reporting_category":"dispute","amount":-500,"fee":1500,"currency":"sgd","created":` + noon + `,"source":{"id":"du_1","charge":"ch_1"}},
		{"id":"txn_4","type":"stripe_fee","amount":-100,"fee":0,"currency":"sgd","created":` + noon + `,"source":null},
		{"id":"txn_5","type":"payout","amount":-896,"fee":0,"currency":"sgd","created":` + noon + `,"source":"po_1"}`
	later = `{"id":"txn_6","type":"payment","amount":900,"fee":60,"currency":"sgd","created":` + noon + `,"source":{"id":"py_1","metadata":{"invoice":"T-1002"}}}`
	sent  = `{"id":"po_1","amount":896,"currency":"sgd","created":` + noon + `,"arrival_date":` + noon + `,"automatic":true,"status":"paid"}`
)

func read(t *testing.T, change ...string) (books.Month, error) {
	t.Helper()
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		q, body := r.URL.Query(), ""
		during := q.Get("created[gte]") == "1796083200" && q.Get("created[lt]") == "1798761600"
		switch {
		case r.URL.Path == "/v1/payouts" && during:
			body = sent
		case r.URL.Path == "/v1/charges/ch_0":
			_, _ = w.Write([]byte(`{"id":"ch_0","metadata":{"invoice":"T-0900"}}`))
			return
		case q.Get("payout") == "po_1":
			body = inside
		case during: // the whole month, so the payout's movements come again
			body = inside + "," + later
		}
		body = strings.NewReplacer(change...).Replace(body)
		_, _ = w.Write([]byte(`{"object":"list","has_more":false,"data":[` + body + `]}`))
	})
	m := books.Month{
		Client: "Test", Currency: "SGD",
		Start: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	return m, c.Month(t.Context(), &m)
}

func TestAMonthFromStripe(t *testing.T) {
	m, err := read(t)
	require.NoError(t, err)
	require.NoError(t, check.Verify(m), "the payout equals what is inside it")
	var got []string
	for _, i := range m.Items {
		got = append(got, strings.Join([]string{i.ID, string(i.Kind), i.Reference, i.PayoutID, i.Gross.String(), i.Fee.String()}, " "))
	}
	require.Equal(t, []string{
		"ch_1 sale T-1001 po_1 42.10 2.14",
		"re_1 refund T-0900 po_1 -10.00 0.00",
		"txn_3 dispute T-1001 po_1 -5.00 15.00",
		"txn_4 fee  po_1 -1.00 0.00",
		"py_1 sale T-1002  9.00 0.60",
	}, got)
}

func TestWhatCannotBeCheckedIsNotLeftOut(t *testing.T) {
	for says, change := range map[string][]string{
		"sent by hand":       {`"automatic":true`, `"automatic":false`},
		"it is failed":       {`"status":"paid"`, `"status":"failed"`},
		"books are in SGD":   {`"currency":"sgd"`, `"currency":"usd"`},
		`calls this "topup"`: {`"type":"payment"`, `"type":"topup"`},
		"gave back a fee":    {`"fee":60`, `"fee":-60`},
	} {
		_, err := read(t, change...)
		require.ErrorContains(t, err, says)
	}
}
