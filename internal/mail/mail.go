// Package mail sends plain emails to one address through Resend.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Resend sends every email to the same address. Without a domain of its own, a
// Resend account can only write to the address it was opened with.
type Resend struct {
	Key, To string
	URL     string // for tests
}

// Settings reads the settings. It returns nil if emails are not set up.
func Settings(get func(string) string) (*Resend, error) {
	r := &Resend{Key: get("RESEND_API_KEY"), To: get("ALERT_EMAIL"), URL: "https://api.resend.com/emails"}
	if r.Key == "" && r.To == "" {
		return nil, nil
	}
	if r.Key == "" || !strings.Contains(r.To, "@") {
		return nil, errors.New("emails need both RESEND_API_KEY and ALERT_EMAIL")
	}
	return r, nil
}

// Send sends an email. Resend sends the same id only once a day, so a retry is safe.
func (r *Resend) Send(ctx context.Context, id, subject, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	body, err := json.Marshal(map[string]any{
		"from": "Reconciliation agent <onboarding@resend.dev>", "to": []string{r.To}, "subject": subject, "text": text,
	})
	if err != nil {
		return err
	}
	q, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	q.Header.Set("Authorization", "Bearer "+r.Key)
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Idempotency-Key", id)
	a, err := http.DefaultClient.Do(q)
	if err != nil {
		return fmt.Errorf("email: %w", err)
	}
	defer a.Body.Close()
	if a.StatusCode/100 != 2 {
		var why struct{ Name string } // the message can hold an address, which does not belong in a log
		_ = json.NewDecoder(io.LimitReader(a.Body, 10_000)).Decode(&why)
		return fmt.Errorf("email: %s %s", a.Status, why.Name)
	}
	return nil
}
