package stripe

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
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

func (p payout) id() string { return p.ID }

// Month returns the month with its Stripe side filled in: everything that moved
// in the month, and everything inside the payouts that were sent in it or could reach the bank in it.
func (c *Client) Month(ctx context.Context, m books.Month) (books.Month, error) {
	start, end := strconv.FormatInt(m.Start.Unix(), 10), strconv.FormatInt(m.End.Unix(), 10)
	during := url.Values{"created[gte]": {start}, "created[lt]": {end}}
	payouts, err := list[payout](ctx, c, "/v1/payouts", during)
	if err != nil {
		return books.Month{}, err
	}
	// Those sent just before the month can be on its bank statement, even a few days late.
	due := strconv.FormatInt(m.Start.AddDate(0, 0, -check.Window).Unix(), 10)
	earlier, err := list[payout](ctx, c, "/v1/payouts", url.Values{"created[lt]": {start}, "arrival_date[gte]": {due}})
	if err != nil {
		return books.Month{}, err
	}
	r := reader{client: c, currency: m.Currency, invoices: map[string]string{}}
	m.Items, m.Payouts = nil, nil
	seen := map[string]bool{} // movements that are already in the month
	for _, p := range append(earlier, payouts...) {
		sent, err := r.payout(p)
		if err != nil {
			return books.Month{}, fmt.Errorf("payout %s: %w", p.ID, err)
		}
		m.Payouts = append(m.Payouts, sent)
		items, err := r.items(ctx, url.Values{"payout": {p.ID}}, p.ID, seen)
		if err != nil {
			return books.Month{}, fmt.Errorf("payout %s: %w", p.ID, err)
		}
		m.Items = append(m.Items, items...)
	}
	rest, err := r.items(ctx, during, "", seen)
	if err != nil {
		return books.Month{}, err
	}
	m.Items = append(m.Items, rest...)
	return m, nil
}

func (r *reader) payout(p payout) (books.StripePayout, error) {
	if !p.Automatic {
		return books.StripePayout{}, errors.New("it was sent by hand, and Stripe does not say which sales are inside")
	}
	if p.Status == "failed" || p.Status == "canceled" {
		return books.StripePayout{}, fmt.Errorf("it is %s, which cannot be checked yet", p.Status)
	}
	amount, err := r.amount(p.Amount, p.Currency)
	return books.StripePayout{
		ID: p.ID, Amount: amount, Created: time.Unix(p.Created, 0).UTC(), Arrives: time.Unix(p.Arrives, 0).UTC(),
	}, err
}

// items reads a list of movements and leaves out those already seen. payoutID is
// empty for movements that are not inside one of the month's payouts.
func (r *reader) items(ctx context.Context, query url.Values, payoutID string, seen map[string]bool) ([]books.StripeItem, error) {
	query.Set("expand[]", "data.source")
	all, err := list[movement](ctx, r.client, "/v1/balance_transactions", query)
	if err != nil {
		return nil, err
	}
	for _, m := range all { // sales first, because refunds need their invoice numbers
		if number := m.Source.Metadata["invoice"]; number != "" {
			r.invoices[m.Source.ID] = number
		}
	}
	var out []books.StripeItem
	for _, m := range all {
		if seen[m.ID] || m.Type == "payout" {
			continue
		}
		seen[m.ID] = true
		item, err := r.item(ctx, m)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.ID, err)
		}
		item.PayoutID = payoutID
		out = append(out, item)
	}
	return out, nil
}
