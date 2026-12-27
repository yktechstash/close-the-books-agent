package stripe

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

func TestWhatAMovementIs(t *testing.T) {
	const of = `"fee":0,"currency":"sgd","created":1798718400,"source":`
	for body, want := range map[string]string{
		`{"type":"charge","amount":4210,"fee":214,"currency":"sgd","source":{"id":"ch_1","metadata":{"invoice":"T-1"}}}`:                  "ch_1 sale T-1 42.10 2.14",
		`{"type":"payment","amount":900,` + of + `{"id":"py_1"}}`:                                                                         "py_1 sale  9.00 0.00",
		`{"type":"refund","amount":-1000,` + of + `{"id":"re_1","charge":"ch_1"}}`:                                                        "re_1 refund T-1 -10.00 0.00",
		`{"type":"refund","amount":-1000,` + of + `{"id":"re_2","charge":"ch_0"}}`:                                                        "re_2 refund T-0 -10.00 0.00",
		`{"id":"txn_3","type":"adjustment","reporting_category":"dispute","amount":-500,` + of + `{"id":"du_1","charge":"ch_1"}}`:         "txn_3 dispute T-1 -5.00 0.00",
		`{"id":"txn_4","type":"adjustment","reporting_category":"dispute_reversal","amount":500,` + of + `{"id":"du_1","charge":"ch_1"}}`: "txn_4 dispute T-1 5.00 0.00",
		`{"id":"txn_5","type":"stripe_fee","amount":-100,` + of + `null}`:                                                                 "txn_5 fee  -1.00 0.00",

		`{"type":"stripe_fee","amount":100,` + of + `null}`:                              "a fee of 1.00 cannot",
		`{"type":"topup","amount":900,` + of + `null}`:                                   `calls this "topup"`,
		`{"type":"payment_refund","amount":1000,` + of + `{"id":"re_1"}}`:                "a refund of 10.00 cannot",
		`{"type":"charge","amount":900,` + of + `null}`:                                  "which sale this is",
		`{"type":"charge","amount":900,"currency":"usd","source":"ch_1"}`:                "books are in SGD",
		`{"type":"charge","amount":900,"fee":-60,"currency":"sgd","source":"ch_1"}`:      "gave back a fee",
		`{"type":"refund","amount":-1000,` + of + `{"id":"re_3","charge":"ch_wrong"}}`:   "did not return the sale",
		`{"type":"refund","amount":-1000,` + of + `{"id":"re_4","charge":"ch_missing"}}`: "404",
	} {
		t.Run(want, func(t *testing.T) {
			c := fake(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/charges/ch_missing" {
					w.WriteHeader(http.StatusNotFound)
				}
				_, _ = w.Write([]byte(`{"id":"ch_0","metadata":{"invoice":"T-0"}}`))
			})
			r := reader{client: c, currency: "SGD", invoices: map[string]string{"ch_1": "T-1"}}
			var m movement
			require.NoError(t, json.Unmarshal([]byte(body), &m))
			i, err := r.item(t.Context(), m)
			if err != nil {
				require.ErrorContains(t, err, want)
				return
			}
			require.Equal(t, want, strings.Join([]string{i.ID, string(i.Kind), i.Reference, i.Gross.String(), i.Fee.String()}, " "))
			if i.Kind != books.Sale {
				require.Equal(t, time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC), i.Created)
			}
		})
	}
}
