package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/shop"
)

// daily adds the page that Vercel visits once a day to make test sales. It sits
// outside the lock, because Vercel cannot sign in, and has its own secret instead.
func daily(site http.Handler, get func(string) string) (http.Handler, error) {
	key, secret := get("STRIPE_SALES_KEY"), get("CRON_SECRET")
	if key == "" {
		return site, nil
	}
	if len(secret) < 32 {
		return nil, errors.New("CRON_SECRET needs at least 32 characters")
	}
	s, err := shop.Open(key)
	if err != nil {
		return nil, err
	}
	want := sha256.Sum256([]byte("Bearer " + secret))
	mux := http.NewServeMux()
	mux.Handle("/", site)
	mux.HandleFunc("GET /daily/sales", func(w http.ResponseWriter, r *http.Request) {
		got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			http.Error(w, "This page is only for Vercel.", http.StatusUnauthorized)
			return
		}
		if err := s.Trade(r.Context(), time.Now().In(singapore)); err != nil {
			log.Printf("daily sales: %v", err)
			http.Error(w, "The sales could not be made.", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux, nil
}
