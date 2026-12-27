package ledger

import (
	"context"
	"fmt"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/budget"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

const spending = `
CREATE TABLE IF NOT EXISTS ai_spending (month date PRIMARY KEY, spent bigint NOT NULL CHECK (spent >= 0));`

// purse is a budget.Purse that every copy of the app shares.
type purse struct {
	l   *Postgres
	cap money.Micros
	now func() time.Time
}

// Purse returns this month's money for AI. The month changes at midnight UTC.
func (l *Postgres) Purse(cap money.Micros) budget.Purse { return purse{l, cap, time.Now} }

func (p purse) Take(ctx context.Context, most money.Micros) (budget.Settle, error) {
	if most < 0 {
		return nil, fmt.Errorf("cannot set aside %s", most)
	}
	if most > p.cap {
		return nil, budget.ErrSpent
	}
	month := p.now().UTC().Format("2006-01") + "-01"
	tag, err := p.l.pool.Exec(ctx, `INSERT INTO ai_spending (month, spent) VALUES ($3::text::date, $1)
		ON CONFLICT (month) DO UPDATE SET spent = ai_spending.spent + excluded.spent
		WHERE ai_spending.spent + excluded.spent <= $2`, int64(most), int64(p.cap), month)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, budget.ErrSpent
	}
	return func(ctx context.Context, cost money.Micros) error {
		if cost < 0 {
			return fmt.Errorf("a call cannot cost %s", cost)
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		// The month it was taken from, which may be over by now.
		_, err := p.l.pool.Exec(ctx, `UPDATE ai_spending SET spent = spent + $1 WHERE month = $2::text::date`, int64(cost-most), month)
		return err
	}, nil
}
