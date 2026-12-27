package quickbooks

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

// intuit starts a stand-in for Intuit's token page.
func intuit(t *testing.T, answer http.HandlerFunc) App {
	t.Helper()
	s := httptest.NewServer(answer)
	t.Cleanup(s.Close)
	return App{ID: "id", Secret: "hidden", Callback: "https://books.example/quickbooks/callback", TokenURL: s.URL}
}

func TestTokens(t *testing.T) {
	var got url.Values
	a := intuit(t, func(w http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth()
		require.Equal(t, "id hidden", id+" "+secret)
		require.NoError(t, r.ParseForm())
		got = r.PostForm
		_, _ = w.Write([]byte(`{"access_token":"a2","refresh_token":"r2","expires_in":3600,"token_type":"bearer"}`))
	})
	want := Tokens{"a2", "r2", now.Add(time.Hour)}

	first, err := a.Exchange(t.Context(), "code-1", now)
	require.NoError(t, err)
	require.Equal(t, want, first)
	require.Equal(t, url.Values{"grant_type": {"authorization_code"}, "code": {"code-1"}, "redirect_uri": {a.Callback}}, got)

	next, err := a.Renew(t.Context(), Tokens{Refresh: "r1"}, now)
	require.NoError(t, err)
	require.Equal(t, want, next, "the refresh token changes too")
	require.Equal(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"r1"}}, got)

	require.True(t, next.Fresh(now))
	require.False(t, next.Fresh(now.Add(56*time.Minute)), "too close to the end to start work")
	require.NotContains(t, fmt.Sprintf("%v %+v %#v %s", next, next, next, next), "r2")
}

func TestNoTokens(t *testing.T) {
	for says, answer := range map[string]struct {
		code int
		body string
	}{
		"connected again":    {400, `{"error":"invalid_grant"}`},
		"401":                {401, `{"error":"invalid_client"}`},
		"503":                {503, `<html>`},
		"302":                {302, `{}`},
		"has no tokens":      {200, `{"access_token":"a","expires_in":3600}`},
		"no tokens: invalid": {200, `<html>`},
	} {
		a := intuit(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "https://elsewhere.example")
			w.WriteHeader(answer.code)
			_, _ = w.Write([]byte(answer.body))
		})
		_, err := a.Renew(t.Context(), Tokens{Refresh: "r1"}, now)
		require.ErrorContains(t, err, says)
		_, err = a.Exchange(t.Context(), "used", now)
		require.Error(t, err)
		require.NotErrorIs(t, err, ErrDisconnected, "a bad code says nothing about an earlier connection")
	}
}

func TestAddress(t *testing.T) {
	u, err := url.Parse(App{ID: "id", Secret: "hidden", Callback: "https://books.example/back"}.Address("s1"))
	require.NoError(t, err)
	require.Equal(t, "appcenter.intuit.com", u.Host)
	require.Equal(t, url.Values{
		"client_id": {"id"}, "redirect_uri": {"https://books.example/back"}, "response_type": {"code"},
		"scope": {"com.intuit.quickbooks.accounting"}, "state": {"s1"},
	}, u.Query())
}
