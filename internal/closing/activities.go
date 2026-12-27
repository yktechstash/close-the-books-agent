// Package closing runs one client's month end as a Temporal workflow. It can
// wait days for a person, and nothing changes in the books until they approve.
package closing

import (
	"context"
	"errors"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
)

// Ledger is where a client's books live.
type Ledger interface {
	Load(ctx context.Context, client string) (books.Month, error)
	Apply(ctx context.Context, client, key, exceptionID string) error
	Remember(ctx context.Context, events []history.Event) error
}

// Activities do the work that touches the outside world.
type Activities struct{ Ledger Ledger }

// These failures need a person, so Temporal must not retry them.
const (
	booksChanged = "BooksChanged"
	badData      = "BadData"
)

// Check loads the books as they are now and compares them again.
func (a *Activities) Check(ctx context.Context, client string) (check.Report, error) {
	m, err := a.Ledger.Load(ctx, client)
	if errors.Is(err, ledger.ErrNoClient) {
		return check.Report{}, temporal.NewNonRetryableApplicationError(err.Error(), badData, err)
	}
	if err != nil {
		return check.Report{}, err
	}
	r, err := check.Run(m)
	if err != nil {
		return check.Report{}, temporal.NewNonRetryableApplicationError(err.Error(), badData, err)
	}
	return r, nil
}

// ApplyFix makes one approved change to the books.
func (a *Activities) ApplyFix(ctx context.Context, client, key, exceptionID string) error {
	err := a.Ledger.Apply(ctx, client, key, exceptionID)
	if errors.Is(err, ledger.ErrChanged) {
		return temporal.NewNonRetryableApplicationError(err.Error(), booksChanged, err)
	}
	return err
}

// Remember saves what happened, so it outlives the month end.
func (a *Activities) Remember(ctx context.Context, events []history.Event) error {
	return a.Ledger.Remember(ctx, events)
}

// Remind tells the firm that a month end is still waiting. For now it only logs.
func (a *Activities) Remind(ctx context.Context, client, month string, open int) error {
	activity.GetLogger(ctx).Info("A month end is waiting for a person", "client", client, "month", month, "open", open)
	return nil
}
