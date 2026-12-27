// Package budget keeps what the AI costs under a monthly cap.
package budget

import (
	"context"
	"errors"

	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// ErrSpent means there is not enough left this month.
var ErrSpent = errors.New("this month's AI budget is used up")

// Purse holds this month's money, in US dollars.
type Purse interface {
	// Take sets aside the most that a call can cost, before the call is made.
	// That way, many calls at the same time cannot go over the cap together. It
	// returns ErrSpent, and takes nothing, when there is not enough.
	//
	// Afterwards, settle once with what the call did cost. Money that is never
	// settled, because the app stopped for example, counts as spent.
	Take(ctx context.Context, most money.Micros) (Settle, error)
}

// Settle replaces the amount set aside with the real cost. It also works when
// ctx is cancelled, because the money is spent even if nobody waits any more.
type Settle func(ctx context.Context, cost money.Micros) error
