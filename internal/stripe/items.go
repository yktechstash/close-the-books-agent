package stripe

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// movements adds a list of movements to the month. payoutID is empty for those
// that are not inside one of the month's payouts.
func (r *reader) movements(ctx context.Context, query url.Values, payoutID string) error {
	query.Set("expand[]", "data.source")
	all, err := list[movement](ctx, r.client, "/v1/balance_transactions", query)
	if err != nil {
		return err
	}
	for _, m := range all { // sales first, because refunds need their invoice numbers
		if number := m.Source.Metadata["invoice"]; number != "" {
			r.invoices[m.Source.ID] = number
		}
	}
	for _, m := range all {
		if r.seen[m.ID] || m.Type == "payout" {
			continue
		}
		r.seen[m.ID] = true
		item, err := r.item(ctx, m)
		if err != nil {
			return fmt.Errorf("%s: %w", m.ID, err)
		}
		item.PayoutID = payoutID
		r.month.Items = append(r.month.Items, item)
	}
	return nil
}

func (r *reader) item(ctx context.Context, m movement) (books.StripeItem, error) {
	item := books.StripeItem{ID: m.Source.ID, Created: time.Unix(m.Created, 0).UTC()}
	switch {
	case m.Type == "charge" || m.Type == "payment":
		item.Kind = books.Sale
	case m.Type == "refund" || m.Type == "payment_refund":
		item.Kind = books.Refund
	case m.Category == "dispute" || m.Category == "dispute_reversal":
		item.Kind, item.ID = books.Dispute, m.ID // a dispute that is won has two movements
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
	r.invoices[sale] = charge.Metadata["invoice"]
	return r.invoices[sale], nil
}
