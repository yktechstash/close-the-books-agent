// Command server runs the live site. It is made for Vercel, which pauses a
// program between requests, so the connections and the Temporal worker are only
// open while there is one. Temporal keeps the month ends in between.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"go.temporal.io/sdk/client"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/mail"
	"github.com/yktechstash/close-the-books-agent/internal/model"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
	"github.com/yktechstash/close-the-books-agent/internal/signin"
	"github.com/yktechstash/close-the-books-agent/internal/web"
)

func main() {
	lock, err := lock()
	if err != nil {
		log.Fatal(err)
	}
	one, err := setting(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	alerts, err := mail.Settings(os.Getenv)
	if err != nil {
		log.Printf("%v, so the agent sends none", err)
	}
	shared := office.Share(func(ctx context.Context) (*office.Office, func(), error) { return open(ctx, one, alerts) })
	more := []func(*http.ServeMux){web.Ask(shared, model.Settings(os.Getenv))}
	if one != nil {
		more = append(more, one.pages().Add)
	}
	site, err := daily(web.New(shared, lock, more...), shared, os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	s := &http.Server{Addr: ":" + port, Handler: site, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(s.ListenAndServe())
}

// lock uses Google sign-in once it is set up, and one shared password until then.
func lock() (web.Lock, error) {
	id := os.Getenv("GOOGLE_CLIENT_ID")
	if id == "" {
		return web.Password(os.Getenv("SITE_PASSWORD"))
	}
	members, err := signin.ParseMembers(os.Getenv("MEMBERS"))
	if err != nil {
		return nil, fmt.Errorf("MEMBERS: %w", err)
	}
	sessions, err := signin.NewSessions(os.Getenv("SESSION_SECRET"))
	if err != nil {
		return nil, err
	}
	hidden, site := os.Getenv("GOOGLE_CLIENT_SECRET"), strings.TrimSuffix(os.Getenv("SITE_URL"), "/")
	if hidden == "" || !strings.HasPrefix(site, "https://") {
		return nil, errors.New("sign-in needs GOOGLE_CLIENT_SECRET, and a SITE_URL that starts with https://")
	}
	google := signin.Google{ID: id, Secret: hidden, Callback: site + "/signin/callback"}
	return web.SignIn(signin.Doors{Google: google, Sessions: sessions, Members: members}), nil
}

// bakeries returns the invented client that gets new records every day. Last
// month's stays for ten days, so that people can finish it.
func bakeries(now time.Time) []books.Month {
	all := []books.Month{sample.Bakery(now)}
	if now.Day() <= 10 {
		last := sample.Bakery(now.AddDate(0, 0, -now.Day()))
		all = append([]books.Month{sample.Bake(last, now)}, all...)
	}
	return all
}

func open(ctx context.Context, one *real, alerts *mail.Resend) (*office.Office, func(), error) {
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
	o.Grow = map[string]func(books.Month, time.Time) books.Month{}
	for _, m := range bakeries(time.Now().UTC()) {
		o.Clients, o.Grow[m.Client] = append(o.Clients, m), sample.Bake
	}
	if one != nil {
		if err := one.join(o, saved); err != nil {
			temporal.Close()
			saved.Close()
			return nil, nil, err
		}
	}
	if alerts != nil {
		o.Send, o.Site = alerts.Send, os.Getenv("SITE_URL")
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
