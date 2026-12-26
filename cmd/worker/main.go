// Command worker runs the month-end workflow for the invented sample firm. It
// connects to TEMPORAL_ADDRESS, or to localhost:7233. Give it a file, such as
// flows/partner-review.json, to use a firm's own states.
package main

import (
	"context"
	"log"
	"os"
	"strings"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

func main() {
	set, err := flows.Default()
	if len(os.Args) > 1 {
		set, err = flows.Open(os.Args[1])
	}
	if err != nil {
		log.Fatalf("the file of states cannot be used: %v", err)
	}
	c, err := client.Dial(client.Options{HostPort: os.Getenv("TEMPORAL_ADDRESS")})
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()

	var months []books.Month
	for _, s := range sample.Firm() {
		months = append(months, s.Month)
	}
	w := worker.New(c, closing.TaskQueue, worker.Options{})
	w.RegisterWorkflow(closing.CloseMonth)
	w.RegisterActivity(&closing.Activities{Ledger: ledger.NewMemory(months...)})
	if err := w.Start(); err != nil {
		log.Fatal(err)
	}
	defer w.Stop()

	for _, m := range months {
		id := "close-" + strings.ReplaceAll(strings.ToLower(m.Client), " ", "-") + m.Start.Format("-2006-01")
		run, err := c.ExecuteWorkflow(context.Background(),
			client.StartWorkflowOptions{ID: id, TaskQueue: closing.TaskQueue}, closing.CloseMonth, closing.Request{Client: m.Client, Flows: set})
		if err != nil {
			log.Printf("could not start %s: %v", id, err)
			return
		}
		log.Printf("running %s", run.GetID())
	}
	<-worker.InterruptCh()
}
