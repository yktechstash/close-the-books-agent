package stripe

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

type thing struct {
	ID string `json:"id"`
}

func (t thing) id() string { return t.ID }

// fake starts a stand-in for Stripe, and a client that reads from it.
func fake(t *testing.T, answer http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(answer)
	t.Cleanup(s.Close)
	c, err := New("rk_test_1")
	require.NoError(t, err)
	c.base = s.URL
	return c
}

func TestOnlyRestrictedKeysAreAccepted(t *testing.T) {
	for _, key := range []string{"", "sk_test_1", "sk_live_1", "pk_test_1"} {
		_, err := New(key)
		require.Error(t, err, key)
	}
}

func TestEveryPageIsRead(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "Bearer rk_test_1", r.Header.Get("Authorization"))
		require.Equal(t, version, r.Header.Get("Stripe-Version"))
		require.Equal(t, "po_1", r.URL.Query().Get("payout"))
		body := map[string]string{
			"":  `{"data":[{"id":"a"},{"id":"b"}],"has_more":true}`,
			"b": `{"data":[{"id":"c"}],"has_more":false}`,
		}[r.URL.Query().Get("starting_after")]
		_, _ = w.Write([]byte(body))
	})
	all, err := list[thing](t.Context(), c, "/v1/things", url.Values{"payout": {"po_1"}})
	require.NoError(t, err)
	require.Equal(t, []thing{{"a"}, {"b"}, {"c"}}, all)
}

func TestAProblemIsNeverAnEmptyList(t *testing.T) {
	for body, code := range map[string]int{
		`{"error":{"message":"no access"}}`: http.StatusForbidden,
		`{"data":[],"has_more":true}`:       http.StatusOK,
		`<html>`:                            http.StatusOK,
	} {
		c := fake(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
		})
		_, err := list[thing](t.Context(), c, "/v1/things", url.Values{})
		require.Error(t, err)
		require.NotContains(t, err.Error(), "rk_test_1")
	}
}
