package shop

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTrade(t *testing.T) {
	var asked []string
	status := "succeeded"
	stripe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer rk_test_1", r.Header.Get("Authorization"))
		asked = append(asked, r.Header.Get("Idempotency-Key")+" "+r.FormValue("metadata[invoice]")+r.FormValue("charge"))
		_, _ = w.Write([]byte(`{"status":"` + status + `","latest_charge":"ch_1"}`))
	}))
	defer stripe.Close()
	s, err := Open("rk_test_1")
	require.NoError(t, err)
	s.base = stripe.URL

	fifth := time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)
	require.NoError(t, s.Trade(t.Context(), fifth))
	require.Equal(t, []string{"T-270105-1 T-270105-1", "T-270105-1-refund ch_1", "T-270105-2 T-270105-2"}, asked[:3])
	first := asked
	asked = nil
	require.NoError(t, s.Trade(t.Context(), fifth.Add(time.Hour)))
	require.Equal(t, first, asked, "a second run asks for the same things")

	asked = nil
	require.NoError(t, s.Trade(t.Context(), fifth.AddDate(0, 0, 1)))
	require.Len(t, asked, len(sales(fifth.AddDate(0, 0, 1))), "there is no refund")

	status = "requires_action"
	require.ErrorContains(t, s.Trade(t.Context(), fifth), "requires_action")
}

func TestSales(t *testing.T) {
	for day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC); day.Year() == 2027; day = day.AddDate(0, 0, 1) {
		n := len(sales(day))
		require.True(t, n >= 2 && n <= 4)
		for _, one := range sales(day) {
			require.True(t, one.cents >= 1500 && one.cents < 18000)
		}
	}
}

func TestOnlyTestKeys(t *testing.T) {
	for _, key := range []string{"", "sk_test_1", "rk_live_1"} {
		_, err := Open(key)
		require.Error(t, err)
	}
}
