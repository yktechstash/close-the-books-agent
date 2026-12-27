package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/office"
)

const password = "a long password"

func TestTheSiteIsLocked(t *testing.T) {
	open := func(context.Context) (*office.Office, func(), error) { return &office.Office{}, func() {}, nil }
	_, err := Password("short")
	require.Error(t, err)
	lock, err := Password(password)
	require.NoError(t, err)
	site := New(open, lock)

	for name, c := range map[string]struct {
		method, path, body, password, from string
		want                               int
		says                               string
	}{
		"no password":     {"GET", "/", "", "", "", 401, "needs a password"},
		"wrong password":  {"POST", "/api/decide", "{}", "a long passwore", "", 401, ""},
		"page":            {"GET", "/", "", password, "", 200, "<h1>Multi-way Reconciliation Engine</h1>"},
		"another website": {"POST", "/api/start", "{}", password, "cross-site", 403, ""},
		"unknown steps":   {"POST", "/api/start", `{"steps":"../secret"}`, password, "same-origin", 422, "no steps called"},
		"unknown client":  {"POST", "/api/start", `{"client":"x","steps":"default"}`, password, "same-origin", 422, "no client"},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
			if c.password != "" {
				r.SetBasicAuth("anyone", c.password)
			}
			if c.from != "" {
				r.Header.Set("Sec-Fetch-Site", c.from)
			}
			w := httptest.NewRecorder()
			site.ServeHTTP(w, r)
			require.Equal(t, c.want, w.Code)
			require.Contains(t, w.Body.String(), c.says)
			require.Equal(t, c.want == http.StatusUnauthorized, w.Header().Get("WWW-Authenticate") != "")
		})
	}
}
