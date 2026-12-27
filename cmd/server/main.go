// Command server runs the live site. It is made for Vercel, which pauses a
// program between requests, so the connections and the Temporal worker are only
// open while there is one. Temporal keeps the month ends in between.
package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"go.temporal.io/sdk/client"

	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
	"github.com/yktechstash/close-the-books-agent/internal/web"
)

func main() {
	lock, err := web.Password(os.Getenv("SITE_PASSWORD"))
	if err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	s := &http.Server{Addr: ":" + port, Handler: web.New(office.Share(open), lock), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(s.ListenAndServe())
}

func open(ctx context.Context) (*office.Office, func(), error) {
	saved, err := ledger.OpenPostgres(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return nil, nil, fmt.Errorf("database: %w", err)
	}
	options := client.Options{HostPort: os.Getenv("TEMPORAL_ADDRESS"), Namespace: os.Getenv("TEMPORAL_NAMESPACE")}
	if key := os.Getenv("TEMPORAL_API_KEY"); key != "" {
		options.Credentials = client.NewAPIKeyStaticCredentials(key)
		options.ConnectionOptions.TLS = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	temporal, err := client.DialContext(ctx, options)
	if err != nil {
		saved.Close()
		return nil, nil, fmt.Errorf("temporal: %w", err)
	}
	o := &office.Office{Temporal: temporal, Ledger: saved}
	for _, c := range sample.Firm() {
		o.Clients = append(o.Clients, c.Month)
	}
	w := o.Worker()
	letGo := func() {
		w.Stop()
		temporal.Close()
		saved.Close()
	}
	if err := w.Start(); err != nil {
		letGo()
		return nil, nil, fmt.Errorf("worker: %w", err)
	}
	return o, letGo, nil
}
