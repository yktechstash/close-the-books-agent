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
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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
	start := func() *http.Cookie {
		out := visit("GET", "/signin")
		to, err := out.Location()
		require.NoError(t, err)
		require.Equal(t, "accounts.google.com", to.Host)
		asked = to.Query()
		c := out.Cookies()[0]
		require.True(t, c.Secure && c.HttpOnly && c.SameSite == http.SameSiteLaxMode)
		require.NotContains(t, to.String(), c.Value, "the secret must stay in the browser")
		return c
	}
	back := func() string { return "/signin/callback?code=1&state=" + asked.Get("state") }

	kept := start()
	out := visit("GET", back(), kept)
	require.Equal(t, http.StatusSeeOther, out.StatusCode)
	session := out.Cookies()[1]
	r := httptest.NewRequest("GET", "/", nil)
	_, ok := d.Who(r)
	require.False(t, ok, "not signed in")
	r.AddCookie(session)
	who, ok := d.Who(r)
	require.True(t, ok)
	require.Equal(t, Member{"ada@gmail.com", Partner}, who)
	d.Members = Members{"bo@gmail.com": Partner}
	_, ok = d.Who(r)
	require.False(t, ok, "no longer invited")

	require.Equal(t, 400, visit("GET", back()).StatusCode, "another browser")
	require.Equal(t, 400, visit("GET", "/signin/callback?code=1&state=x", kept).StatusCode, "another sign-in")
	require.Equal(t, 400, visit("GET", "/signin/callback?code=1&state="+State(""), &http.Cookie{Name: secretCookie}).StatusCode)

	email = "eve@gmail.com"
	kept = start()
	out = visit("GET", back(), kept)
	require.Equal(t, 403, out.StatusCode, "not invited")
	require.Len(t, out.Cookies(), 1, "no session")
	require.Negative(t, visit("POST", "/signout", session).Cookies()[0].MaxAge)
}
