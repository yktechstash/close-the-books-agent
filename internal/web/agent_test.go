package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

// A person starts the month end and approves a fix. The agent does the rest.
func TestTheSiteShowsTheAgent(t *testing.T) {
	server, err := testsuite.StartDevServer(t.Context(), testsuite.DevServerOptions{ExistingPath: os.Getenv("TEMPORAL_CLI"), LogLevel: "error"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Stop() })
	month := sample.Firm()[1].Month
	o := &office.Office{Temporal: server.Client(), Ledger: ledger.NewMemory(), Clients: []books.Month{month}}
	w := o.Worker()
	require.NoError(t, w.Start())
	t.Cleanup(w.Stop)
	site := New(func(context.Context) (*office.Office, func(), error) { return o, func() {}, nil }, func(mux *http.ServeMux) http.Handler { return mux })
	call := func(method, path string, body any, out any) {
		t.Helper()
		data, err := json.Marshal(body)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		site.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(string(data))))
		require.Equal(t, 200, w.Code, w.Body)
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), out))
	}

	var all []status
	call("GET", "/api/clients", nil, &all)
	require.Nil(t, all[0].Agent)

	var s status
	call("POST", "/api/start", map[string]any{"client": month.Client, "steps": "default"}, &s)
	require.Len(t, s.Agent.Asked, 2)
	require.Len(t, s.State.Open, 2)

	var after status
	call("POST", "/api/decide", map[string]any{"client": month.Client, "by": "Asha", "move": "approve", "on": []string{s.Agent.Asked[0].Parts[0].ID}}, &after)
	require.False(t, after.Agent.Asked[0].Settled.IsZero(), "it went on by itself after the approval")
	require.Len(t, after.State.Open, 1)
	call("GET", "/api/clients", nil, &all)
	require.Equal(t, after.Agent.Asked, all[0].Agent.Asked)

	call("POST", "/api/start", map[string]any{"client": month.Client, "steps": "default", "over": true}, &s)
	require.Len(t, s.Agent.Asked, 2, "after starting over, its agent starts fresh")
}
