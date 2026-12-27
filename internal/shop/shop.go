// Package shop pretends to be a small business: every day it makes a few test
// sales in a Stripe sandbox, so that there is a real month to check.
package shop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Shop sells things in one Stripe sandbox.
type Shop struct {
	key  string
	base string // changed only in tests
	http *http.Client
}

// Open takes a restricted key. It must be a test key, because the sales are invented.
func Open(key string) (*Shop, error) {
	if !strings.HasPrefix(key, "rk_test_") {
		return nil, errors.New("STRIPE_SALES_KEY needs to be a restricted test key, which starts with rk_test_")
	}
	stay := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Shop{key, "https://api.stripe.com", &http.Client{Timeout: 15 * time.Second, CheckRedirect: stay}}, nil
}

// String keeps the key out of logs.
func (s *Shop) String() string { return "a test shop" }

type sale struct {
	invoice string
	cents   int64
}

// sales are the ones made on a day. They only depend on the date, so running a
// day again asks for the same ones.
func sales(day time.Time) []sale {
	r := rand.New(rand.NewPCG(uint64(day.Year()), uint64(day.YearDay())))
	out := make([]sale, 2+r.IntN(3))
	for i := range out {
		out[i] = sale{fmt.Sprintf("T-%s-%d", day.Format("060102"), i+1), 1500 + r.Int64N(16500)}
	}
	return out
}

// Trade makes the day's sales. Every fifth day of the month, a customer also gets
// part of the first one back. Stripe makes each of them once, however often this
// runs on the same day. Never pass an earlier day: Stripe forgets after a day or so.
func (s *Shop) Trade(ctx context.Context, day time.Time) error {
	for i, one := range sales(day) {
		var made struct {
			Status string `json:"status"`
			Charge string `json:"latest_charge"`
		}
		err := s.post(ctx, "/v1/payment_intents", one.invoice, url.Values{
			"amount": {strconv.FormatInt(one.cents, 10)}, "currency": {"sgd"}, "confirm": {"true"},
			"payment_method": {"pm_card_visa"}, "payment_method_types[]": {"card"}, "metadata[invoice]": {one.invoice},
		}, &made)
		if err != nil {
			return err
		}
		if made.Status != "succeeded" || made.Charge == "" {
			return fmt.Errorf("shop: sale %s is %q", one.invoice, made.Status)
		}
		if i > 0 || day.Day()%5 != 0 {
			continue
		}
		err = s.post(ctx, "/v1/refunds", one.invoice+"-refund", url.Values{
			"charge": {made.Charge}, "amount": {strconv.FormatInt(one.cents/4, 10)},
		}, &struct{}{})
		if err != nil {
			return err
		}
	}
	return nil
}

// post sends one request. Stripe answers a repeated once with its first answer.
func (s *Shop) post(ctx context.Context, path, once string, form url.Values, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+s.key)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Stripe-Version", "2026-12-16.endive")
	r.Header.Set("Idempotency-Key", once)
	answer, err := s.http.Do(r)
	if err != nil {
		return fmt.Errorf("shop: %w", err)
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("shop: %s for %s: %s", path, once, answer.Status)
	}
	return json.NewDecoder(answer.Body).Decode(out)
}
