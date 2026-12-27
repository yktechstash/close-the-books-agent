package stripe

import (
	"fmt"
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
			"":  `{"object":"list","data":[{"id":"a"},{"id":"b"}],"has_more":true}`,
			"b": `{"object":"list","data":[{"id":"c"}],"has_more":false}`,
		}[r.URL.Query().Get("starting_after")]
		_, _ = w.Write([]byte(body))
	})
	query := url.Values{"payout": {"po_1"}}
	all, err := list[thing](t.Context(), c, "/v1/things", query)
	require.NoError(t, err)
	require.Len(t, query, 1, "it belongs to the caller")
	require.Equal(t, []thing{{"a"}, {"b"}, {"c"}}, all)
}

func TestPagesThatGoRoundInCirclesEnd(t *testing.T) {
	pages := 0
	c := fake(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"object":"list","data":[{"id":"%d"}],"has_more":true}`, pages%2)
		pages++
	})
	_, err := list[thing](t.Context(), c, "/v1/things", url.Values{})
	require.ErrorContains(t, err, "where it goes on")
	require.Equal(t, 3, pages)
}

func TestAProblemIsNeverAnEmptyOrShortList(t *testing.T) {
	for name, c := range map[string]struct {
		code int
		body string // of every page
	}{
		"refused":           {403, `{"error":{"message":"no access"}}`},
		"not JSON":          {200, `<html>`},
		"not a list":        {200, `{"id":"ch_1","object":"charge"}`},
		"no data":           {200, `{"object":"list","data":null,"has_more":false}`},
		"an empty page":     {200, `{"object":"list","data":[],"has_more":true}`},
		"no ID to go on":    {200, `{"object":"list","data":[{}],"has_more":true}`},
		"the same page":     {200, `{"object":"list","data":[{"id":"a"}],"has_more":true}`},
		"another place":     {302, `{"object":"list","data":[],"has_more":false}`},
		"fails on page two": {500, `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			pages := 0
			client := fake(t, func(w http.ResponseWriter, _ *http.Request) {
				if pages++; name == "fails on page two" && pages == 1 {
					_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"a"}],"has_more":true}`))
					return
				}
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(c.code)
				_, _ = w.Write([]byte(c.body))
			})
			all, err := list[thing](t.Context(), client, "/v1/things", url.Values{})
			require.Error(t, err)
			require.Empty(t, all)
			require.LessOrEqual(t, pages, 2)
			require.NotContains(t, err.Error()+fmt.Sprint(client), "rk_test_1")
		})
	}
}
