package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// payout is one transfer from Stripe to the bank.
type payout struct {
	ID        string `json:"id"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Created   int64  `json:"created"`
	Arrives   int64  `json:"arrival_date"`
	Automatic bool   `json:"automatic"`
	Status    string `json:"status"`
}

// movement is one line of the Stripe balance, which Stripe calls a balance transaction.
type movement struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Category string `json:"reporting_category"`
	Amount   int64  `json:"amount"`
	Fee      int64  `json:"fee"`
	Currency string `json:"currency"`
	Created  int64  `json:"created"`
	Source   source `json:"source"`
}

// source is the sale, refund or dispute behind a movement.
type source struct {
	ID       string            `json:"id"`
	Charge   string            `json:"charge"` // the sale that a refund or dispute is about
	Metadata map[string]string `json:"metadata"`
}

func (p payout) id() string   { return p.ID }
func (m movement) id() string { return m.ID }

// UnmarshalJSON accepts a source that Stripe left empty.
func (s *source) UnmarshalJSON(data []byte) error {
	type plain source
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &s.ID)
	}
	return json.Unmarshal(data, (*plain)(s))
}

// Month fills in the Stripe side of a client's month: everything that moved in
// the month, and everything inside the payouts sent in it. It fails on anything
// it does not know, because leaving it out would make the result wrong.
func (c *Client) Month(ctx context.Context, m *books.Month) error {
	during := func() url.Values {
		return url.Values{
			"created[gte]": {strconv.FormatInt(m.Start.Unix(), 10)},
			"created[lt]":  {strconv.FormatInt(m.End.Unix(), 10)},
		}
	}
	payouts, err := list[payout](ctx, c, "/v1/payouts", during())
	if err != nil {
		return err
	}
	r := reader{client: c, month: m, seen: map[string]bool{}, invoices: map[string]string{}}
	m.Items, m.Payouts = nil, nil
	for _, p := range payouts {
		if err := r.payout(ctx, p); err != nil {
			return fmt.Errorf("payout %s: %w", p.ID, err)
		}
	}
	return r.movements(ctx, during(), "")
}

type reader struct {
	client   *Client
	month    *books.Month
	seen     map[string]bool   // movements that are already in the month
	invoices map[string]string // the invoice number of each sale, by its ID
}

func (r *reader) payout(ctx context.Context, p payout) error {
	if !p.Automatic {
		return errors.New("it was sent by hand, and Stripe does not say which sales are inside")
	}
	if p.Status == "failed" || p.Status == "canceled" {
		return fmt.Errorf("it is %s, which cannot be checked yet", p.Status)
	}
	amount, err := r.amount(p.Amount, p.Currency)
	if err != nil {
		return err
	}
	r.month.Payouts = append(r.month.Payouts, books.StripePayout{
		ID: p.ID, Amount: amount, Created: time.Unix(p.Created, 0).UTC(), Arrives: time.Unix(p.Arrives, 0).UTC(),
	})
	return r.movements(ctx, url.Values{"payout": {p.ID}}, p.ID)
}

func (r *reader) amount(minor int64, currency string) (money.Micros, error) {
	if !strings.EqualFold(currency, r.month.Currency) {
		return 0, fmt.Errorf("it is in %s, but the books are in %s", strings.ToUpper(currency), r.month.Currency)
	}
	return money.FromMinor(minor, r.month.Currency)
}
