package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSetting(t *testing.T) {
	all := map[string]string{
		"LIVE_CLIENT": "Shop", "LIVE_MONTH": "2026-12", "GOOGLE_CLIENT_ID": "g", "SITE_URL": "https://books.example/", "STRIPE_KEY": "rk_test_1",
		"QUICKBOOKS_CLIENT_ID": "q", "QUICKBOOKS_CLIENT_SECRET": "s", "CONNECTION_SECRET": "0123456789012345678901234567890123",
		"QUICKBOOKS_ACCOUNTS": `{"stripe":"99","fees":"Stripe fees","bank":"DBS","disputes":"Disputes"}`,
	}
	get := func(name string) string { return all[name] }
	r, err := setting(get)
	require.NoError(t, err)
	require.Equal(t, "https://books.example/quickbooks/callback", r.app.Callback)
	require.Equal(t, "99", r.accounts.Stripe)
	require.Equal(t, "2026-12-01T00:00:00+08:00", r.month.Start.Format(time.RFC3339))

	for name, bad := range map[string]string{
		"GOOGLE_CLIENT_ID": "", "STRIPE_KEY": "rk_live_1", "CONNECTION_SECRET": "short", "LIVE_MONTH": "", "LIVE_CLIENT": "Harbor Coffee",
		"QUICKBOOKS_ACCOUNTS": `{"stripe":"99"}`,
	} {
		good := all[name]
		all[name] = bad
		_, err := setting(get)
		require.ErrorContains(t, err, name)
		require.NotContains(t, err.Error(), "rk_live_1")
		all[name] = good
	}
	all["LIVE_CLIENT"] = ""
	r, err = setting(get)
	require.NoError(t, err)
	require.Nil(t, r)
}
