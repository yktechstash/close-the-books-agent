package signin

import (
	"crypto/rand"
	"crypto/subtle"
	"log"
	"net/http"
	"net/url"
	"time"
)

const googleAuth = "https://accounts.google.com/o/oauth2/v2/auth"

// Doors are the pages where members sign in and out.
type Doors struct {
	Google   Google
	Sessions *Sessions
	Members  Members
}

// The __Host- names make browsers refuse these cookies from any other site.
const (
	sessionCookie = "__Host-session"
	secretCookie  = "__Host-signin"
	timeToSignIn  = 10 * time.Minute
)

// Add puts the pages on a site.
func (d Doors) Add(mux *http.ServeMux) {
	mux.HandleFunc("GET /signin", func(w http.ResponseWriter, r *http.Request) {
		secret := NewSecret()
		keep(w, secretCookie, secret, timeToSignIn)
		http.Redirect(w, r, d.Google.Address(secret), http.StatusSeeOther)
	})
	mux.HandleFunc("GET /signin/callback", d.back)
	mux.HandleFunc("POST /signout", func(w http.ResponseWriter, _ *http.Request) {
		keep(w, sessionCookie, "", -1)
		w.WriteHeader(http.StatusNoContent)
	})
}

// back handles someone who returns from Google.
func (d Doors) back(w http.ResponseWriter, r *http.Request) {
	secret := ""
	if c, err := r.Cookie(secretCookie); err == nil {
		secret = c.Value
	}
	keep(w, secretCookie, "", -1)
	if secret == "" || subtle.ConstantTimeCompare([]byte(r.FormValue("state")), []byte(State(secret))) != 1 {
		refuse(w, http.StatusBadRequest, "That sign-in took too long or was started somewhere else.")
		return
	}
	email, err := d.Google.Email(r.Context(), r.FormValue("code"), secret, time.Now())
	if err != nil {
		log.Printf("sign-in: %v", err)
		refuse(w, http.StatusBadGateway, "Google could not confirm who you are.")
		return
	}
	member, ok := d.Members.Find(email)
	if !ok {
		refuse(w, http.StatusForbidden, "That Google account has not been invited.")
		return
	}
	note, err := d.Sessions.Seal(member.Email, time.Now())
	if err != nil {
		log.Printf("sign-in: %v", err)
		refuse(w, http.StatusInternalServerError, "Something went wrong on our side.")
		return
	}
	keep(w, sessionCookie, note, sessionLength)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// Who returns the member making a request, if they are signed in and still invited.
func (d Doors) Who(r *http.Request) (Member, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return Member{}, false
	}
	email, ok := d.Sessions.Open(c.Value, time.Now())
	if !ok {
		return Member{}, false
	}
	return d.Members.Find(email)
}

// keep stores a cookie that scripts cannot read. A negative time removes it.
func keep(w http.ResponseWriter, name, value string, how time.Duration) {
	seconds := int(how / time.Second)
	if how < 0 {
		seconds = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: seconds,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

func refuse(w http.ResponseWriter, code int, why string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(`<!DOCTYPE html><title>Sign in</title><p>` + why + ` <a href="/signin">Sign in with another account or try again</a>`))
}

// NewSecret returns a random value to keep in one browser while it signs in. It
// must never be in an address, because whoever knows it can finish the sign-in.
func NewSecret() string { return rand.Text() }

// State is what Google sends back in the address, to compare with the browser's secret.
func State(secret string) string { return derive("state", secret) }

// Address is the page at Google where someone signs in.
func (g Google) Address(secret string) string {
	return googleAuth + "?" + url.Values{
		"client_id": {g.ID}, "redirect_uri": {g.Callback}, "response_type": {"code"}, "scope": {"openid email"},
		"state": {State(secret)}, "nonce": {derive("nonce", secret)}, "prompt": {"select_account"},
	}.Encode()
}
