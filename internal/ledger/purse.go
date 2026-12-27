package ledger

import (
	"context"

	"github.com/yktechstash/close-the-books-agent/internal/budget"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

const spending = `
CREATE TABLE IF NOT EXISTS ai_spending (month date PRIMARY KEY, spent bigint NOT NULL);`

const thisMonth = `date_trunc('month', now() AT TIME ZONE 'UTC')::date`

// purse is a budget.Purse that every copy of the app shares.
type purse struct {
	l   *Postgres
	cap money.Micros
}

// Purse returns this month's money for AI. The month changes at midnight UTC.
func (l *Postgres) Purse(cap money.Micros) budget.Purse { return purse{l, cap} }

func (p purse) Take(ctx context.Context, amount money.Micros) error {
	if amount > p.cap {
		return budget.ErrSpent
	}
	tag, err := p.l.pool.Exec(ctx, `INSERT INTO ai_spending (month, spent) VALUES (`+thisMonth+`, $1)
		ON CONFLICT (month) DO UPDATE SET spent = ai_spending.spent + excluded.spent
		WHERE ai_spending.spent + excluded.spent <= $2`, int64(amount), int64(p.cap))
	if err == nil && tag.RowsAffected() == 0 {
		return budget.ErrSpent
	}
	return err
}

// Return never goes below zero, because what was taken before midnight at the
// end of a month can come back after it.
func (p purse) Return(ctx context.Context, amount money.Micros) error {
	_, err := p.l.pool.Exec(ctx, `UPDATE ai_spending SET spent = greatest(spent - $1, 0) WHERE month = `+thisMonth, int64(amount))
	return err
}
