package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDaily(t *testing.T) {
	site := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	all := map[string]string{"CRON_SECRET": "0123456789012345678901234567890123"}
	get := func(name string) string { return all[name] }
	visit := func(h http.Handler, path string) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Code
	}
	h, err := daily(site, get)
	require.NoError(t, err)
	require.Equal(t, 418, visit(h, "/daily/sales"), "it is off without a key")

	all["STRIPE_SALES_KEY"] = "rk_test_1"
	h, err = daily(site, get)
	require.NoError(t, err)
	require.Equal(t, 401, visit(h, "/daily/sales"), "a visitor cannot make sales")
	require.Equal(t, 418, visit(h, "/"))

	all["CRON_SECRET"] = ""
	_, err = daily(site, get)
	require.ErrorContains(t, err, "CRON_SECRET")
	all["CRON_SECRET"], all["STRIPE_SALES_KEY"] = "0123456789012345678901234567890123", "sk_live_1"
	_, err = daily(site, get)
	require.ErrorContains(t, err, "STRIPE_SALES_KEY")
	require.NotContains(t, err.Error(), "sk_live_1")
}
