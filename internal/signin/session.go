package signin

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Sessions makes and checks the signed note that a browser keeps after someone
// signs in. It holds no role, so a change to the invitations counts at once.
type Sessions struct{ key []byte }

const (
	sessionLength = 7 * 24 * time.Hour
	shortestKey   = 32
)

type session struct {
	Email string    `json:"email"`
	Until time.Time `json:"until"`
}

// NewSessions needs a secret that nobody else knows.
func NewSessions(secret string) (*Sessions, error) {
	if len(secret) < shortestKey {
		return nil, errors.New("SESSION_SECRET needs at least 32 characters")
	}
	return &Sessions{[]byte(secret)}, nil
}

// Seal returns a note that says who signed in, for a limited time.
func (s *Sessions) Seal(email string, now time.Time) (string, error) {
	data, err := json.Marshal(session{email, now.Add(sessionLength)})
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(data)
	return body + "." + s.sign(body), nil
}

// Open returns the email address in a note, unless the note was changed or is too old.
// The person may no longer be invited, so look them up with Members.Find each time.
func (s *Sessions) Open(note string, now time.Time) (string, bool) {
	body, signature, _ := strings.Cut(note, ".")
	if !hmac.Equal([]byte(signature), []byte(s.sign(body))) {
		return "", false
	}
	data, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return "", false
	}
	var in session
	if err := json.Unmarshal(data, &in); err != nil || !now.Before(in.Until) {
		return "", false
	}
	return in.Email, true
}

func (s *Sessions) sign(body string) string {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
