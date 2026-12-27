package signin

import (
	"cmp"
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

// NewSecret returns a random value to keep in one browser while it signs in. It
// must never be in an address, because whoever knows it can finish the sign-in.
func NewSecret() string { return rand.Text() }

// State is what Google sends back in the address, to compare with the browser's secret.
func State(secret string) string { return derive("state", secret) }

func derive(use, secret string) string {
	sum := sha256.Sum256([]byte(use + " " + secret))
	return hex.EncodeToString(sum[:])
}

// Address is the page at Google where someone signs in.
func (g Google) Address(secret string) string {
	return googleAuth + "?" + url.Values{
		"client_id": {g.ID}, "redirect_uri": {g.Callback}, "response_type": {"code"}, "scope": {"openid email"},
		"state": {State(secret)}, "nonce": {derive("nonce", secret)}, "prompt": {"select_account"},
	}.Encode()
}

// Email exchanges the code that Google sent back for the person's email address.
func (g Google) Email(ctx context.Context, code, secret string, now time.Time) (string, error) {
	form := url.Values{
		"code": {code}, "client_id": {g.ID}, "client_secret": {g.Secret},
		"redirect_uri": {g.Callback}, "grant_type": {"authorization_code"},
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, cmp.Or(g.TokenURL, googleToken), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		return "", err
	}
	defer answer.Body.Close()
	var out struct {
		Token   string `json:"id_token"`
		Problem string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	if answer.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the code was refused: %s %s", answer.Status, out.Problem)
	}
	return g.read(out.Token, secret, now)
}

// read checks what the token says. Its signature needs no check, because it came
// straight from Google over HTTPS.
func (g Google) read(token, secret string, now time.Time) (string, error) {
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
		Company  string `json:"hd"` // set when a company manages the account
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
	case says.Nonce != derive("nonce", secret):
		return "", errors.New("the token is for another sign-in")
	case says.Email == "" || !says.Verified:
		return "", errors.New("the email address is not verified")
	case says.Company == "" && !strings.HasSuffix(strings.ToLower(says.Email), "@gmail.com"):
		// Google checked it once, but someone else may own the address by now.
		return "", errors.New("the email address needs to be Gmail or managed by a company on Google")
	}
	return says.Email, nil
}
