package web

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
)

const shortestPassword = 12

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
				w.Header().Set("WWW-Authenticate", `Basic realm="Close the books", charset="UTF-8"`)
				http.Error(w, "This site needs a password.", http.StatusUnauthorized)
				return
			}
			mux.ServeHTTP(w, r)
		})
	}, nil
}
