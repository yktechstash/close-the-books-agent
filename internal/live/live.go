// Package live reads a real client's month from Stripe, the bank and QuickBooks.
package live

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/quickbooks"
)

// Sources are the three places a month comes from.
type Sources struct {
	Stripe     func(ctx context.Context, m books.Month) (books.Month, error) // fills in the Stripe side
	Statement  func(ctx context.Context, m books.Month) (ledger.Statement, error)
	QuickBooks func(ctx context.Context, m books.Month) ([]books.Entry, error)
}

// Read returns the month with all three sides filled in. A side that is missing
// is refused, because the check would report everything on it as a mistake.
func (s Sources) Read(ctx context.Context, m books.Month) (books.Month, error) {
	statement, err := s.Statement(ctx, m)
	if err != nil {
		return books.Month{}, fmt.Errorf("bank statement: %w", err)
	}
	if len(statement.Lines) == 0 {
		return books.Month{}, office.Refuse("upload the bank statement for " + m.Start.Format("January 2006") + " first")
	}
	entries, err := s.QuickBooks(ctx, m)
	switch {
	case errors.Is(err, ledger.ErrNotConnected), errors.Is(err, quickbooks.ErrDisconnected):
		return books.Month{}, office.Refuse("a partner needs to connect QuickBooks first")
	case err != nil:
		return books.Month{}, unread("QuickBooks", err)
	}
	if m, err = s.Stripe(ctx, m); err != nil {
		return books.Month{}, unread("Stripe", err)
	}
	m.Bank, m.Entries = statement.Lines, entries
	return m, nil
}

// unread tells people which side failed, and keeps the details in the log.
func unread(side string, err error) error {
	log.Printf("%s: %v", side, err)
	return office.Refuse(side + " could not be read, so nothing was started")
}

// Month returns the month that holds t where the client is, with no records yet.
// It suits places at or ahead of UTC: the dates in records are midnight UTC, which
// is still the day before in the Americas.
func Month(client, currency string, t time.Time, where *time.Location) books.Month {
	t = t.In(where)
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, where)
	return books.Month{Client: client, Currency: currency, Start: start, End: start.AddDate(0, 1, 0)}
}
