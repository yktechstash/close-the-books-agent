package office

import (
	"context"
	"math/rand/v2"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

// The worker only runs while there are requests. When it stops, it must not drop
// work that belongs to a request that just came in.
func TestManyRequestsAtOnce(t *testing.T) {
	ctx := t.Context()
	server, err := testsuite.StartDevServer(ctx, testsuite.DevServerOptions{ExistingPath: os.Getenv("TEMPORAL_CLI"), LogLevel: "error"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Stop() })
	month := sample.Firm()[1].Month
	o := &Office{Temporal: server.Client(), Ledger: ledger.NewMemory(), Clients: []books.Month{month}}
	open := Share(func(context.Context) (*Office, func(), error) {
		w := o.Worker()
		return o, w.Stop, w.Start()
	})
	request := func(do func()) {
		_, letGo, err := open(ctx)
		if assert.NoError(t, err) {
			defer letGo()
			do()
		}
	}
	state := func() (s *closing.State) {
		var err error
		request(func() { s, err = o.State(ctx, month.Client, time.Minute) })
		require.NoError(t, err)
		return s
	}

	done := make(chan struct{})
	var others sync.WaitGroup
	for range 2 { // people who keep loading the page
		others.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
					request(func() { _, _ = o.State(ctx, month.Client, time.Second) })
					time.Sleep(time.Duration(rand.IntN(200)) * time.Millisecond)
				}
			}
		})
	}
	defer others.Wait()
	defer close(done)

	set, _ := flows.Default()
	for range 8 {
		require.NoError(t, o.Start(ctx, month.Client, set, true, "Asha"))
		found := state().Open
		began := time.Now()
		request(func() {
			err = o.Decide(ctx, month.Client, closing.Decision{By: "Asha", Move: "approve", On: []string{found[0].ID, found[1].ID}})
		})
		require.NoError(t, err)
		require.Less(t, time.Since(began), 5*time.Second, "work was dropped and had to be tried again")
		require.Equal(t, "Closed", state().Month)
	}
}
