package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/shop"
)

const (
	visitLimit = 50 * time.Second // for one daily visit, a little less than Vercel allows
	letGoTime  = 15 * time.Second // of that, for the worker to stop
)

// daily adds the pages that Vercel visits once a day: one has the agents look at
// the books, and one makes test sales. They sit outside the lock, because Vercel
// cannot sign in, and have their own secret instead. Without it, they are off.
func daily(site http.Handler, open office.Open, get func(string) string) (http.Handler, error) {
	key, secret := get("STRIPE_SALES_KEY"), get("CRON_SECRET")
	if key == "" && secret == "" {
		return site, nil
	}
	if len(secret) < 32 && key == "" {
		log.Print("CRON_SECRET needs at least 32 characters, so the daily visits are off")
		return site, nil
	}
	if len(secret) < 32 {
		return nil, errors.New("CRON_SECRET needs at least 32 characters")
	}
	want := sha256.Sum256([]byte("Bearer " + secret))
	mux := http.NewServeMux()
	mux.Handle("/", site)
	add := func(path string, do func(context.Context) error) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
			if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				http.Error(w, "This page is only for Vercel.", http.StatusUnauthorized)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), visitLimit)
			defer cancel()
			if err := do(ctx); err != nil {
				log.Printf("%s: %v", path, err)
				http.Error(w, "The daily visit did not work.", http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	add("/daily/agent", func(ctx context.Context) error {
		o, letGo, err := open(ctx)
		if err != nil {
			return err
		}
		defer letGo()
		end, _ := ctx.Deadline()
		return o.Round(ctx, time.Until(end)-letGoTime)
	})
	if key != "" {
		s, err := shop.Open(key)
		if err != nil {
			return nil, err
		}
		add("/daily/sales", func(ctx context.Context) error { return s.Trade(ctx, time.Now().In(singapore)) })
	}
	return mux, nil
}
