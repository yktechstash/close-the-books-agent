package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/quickbooks"
	"github.com/yktechstash/close-the-books-agent/internal/signin"
)

func TestConnectQuickBooks(t *testing.T) {
	intuit := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("code") != "good" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"a1","refresh_token":"r1","expires_in":3600}`))
	}))
	defer intuit.Close()
	saved := ""
	mux := http.NewServeMux()
	QuickBooks{App: quickbooks.App{ID: "app", TokenURL: intuit.URL}, Client: "Shop",
		Save: func(_ context.Context, client, company string, tokens quickbooks.Tokens, by string) error {
			saved = client + " " + company + " " + tokens.Access + " " + by
			return nil
		}}.Add(mux)
	visit := func(role signin.Role, address string, cookies ...*http.Cookie) *http.Response {
		r := httptest.NewRequest("GET", address, nil)
		if role != "" {
			r = r.WithContext(context.WithValue(r.Context(), memberKey{}, signin.Member{Email: "bo@gmail.com", Role: role}))
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Result()
	}

	start := visit(signin.Partner, "/quickbooks")
	require.Equal(t, 303, start.StatusCode)
	cookie := start.Cookies()[0]
	there, err := url.Parse(start.Header.Get("Location"))
	require.NoError(t, err)
	state := there.Query().Get("state")
	require.NotContains(t, there.String(), cookie.Value, "the secret must stay in the browser")

	back := "/quickbooks/callback?realmId=123&state=" + state
	for name, c := range map[string]struct {
		role    signin.Role
		address string
		cookies []*http.Cookie
		want    int
	}{
		"preparer starts":  {signin.Preparer, "/quickbooks", nil, 403},
		"nobody starts":    {"", "/quickbooks", nil, 403},
		"preparer returns": {signin.Preparer, back + "&code=good", []*http.Cookie{cookie}, 403},
		"another browser":  {signin.Partner, back + "&code=good", nil, 400},
		"another state":    {signin.Partner, "/quickbooks/callback?realmId=123&code=good&state=x", []*http.Cookie{cookie}, 400},
		"cancelled":        {signin.Partner, back + "&error=access_denied", []*http.Cookie{cookie}, 403},
		"no company":       {signin.Partner, "/quickbooks/callback?realmId=1/2&code=good&state=" + state, []*http.Cookie{cookie}, 502},
		"Intuit says no":   {signin.Partner, back + "&code=bad", []*http.Cookie{cookie}, 502},
	} {
		require.Equal(t, c.want, visit(c.role, c.address, c.cookies...).StatusCode, name)
		require.Empty(t, saved, name)
	}
	require.Equal(t, 303, visit(signin.Partner, back+"&code=good", cookie).StatusCode)
	require.Equal(t, "Shop 123 a1 bo@gmail.com", saved)
}
