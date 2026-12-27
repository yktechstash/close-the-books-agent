// Package web is the site where people work through their month ends.
package web

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/office"
)

//go:embed page.html
var page []byte

const (
	limit          = 50 * time.Second // for one request
	patience       = 15 * time.Second // for a month end that is still working
	shortestSecret = 12
)

// status is one client and its month end, which is null until it starts.
type status struct {
	Client  string         `json:"client"`
	State   *closing.State `json:"state"`
	Problem string         `json:"problem,omitempty"` // why there is no state to show
}

// New returns the site. Everything on it needs the password.
func New(open office.Open, password string) (http.Handler, error) {
	if len(password) < shortestSecret {
		return nil, errors.New("SITE_PASSWORD needs at least 12 characters")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/clients", answer(open, clients))
	mux.HandleFunc("POST /api/start", answer(open, start))
	mux.HandleFunc("POST /api/decide", answer(open, decide))
	// A browser sends the password by itself, so other sites must not be able to post here.
	return locked(password, http.NewCrossOriginProtection().Handler(mux)), nil
}

func clients(ctx context.Context, o *office.Office, _ struct{}) (any, error) {
	all := make([]status, len(o.Clients))
	var wg sync.WaitGroup
	for i, m := range o.Clients {
		wg.Go(func() {
			var err error
			if all[i], err = now(ctx, o, m.Client); err != nil { // one broken month end must not hide the others
				log.Printf("%s: %v", m.Client, err)
				all[i].Problem = "This month end could not be loaded."
			}
		})
	}
	wg.Wait()
	return all, nil
}

type startRequest struct {
	Client string `json:"client"`
	Steps  string `json:"steps"` // which flows to use, such as "partner-review"
	Over   bool   `json:"over"`  // throw away a month end that was started before
}

func start(ctx context.Context, o *office.Office, q startRequest) (any, error) {
	set, err := flows.Named(q.Steps)
	if err != nil {
		return nil, office.Refuse(err.Error())
	}
	if err := o.Start(ctx, q.Client, set, q.Over); err != nil {
		return nil, err
	}
	return now(ctx, o, q.Client)
}

type decideRequest struct {
	Client string `json:"client"`
	closing.Decision
}

func decide(ctx context.Context, o *office.Office, q decideRequest) (any, error) {
	if err := o.Decide(ctx, q.Client, q.Decision); err != nil {
		return nil, err
	}
	return now(ctx, o, q.Client)
}

func now(ctx context.Context, o *office.Office, name string) (status, error) {
	state, err := o.State(ctx, name, patience)
	return status{Client: name, State: state}, err
}

// answer turns a function into a handler that reads and writes JSON.
func answer[Q any](open office.Open, do func(context.Context, *office.Office, Q) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q Q
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
				reply(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), limit)
		defer cancel()
		var out any
		o, letGo, err := open(ctx)
		if err == nil {
			defer letGo()
			out, err = do(ctx, o, q)
		}
		switch {
		case errors.Is(err, office.ErrRefused):
			reply(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		case err != nil:
			log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
			reply(w, http.StatusBadGateway, map[string]string{"error": "something went wrong on our side, so load the page again to see where things stand"})
		default:
			reply(w, http.StatusOK, out)
		}
	}
}

func reply(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Print(err)
	}
}

// locked asks for the password. Any user name will do.
func locked(password string, next http.Handler) http.Handler {
	want := sha256.Sum256([]byte(password))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, given, _ := r.BasicAuth()
		got := sha256.Sum256([]byte(given))
		if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="Close the books", charset="UTF-8"`)
			http.Error(w, "This site needs a password.", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
