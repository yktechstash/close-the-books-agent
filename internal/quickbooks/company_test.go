package quickbooks

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// company starts a stand-in for QuickBooks.
func company(t *testing.T, answer http.HandlerFunc) Company {
	t.Helper()
	s := httptest.NewServer(answer)
	t.Cleanup(s.Close)
	return Company{Base: s.URL, ID: "123", Access: "a1"}
}

func TestGet(t *testing.T) {
	c := company(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer a1", r.Header.Get("Authorization"))
		require.Equal(t, "application/json", r.Header.Get("Accept"))
		require.Equal(t, "/v3/company/123/things?a=b&minorversion=75", r.URL.String())
		_, _ = w.Write([]byte(`{"x":1}`))
	})
	var out map[string]int
	require.NoError(t, c.get(t.Context(), "/things", url.Values{"a": {"b"}}, &out))
	require.Equal(t, map[string]int{"x": 1}, out)
}

func TestGetFails(t *testing.T) {
	code := http.StatusUnauthorized
	c := company(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://elsewhere.example")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"Fault":{"type":"ValidationFault"}}`))
	})
	var out map[string]any
	require.ErrorIs(t, c.get(t.Context(), "/things", url.Values{}, &out), ErrDisconnected)
	for _, code = range []int{302, 400, 429, 500} {
		err := c.get(t.Context(), "/things", url.Values{}, &out)
		require.ErrorContains(t, err, "ValidationFault")
		require.NotErrorIs(t, err, ErrDisconnected)
		require.NotContains(t, err.Error(), "a1")
	}
}
