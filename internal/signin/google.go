package signin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Google asks Google who someone is. See
// https://developers.google.com/identity/openid-connect/openid-connect.
type Google struct {
	ID, Secret string // of the OAuth client
	Callback   string // the full address Google sends people back to
	TokenURL   string // where codes are exchanged, only changed in tests
}

const (
	googleAuth  = "https://accounts.google.com/o/oauth2/v2/auth"
	googleToken = "https://oauth2.googleapis.com/token"
)

// NewState returns a random value that ties an answer from Google to one browser.
func NewState() string { return rand.Text() }

// Address is the page at Google where someone signs in.
func (g Google) Address(state string) string {
	return googleAuth + "?" + url.Values{
		"client_id": {g.ID}, "redirect_uri": {g.Callback}, "response_type": {"code"},
		"scope": {"openid email"}, "state": {state}, "nonce": {nonce(state)}, "prompt": {"select_account"},
	}.Encode()
}

// nonce goes inside the token, so a token made for another sign-in is refused.
func nonce(state string) string {
	sum := sha256.Sum256([]byte("nonce " + state))
	return hex.EncodeToString(sum[:])
}

// Email exchanges the code that Google sent back for the person's email address.
func (g Google) Email(ctx context.Context, code, state string, now time.Time) (string, error) {
	address := g.TokenURL
	if address == "" {
		address = googleToken
	}
	form := url.Values{
		"code": {code}, "client_id": {g.ID}, "client_secret": {g.Secret},
		"redirect_uri": {g.Callback}, "grant_type": {"authorization_code"},
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		return "", err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the code was refused: Google said %s", answer.Status)
	}
	var out struct {
		Token string `json:"id_token"`
	}
	if err := json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	return g.read(out.Token, state, now)
}

// read checks what the token says. Its signature needs no check, because it came
// straight from Google over HTTPS.
func (g Google) read(token, state string, now time.Time) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("the token is not complete")
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	var says struct {
		Issuer   string `json:"iss"`
		For      string `json:"aud"`
		Expires  int64  `json:"exp"`
		Nonce    string `json:"nonce"`
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if err := json.Unmarshal(data, &says); err != nil {
		return "", err
	}
	switch {
	case !slices.Contains([]string{"https://accounts.google.com", "accounts.google.com"}, says.Issuer):
		return "", errors.New("the token is not from Google")
	case says.For != g.ID:
		return "", errors.New("the token is for another site")
	case now.Unix() >= says.Expires:
		return "", errors.New("the token is too old")
	case says.Nonce != nonce(state):
		return "", errors.New("the token is for another sign-in")
	case says.Email == "" || !says.Verified:
		return "", errors.New("the email address is not verified")
	}
	return says.Email, nil
}
