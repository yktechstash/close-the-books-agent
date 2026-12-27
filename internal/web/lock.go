package web

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/signin"
)

const shortestPassword = 12

// memberKey finds the signed-in signin.Member in a request's context.
type memberKey struct{}

// Password lets in everyone who knows it. Any user name will do, and people type
// their own name on a decision.
func Password(password string) (Lock, error) {
	if len(password) < shortestPassword {
		return nil, errors.New("SITE_PASSWORD needs at least 12 characters")
	}
	want := sha256.Sum256([]byte(password))
	return func(mux *http.ServeMux) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, given, _ := r.BasicAuth()
			got := sha256.Sum256([]byte(given))
			if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="Multi-way Reconciliation Engine", charset="UTF-8"`)
				http.Error(w, "This site needs a password.", http.StatusUnauthorized)
				return
			}
			mux.ServeHTTP(w, r)
		})
	}, nil
}

// SignIn lets in the firm's members, and puts their name on what they decide.
func SignIn(d signin.Doors) Lock {
	return func(mux *http.ServeMux) http.Handler {
		doors := http.NewServeMux()
		d.Add(doors)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, page := doors.Handler(r); page != "" {
				doors.ServeHTTP(w, r)
				return
			}
			who, ok := d.Who(r)
			switch {
			case ok:
				mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), memberKey{}, who)))
			case strings.HasPrefix(r.URL.Path, "/api/"):
				reply(w, http.StatusUnauthorized, map[string]string{"error": "you are signed out, so load the page again"})
			case r.URL.Path == "/":
				http.Redirect(w, r, "/signin", http.StatusSeeOther)
			default: // sending every request to sign in would restart one that is under way
				http.NotFound(w, r)
			}
		})
	}
}
