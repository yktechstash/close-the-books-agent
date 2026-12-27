// Package web is the site where people work through their month ends.
package web

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/agent"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/signin"
)

//go:embed page.html
var page []byte

const (
	limit    = 50 * time.Second // for one request
	patience = 15 * time.Second // for a month end that is still working
	agentLag = 5 * time.Second  // for the agent, which goes on at the next visit if it takes longer
)

// status is one client and its month end, which is null until it starts.
type status struct {
	Client  string         `json:"client"`
	State   *closing.State `json:"state"`
	Agent   *agent.State   `json:"agent"`             // what the agent asked, or null if this client has none
	Problem string         `json:"problem,omitempty"` // why there is no state to show
	// For a real client, the month whose bank statement can be uploaded.
	Month    string `json:"month,omitempty"`
	Currency string `json:"currency,omitempty"`
}

// Lock decides who gets in. It wraps the whole site, and may add pages to it.
type Lock func(mux *http.ServeMux) http.Handler

// New returns the site behind a lock. More adds pages that also need the lock.
func New(open office.Open, lock Lock, more ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/clients", answer(open, clients))
	mux.HandleFunc("POST /api/start", answer(open, start))
	mux.HandleFunc("POST /api/decide", answer(open, decide))
	mux.HandleFunc("POST /api/statement", answer(open, upload))
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		who, _ := r.Context().Value(memberKey{}).(signin.Member)
		reply(w, http.StatusOK, who)
	})
	for _, add := range more {
		add(mux)
	}
	// A browser sends the password or cookie by itself, so other sites must not be able to post here.
	return http.NewCrossOriginProtection().Handler(lock(mux))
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
	who, ok := ctx.Value(memberKey{}).(signin.Member)
	if ok && q.Over && who.Role != signin.Partner {
		return nil, office.Refuse("starting over throws away every fix, so it needs a partner")
	}
	if err := o.Start(ctx, q.Client, set, q.Over, cmp.Or(who.Email, "someone")); err != nil {
		return nil, err
	}
	began := time.Now()
	if err := o.Wake(ctx, q.Client); err != nil { // the month end works without its agent
		log.Printf("%s: the agent did not wake: %v", q.Client, err)
	}
	return since(ctx, o, q.Client, began, agentLag)
}

type decideRequest struct {
	Client string `json:"client"`
	closing.Decision
}

func decide(ctx context.Context, o *office.Office, q decideRequest) (any, error) {
	began := time.Now()
	if err := o.Decide(ctx, q.Client, signed(ctx, q.Decision)); err != nil {
		return nil, err
	}
	return since(ctx, o, q.Client, began, agentLag) // the month end has woken the agent
}

// signed puts the member's own name and role on a decision. A browser cannot
// choose its role, and with sign-in it cannot choose the name either.
func signed(ctx context.Context, d closing.Decision) closing.Decision {
	d.Role = ""
	if who, ok := ctx.Value(memberKey{}).(signin.Member); ok {
		d.By, d.Role = who.Email, who.Role
	}
	return d
}

func now(ctx context.Context, o *office.Office, name string) (status, error) {
	return since(ctx, o, name, time.Time{}, 0)
}

// since waits a little until the agent has looked after a moment, so that the
// page shows what it makes of the news.
func since(ctx context.Context, o *office.Office, name string, began time.Time, lag time.Duration) (status, error) {
	helper, err := o.Agent(ctx, name, began, lag)
	if err != nil { // the page works without it
		log.Printf("%s: the agent did not answer: %v", name, err)
	}
	state, err := o.State(ctx, name, patience)
	out := status{Client: name, State: state, Agent: helper}
	i := slices.IndexFunc(o.Clients, func(m books.Month) bool { return m.Client == name })
	if i >= 0 {
		out.Currency = o.Clients[i].Currency
		if o.Live[name] != nil {
			out.Month = o.Clients[i].Start.Format("January 2006")
		}
	}
	return out, err
}

type uploadRequest struct {
	Client string `json:"client"`
	File   string `json:"file"` // the text of a CSV file
}

func upload(ctx context.Context, o *office.Office, q uploadRequest) (any, error) {
	who, _ := ctx.Value(memberKey{}).(signin.Member)
	m, err := o.Upload(ctx, q.Client, q.File, who.Email)
	return map[string]any{"lines": len(m.Bank), "month": m.Start.Format("January 2006")}, err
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
