package signin

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSigningIn(t *testing.T) {
	var asked url.Values // what the browser took to Google
	email := "ada@gmail.com"
	broken := false
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if broken {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("<html>"))
			return
		}
		claims := fmt.Sprintf(`{"iss":"accounts.google.com","aud":"client","exp":%d,"nonce":%q,"email":%q,"email_verified":true}`,
			time.Now().Add(time.Hour).Unix(), asked.Get("nonce"), email)
		_, _ = fmt.Fprintf(w, `{"id_token":"x.%s.x"}`, base64.RawURLEncoding.EncodeToString([]byte(claims)))
	}))
	defer google.Close()
	sessions, err := NewSessions(secret)
	require.NoError(t, err)
	d := Doors{Google{ID: "client", TokenURL: google.URL}, sessions, Members{"ada@gmail.com": Partner}}
	mux := http.NewServeMux()
	d.Add(mux)
	visit := func(method, path string, cookies ...*http.Cookie) *http.Response {
		r := httptest.NewRequest(method, path, nil)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Result()
	}
	safe := func(c *http.Cookie) {
		require.True(t, c.Secure && c.HttpOnly && c.SameSite == http.SameSiteLaxMode && c.Path == "/" && c.Domain == "")
	}
	start := func() *http.Cookie {
		out := visit("GET", "/signin")
		to, err := out.Location()
		require.NoError(t, err)
		require.Equal(t, "accounts.google.com", to.Host)
		asked = to.Query()
		c := out.Cookies()[0]
		require.Equal(t, 600, c.MaxAge)
		safe(c)
		require.NotContains(t, to.String(), c.Value, "the secret must stay in the browser")
		return c
	}
	back := func() string { return "/signin/callback?code=1&state=" + asked.Get("state") }

	kept := start()
	out := visit("GET", back(), kept)
	require.Equal(t, http.StatusSeeOther, out.StatusCode)
	require.Negative(t, out.Cookies()[0].MaxAge, "the secret is used up")
	session := out.Cookies()[1]
	require.Equal(t, 7*24*60*60, session.MaxAge)
	safe(session)
	who, ok := sessions.Open(session.Value, time.Now())
	require.True(t, ok)
	require.Equal(t, email, who)

	require.Equal(t, 400, visit("GET", back()).StatusCode, "another browser")
	out = visit("GET", "/signin/callback?code=1&state=x", kept)
	require.Equal(t, 400, out.StatusCode, "another sign-in")
	require.Empty(t, out.Cookies(), "the sign-in under way goes on")
	require.Equal(t, 400, visit("GET", "/signin/callback?code=1&state="+State(""), &http.Cookie{Name: secretCookie}).StatusCode)
	require.Equal(t, 403, visit("GET", back()+"&error=access_denied", kept).StatusCode, "cancelled")
	broken = true
	out = visit("GET", back(), kept)
	require.Equal(t, 502, out.StatusCode)
	require.Len(t, out.Cookies(), 1, "no session")
	broken = false

	email = "eve@gmail.com"
	kept = start()
	out = visit("GET", back(), kept)
	require.Equal(t, 403, out.StatusCode, "not invited")
	require.Len(t, out.Cookies(), 1, "no session")
	require.Negative(t, visit("POST", "/signout", session).Cookies()[0].MaxAge)
}
