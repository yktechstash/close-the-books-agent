// Package budget keeps what the AI costs under a monthly cap.
package budget

import (
	"context"
	"errors"

	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// ErrSpent means there is not enough left this month.
var ErrSpent = errors.New("this month's AI budget is used up")

// Purse holds this month's money, in US dollars. Take the most that a call can
// cost before making it, and return the rest afterwards. That way, many calls at
// the same time cannot go over the cap together.
type Purse interface {
	// Take sets an amount aside, or returns ErrSpent and takes nothing.
	Take(ctx context.Context, amount money.Micros) error
	// Return puts back what was not used.
	Return(ctx context.Context, amount money.Micros) error
}
