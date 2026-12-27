package mail

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSend(t *testing.T) {
	code := 200
	var got map[string]any
	var id string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer k", r.Header.Get("Authorization"))
		id = r.Header.Get("Idempotency-Key")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"name":"validation_error","message":"only to someone@example.com"}`))
	}))
	defer s.Close()
	r := Resend{Key: "k", To: "someone@example.com", URL: s.URL}
	require.NoError(t, r.Send(t.Context(), "run/1", "Hello", "Text"))
	require.Equal(t, "run/1", id)
	require.Equal(t, []any{"someone@example.com"}, got["to"])
	code = 403
	require.EqualError(t, r.Send(t.Context(), "run/1", "Hello", "Text"), "email: 403 Forbidden validation_error")
}

func TestSettings(t *testing.T) {
	all := map[string]string{}
	get := func(name string) string { return all[name] }
	r, err := Settings(get)
	require.NoError(t, err)
	require.Nil(t, r)
	all["RESEND_API_KEY"] = "k"
	_, err = Settings(get)
	require.Error(t, err)
	all["ALERT_EMAIL"] = "someone@example.com"
	r, err = Settings(get)
	require.NoError(t, err)
	require.Equal(t, "k", r.Key)
}
