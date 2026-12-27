package stripe

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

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

func (m movement) id() string { return m.ID }

// UnmarshalJSON accepts a source that Stripe sent as only its ID.
func (s *source) UnmarshalJSON(data []byte) error {
	type plain source
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &s.ID)
	}
	return json.Unmarshal(data, (*plain)(s))
}

// reader turns what Stripe says into records for the books.
type reader struct {
	client   *Client
	currency string            // of the books
	invoices map[string]string // the invoice number of each sale, by its ID
}

// item says what a movement is. It fails on anything it does not know, because
// leaving it out would make the result wrong.
func (r *reader) item(ctx context.Context, m movement) (books.StripeItem, error) {
	item := books.StripeItem{ID: m.Source.ID, Created: time.Unix(m.Created, 0).UTC()}
	switch {
	case m.Type == "charge" || m.Type == "payment":
		item.Kind = books.Sale
	case m.Type == "refund" || m.Type == "payment_refund":
		item.Kind = books.Refund
	case m.Category == "dispute" || m.Category == "dispute_reversal":
		item.Kind, item.ID = books.Dispute, m.ID // losing and winning one are two movements
	case m.Type == "stripe_fee":
		item.Kind, item.ID = books.Fee, m.ID
	default:
		return item, fmt.Errorf("Stripe calls this %q, which cannot be checked yet", m.Type)
	}
	if m.Fee < 0 {
		return item, errors.New("Stripe gave back a fee, which cannot be checked yet")
	}
	var err error
	if item.Gross, err = r.amount(m.Amount, m.Currency); err != nil {
		return item, err
	}
	if item.Fee, err = r.amount(m.Fee, m.Currency); err != nil {
		return item, err
	}
	// Stripe also calls it a refund when one could not be delivered and the money came back.
	if (item.Kind == books.Sale && item.Gross <= 0) || ((item.Kind == books.Refund || item.Kind == books.Fee) && item.Gross >= 0) {
		return item, fmt.Errorf("a %s of %s cannot be checked yet", item.Kind, item.Gross)
	}
	if item.ID == "" {
		return item, fmt.Errorf("Stripe did not say which %s this is", item.Kind)
	}
	item.Reference, err = r.invoice(ctx, m.Source)
	return item, err
}

// invoice returns the invoice number of a sale, or of the sale that a refund or
// dispute is about. That sale may be from an earlier month.
func (r *reader) invoice(ctx context.Context, s source) (string, error) {
	sale := cmp.Or(s.Charge, s.ID)
	number, known := r.invoices[sale]
	if known || s.Charge == "" {
		return number, nil
	}
	var charge source
	if err := r.client.get(ctx, "/v1/charges/"+url.PathEscape(sale), url.Values{}, &charge); err != nil {
		return "", err
	}
	if charge.ID != sale {
		return "", fmt.Errorf("Stripe did not return the sale %s", sale)
	}
	r.invoices[sale] = charge.Metadata["invoice"]
	return r.invoices[sale], nil
}

func (r *reader) amount(minor int64, currency string) (money.Micros, error) {
	if !strings.EqualFold(currency, r.currency) {
		return 0, fmt.Errorf("it is in %s, but the books are in %s", strings.ToUpper(currency), r.currency)
	}
	return money.FromMinor(minor, r.currency)
}
