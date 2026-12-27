// Command server runs the site and the Temporal worker behind it. It stops when
// something it needs is missing, and expects to be started again.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.temporal.io/sdk/client"

	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
	"github.com/yktechstash/close-the-books-agent/internal/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	start, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	saved, err := ledger.OpenPostgres(start, os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer saved.Close()
	temporal, err := client.DialContext(start, client.Options{
		HostPort: os.Getenv("TEMPORAL_ADDRESS"), Namespace: os.Getenv("TEMPORAL_NAMESPACE"),
	})
	if err != nil {
		return fmt.Errorf("temporal: %w", err)
	}
	defer temporal.Close()

	o := &office.Office{Temporal: temporal, Ledger: saved}
	for _, c := range sample.Firm() {
		o.Clients = append(o.Clients, c.Month)
	}
	site, err := web.New(o, os.Getenv("SITE_PASSWORD"))
	if err != nil {
		return err
	}
	w := o.Worker()
	if err := w.Start(); err != nil {
		return fmt.Errorf("worker: %w", err)
	}
	defer w.Stop()

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	s := &http.Server{Addr: ":" + port, Handler: site, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		finish, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.Shutdown(finish)
	}()
	log.Printf("listening on port %s", port)
	if err := s.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
