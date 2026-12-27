package web

import (
	"context"
	"crypto/subtle"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/quickbooks"
	"github.com/yktechstash/close-the-books-agent/internal/signin"
)

const (
	connectCookie = "__Host-quickbooks"
	timeToConnect = 10 * time.Minute
)

var companyID = regexp.MustCompile(`^[0-9]{1,20}$`)

// QuickBooks has the pages where a partner connects a client's books.
type QuickBooks struct {
	App    quickbooks.App
	Client string
	Save   func(ctx context.Context, client, company string, t quickbooks.Tokens, by string) error
}

// Add puts the pages on a site. They must be behind a lock that knows who is there.
func (q QuickBooks) Add(mux *http.ServeMux) {
	mux.HandleFunc("GET /quickbooks", partner(func(w http.ResponseWriter, r *http.Request, _ signin.Member) {
		secret := signin.NewSecret()
		remember(w, secret, timeToConnect)
		http.Redirect(w, r, q.App.Address(signin.State(secret)), http.StatusSeeOther)
	}))
	mux.HandleFunc("GET /quickbooks/callback", partner(q.back))
}

// partner only lets partners through, because a connection opens a client's
// books to everyone at the firm.
func partner(do func(http.ResponseWriter, *http.Request, signin.Member)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who, _ := r.Context().Value(memberKey{}).(signin.Member)
		if who.Role != signin.Partner {
			http.Error(w, "Only a partner who is signed in can connect QuickBooks.", http.StatusForbidden)
			return
		}
		do(w, r, who)
	}
}

// back handles a partner who returns from Intuit.
func (q QuickBooks) back(w http.ResponseWriter, r *http.Request, who signin.Member) {
	secret := ""
	if c, err := r.Cookie(connectCookie); err == nil {
		secret = c.Value
	}
	// Without this check, a link from someone else could connect their company to our client.
	if secret == "" || subtle.ConstantTimeCompare([]byte(r.FormValue("state")), []byte(signin.State(secret))) != 1 {
		http.Error(w, "That took too long or was started somewhere else. Open /quickbooks to try again.", http.StatusBadRequest)
		return
	}
	remember(w, "", -time.Second)
	if r.FormValue("error") != "" { // such as someone who pressed cancel
		http.Error(w, "QuickBooks was not connected. Open /quickbooks to try again.", http.StatusForbidden)
		return
	}
	company := r.FormValue("realmId")
	if !companyID.MatchString(company) {
		http.Error(w, "QuickBooks did not say which company to connect.", http.StatusBadGateway)
		return
	}
	// The code works once, so leaving the page must not lose what it is swapped for.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), limit)
	defer cancel()
	t, err := q.App.Exchange(ctx, r.FormValue("code"), time.Now())
	if err == nil {
		err = q.Save(ctx, q.Client, company, t, who.Email)
	}
	if err != nil {
		log.Printf("connect QuickBooks: %v", err)
		http.Error(w, "QuickBooks could not be connected. Open /quickbooks to try again.", http.StatusBadGateway)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func remember(w http.ResponseWriter, secret string, lifetime time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: connectCookie, Value: secret, Path: "/", MaxAge: int(lifetime / time.Second),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}
