package signin

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGoogleSaysWhoSomeoneIs(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	secret := NewSecret()
	require.NotEqual(t, secret, NewSecret())
	g := Google{ID: "client", Secret: "hidden", Callback: "https://site/signin/callback"}
	address, err := url.Parse(g.Address(secret))
	require.NoError(t, err)
	require.Equal(t, "accounts.google.com", address.Host)
	require.NotContains(t, address.String(), secret)
	require.Equal(t, url.Values{
		"client_id": {"client"}, "redirect_uri": {g.Callback}, "response_type": {"code"}, "scope": {"openid email"},
		"state": {State(secret)}, "nonce": {derive("nonce", secret)}, "prompt": {"select_account"},
	}, address.Query())

	for name, c := range map[string]struct {
		claim string
		value any
		says  string // empty when the sign-in is good
	}{
		"good":            {"", nil, ""},
		"not from Google": {"iss", "https://example.com", "not from Google"},
		"another site":    {"aud", "other", "another site"},
		"too old":         {"exp", now.Unix(), "too old"},
		"another sign-in": {"nonce", derive("nonce", "other"), "another sign-in"},
		"not verified":    {"email_verified", false, "not verified"},
		"old company":     {"hd", "", "managed by a company"},
		"Gmail":           {"email", "ada@gmail.com", ""},
		"no address":      {"email", "", "not verified"},
	} {
		t.Run(name, func(t *testing.T) {
			claims := map[string]any{
				"iss": "https://accounts.google.com", "aud": "client", "exp": now.Add(time.Hour).Unix(),
				"nonce": derive("nonce", secret), "email": "ada@example.com", "email_verified": true, "hd": "example.com",
			}
			if c.claim != "" {
				claims[c.claim] = c.value
			}
			google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				if r.PostForm.Encode() != (url.Values{"code": {"code"}, "client_id": {"client"}, "client_secret": {"hidden"},
					"redirect_uri": {g.Callback}, "grant_type": {"authorization_code"}}).Encode() {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
					return
				}
				data, _ := json.Marshal(claims)
				token := "x." + base64.RawURLEncoding.EncodeToString(data) + ".x"
				_ = json.NewEncoder(w).Encode(map[string]string{"id_token": token})
			}))
			defer google.Close()
			g := g
			g.TokenURL = google.URL
			email, err := g.Email(t.Context(), "code", secret, now)
			if c.says == "" {
				require.NoError(t, err)
				require.Equal(t, claims["email"], email)
				_, err = g.Email(t.Context(), "wrong", secret, now)
				c.says = "invalid_grant"
			}
			require.ErrorContains(t, err, c.says)
		})
	}
}
