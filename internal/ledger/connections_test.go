package ledger

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/quickbooks"
)

func TestConnections(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to an empty Postgres database to run this")
	}
	l, err := OpenPostgres(t.Context(), url)
	require.NoError(t, err)
	t.Cleanup(l.Close)
	_, err = l.Connections("short")
	require.Error(t, err)
	c, err := l.Connections(strings.Repeat("k", 32))
	require.NoError(t, err)

	var renewed atomic.Int32
	intuit := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := renewed.Add(1)
		if r.FormValue("refresh_token") != fmt.Sprintf("r%d", n) { // each one works once
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		_, _ = fmt.Fprintf(w, `{"access_token":"a%d","refresh_token":"r%d","expires_in":3600}`, n+1, n+1)
	}))
	t.Cleanup(intuit.Close)
	app := quickbooks.App{TokenURL: intuit.URL}

	client := t.Name() + t.TempDir() // new on every run
	_, _, err = c.Open(t.Context(), client, app)
	require.ErrorIs(t, err, ErrNotConnected)

	old := quickbooks.Tokens{Access: "a1", Refresh: "r1", Until: time.Now()}
	require.NoError(t, c.Save(t.Context(), client, "123", old, "ada@example.com"))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			company, access, err := c.Open(t.Context(), client, app)
			if err != nil || company != "123" || access != "a2" {
				t.Errorf("got %q %q %v", company, access, err)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, renewed.Load(), "everyone shares one renewal")

	var hidden []byte
	require.NoError(t, l.pool.QueryRow(t.Context(), `SELECT tokens FROM connections WHERE client = $1`, client).Scan(&hidden))
	require.NotContains(t, string(hidden), "refresh")
	other, err := l.Connections(strings.Repeat("x", 32))
	require.NoError(t, err)
	_, _, err = other.Open(t.Context(), client, app)
	require.ErrorContains(t, err, "CONNECTION_SECRET")
	_, err = l.pool.Exec(t.Context(), `UPDATE connections SET company = '456' WHERE client = $1`, client)
	require.NoError(t, err)
	_, _, err = c.Open(t.Context(), client, app)
	require.Error(t, err, "tokens only open for the company they came with")

	require.NoError(t, c.Save(t.Context(), client, "123", quickbooks.Tokens{Refresh: "gone"}, "ada@example.com"))
	_, _, err = c.Open(t.Context(), client, app)
	require.ErrorIs(t, err, quickbooks.ErrDisconnected)
}
