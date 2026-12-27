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
	state := NewState()
	require.NotEqual(t, state, NewState())

	for name, c := range map[string]struct {
		claim string
		value any
		says  string // empty when the sign-in is good
	}{
		"good":            {"", nil, ""},
		"not from Google": {"iss", "https://example.com", "not from Google"},
		"another site":    {"aud", "other", "another site"},
		"too old":         {"exp", now.Unix(), "too old"},
		"another sign-in": {"nonce", nonce("other"), "another sign-in"},
		"not verified":    {"email_verified", false, "not verified"},
		"no address":      {"email", "", "not verified"},
	} {
		t.Run(name, func(t *testing.T) {
			claims := map[string]any{
				"iss": "https://accounts.google.com", "aud": "client", "exp": now.Add(time.Hour).Unix(),
				"nonce": nonce(state), "email": "ada@example.com", "email_verified": true,
			}
			if c.claim != "" {
				claims[c.claim] = c.value
			}
			google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.PostFormValue("code") != "code" || r.PostFormValue("client_secret") != "secret" {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				data, _ := json.Marshal(claims)
				token := "x." + base64.RawURLEncoding.EncodeToString(data) + ".x"
				_ = json.NewEncoder(w).Encode(map[string]string{"id_token": token})
			}))
			defer google.Close()
			g := Google{ID: "client", Secret: "secret", Callback: "https://site/signin/callback", TokenURL: google.URL}

			email, err := g.Email(t.Context(), "code", state, now)
			if c.says == "" {
				require.NoError(t, err)
				require.Equal(t, "ada@example.com", email)
				_, err = g.Email(t.Context(), "wrong", state, now)
				c.says = "refused"
			}
			require.ErrorContains(t, err, c.says)
		})
	}

	address, err := url.Parse(Google{ID: "client", Callback: "https://site/back"}.Address(state))
	require.NoError(t, err)
	require.Equal(t, "accounts.google.com", address.Host)
	require.Equal(t, state, address.Query().Get("state"))
}
