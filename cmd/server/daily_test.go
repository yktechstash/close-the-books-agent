package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/office"
)

func TestDaily(t *testing.T) {
	site := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	away := func(context.Context) (*office.Office, func(), error) {
		return nil, nil, errors.New("the database is away")
	}
	all := map[string]string{"CRON_SECRET": "0123456789012345678901234567890123"}
	get := func(name string) string { return all[name] }
	vercel := false
	visit := func(h http.Handler, path string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", path, nil)
		if vercel {
			r.Header.Set("Authorization", "Bearer "+all["CRON_SECRET"])
		}
		h.ServeHTTP(w, r)
		return w.Code
	}
	h, err := daily(site, away, get)
	require.NoError(t, err)
	require.Equal(t, 418, visit(h, "/daily/sales"), "it is off without a key")
	require.Equal(t, 401, visit(h, "/daily/agent"), "a visitor cannot wake the agents")
	vercel = true
	require.Equal(t, 502, visit(h, "/daily/agent"), "Vercel sees that it did not work")
	vercel = false

	all["STRIPE_SALES_KEY"] = "rk_test_1"
	h, err = daily(site, away, get)
	require.NoError(t, err)
	require.Equal(t, 401, visit(h, "/daily/sales"), "a visitor cannot make sales")
	require.Equal(t, 418, visit(h, "/"))

	all["CRON_SECRET"], all["STRIPE_SALES_KEY"] = "", ""
	h, err = daily(site, away, get)
	require.NoError(t, err)
	require.Equal(t, 418, visit(h, "/daily/agent"), "it is off without a secret")
	all["CRON_SECRET"] = "short"
	h, err = daily(site, away, get)
	require.NoError(t, err)
	require.Equal(t, 418, visit(h, "/daily/agent"), "a short secret must not stop the site")
	all["STRIPE_SALES_KEY"] = "rk_test_1"
	_, err = daily(site, away, get)
	require.ErrorContains(t, err, "CRON_SECRET")
	all["CRON_SECRET"], all["STRIPE_SALES_KEY"] = "0123456789012345678901234567890123", "sk_live_1"
	_, err = daily(site, away, get)
	require.ErrorContains(t, err, "STRIPE_SALES_KEY")
	require.NotContains(t, err.Error(), "sk_live_1")
}
