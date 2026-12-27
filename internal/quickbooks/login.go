// Package quickbooks reads a client's books from QuickBooks Online.
package quickbooks

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	loginPage = "https://appcenter.intuit.com/connect/oauth2"
	tokenURL  = "https://oauth.platform.intuit.com/oauth2/v1/tokens/bearer"
	scope     = "com.intuit.quickbooks.accounting" // it can also write, because Intuit has no scope for only reading
)

// ErrDisconnected means QuickBooks no longer accepts the connection, so a
// person has to connect it again.
var ErrDisconnected = errors.New("QuickBooks needs to be connected again")

// App is this site as Intuit knows it. See
// https://developer.intuit.com/app/developer/qbo/docs/develop/authentication-and-authorization/oauth-2.0.
type App struct {
	ID, Secret string
	Callback   string // the full address Intuit sends people back to
	TokenURL   string // changed only in tests
}

// Tokens open one company's books. Each renewal can replace both, and QuickBooks
// may refuse the old ones afterwards, so always keep the newest.
type Tokens struct {
	Access  string    `json:"access"`
	Refresh string    `json:"refresh"`
	Until   time.Time `json:"until"` // when Access stops working
}

// String keeps the tokens out of logs.
func (Tokens) String() string { return "QuickBooks tokens" }

// GoString does the same for %#v.
func (Tokens) GoString() string { return "QuickBooks tokens" }

// Fresh reports whether the access token still works for long enough to use it.
func (t Tokens) Fresh(now time.Time) bool { return now.Add(5 * time.Minute).Before(t.Until) }

// Address is the page at Intuit where someone picks a company and agrees to
// connect it. State comes back with them, to show that they started here.
func (a App) Address(state string) string {
	return loginPage + "?" + url.Values{
		"client_id": {a.ID}, "redirect_uri": {a.Callback}, "response_type": {"code"}, "scope": {scope}, "state": {state},
	}.Encode()
}

// Exchange turns the code that Intuit sent back into the first tokens.
func (a App) Exchange(ctx context.Context, code string, now time.Time) (Tokens, error) {
	return a.ask(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.Callback}}, now)
}

// Renew returns new tokens. Save them before they are used, or the connection can be lost.
func (a App) Renew(ctx context.Context, old Tokens, now time.Time) (Tokens, error) {
	return a.ask(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {old.Refresh}}, now)
}

func (a App) ask(ctx context.Context, form url.Values, now time.Time) (Tokens, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, cmp.Or(a.TokenURL, tokenURL), strings.NewReader(form.Encode()))
	if err != nil {
		return Tokens{}, err
	}
	r.SetBasicAuth(a.ID, a.Secret)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	answer, err := direct.Do(r)
	if err != nil {
		return Tokens{}, fmt.Errorf("quickbooks: %w", err)
	}
	defer answer.Body.Close()
	var out struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Seconds int64  `json:"expires_in"`
		Problem string `json:"error"`
	}
	err = json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(&out)
	switch {
	case out.Problem == "invalid_grant" && form.Has("refresh_token"):
		return Tokens{}, ErrDisconnected
	case answer.StatusCode != http.StatusOK:
		return Tokens{}, fmt.Errorf("quickbooks: no tokens: %s %s", answer.Status, out.Problem)
	case err != nil:
		return Tokens{}, fmt.Errorf("quickbooks: no tokens: %w", err)
	case out.Access == "" || out.Refresh == "" || out.Seconds <= 0:
		return Tokens{}, errors.New("quickbooks: the answer has no tokens")
	}
	return Tokens{out.Access, out.Refresh, now.Add(time.Duration(out.Seconds) * time.Second)}, nil
}

// direct never follows a redirect, which could send a secret somewhere else.
var direct = &http.Client{
	Timeout:       20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}
