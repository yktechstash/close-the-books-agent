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
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/office"
)

//go:embed page.html
var page []byte

const (
	patience       = 30 * time.Second // for one request
	shortestSecret = 12
)

type site struct{ office *office.Office }

// status is one client and its month end, which is null until it starts.
type status struct {
	Client string         `json:"client"`
	State  *closing.State `json:"state"`
}

// New returns the site. Everything on it needs the password.
func New(o *office.Office, password string) (http.Handler, error) {
	if len(password) < shortestSecret {
		return nil, errors.New("SITE_PASSWORD needs at least 12 characters")
	}
	s := &site{o}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/clients", answer(s.clients))
	mux.HandleFunc("POST /api/start", answer(s.start))
	mux.HandleFunc("POST /api/decide", answer(s.decide))
	// A browser sends the password by itself, so other sites must not be able to post here.
	return locked(password, http.NewCrossOriginProtection().Handler(mux)), nil
}

func (s *site) clients(ctx context.Context, _ struct{}) (any, error) {
	all := make([]status, len(s.office.Clients))
	g, ctx := errgroup.WithContext(ctx)
	for i, m := range s.office.Clients {
		g.Go(func() (err error) {
			all[i], err = s.now(ctx, m.Client)
			return err
		})
	}
	return all, g.Wait()
}

type startRequest struct {
	Client string `json:"client"`
	Steps  string `json:"steps"` // which flows to use, such as "partner-review"
}

func (s *site) start(ctx context.Context, q startRequest) (any, error) {
	set, err := flows.Named(q.Steps)
	if err != nil {
		return nil, office.Refuse(err.Error())
	}
	if err := s.office.Start(ctx, q.Client, set); err != nil {
		return nil, err
	}
	return s.now(ctx, q.Client)
}

type decideRequest struct {
	Client string `json:"client"`
	closing.Decision
}

func (s *site) decide(ctx context.Context, q decideRequest) (any, error) {
	if err := s.office.Decide(ctx, q.Client, q.Decision); err != nil {
		return nil, err
	}
	return s.now(ctx, q.Client)
}

func (s *site) now(ctx context.Context, name string) (status, error) {
	state, err := s.office.State(ctx, name)
	return status{name, state}, err
}

// answer turns a function into a handler that reads and writes JSON.
func answer[Q any](do func(context.Context, Q) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q Q
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
				reply(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), patience)
		defer cancel()
		out, err := do(ctx, q)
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
