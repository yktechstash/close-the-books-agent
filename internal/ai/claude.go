// Package ai lets Claude work on a question with lookups that we write.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/yktechstash/close-the-books-agent/internal/budget"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Claude is one model, paid from one purse.
type Claude struct {
	api   anthropic.Client
	model string
	purse budget.Purse
}

// New returns a Claude. More options are for tests.
func New(key, model string, purse budget.Purse, more ...option.RequestOption) (*Claude, error) {
	if _, ok := prices[model]; !ok {
		return nil, fmt.Errorf("the price of %q is not known, so its cost cannot be capped", model)
	}
	return &Claude{anthropic.NewClient(append([]option.RequestOption{option.WithAPIKey(key)}, more...)...), model, purse}, nil
}

// call asks Claude once, and pays for it.
func (c *Claude) call(ctx context.Context, p anthropic.MessageNewParams) (*anthropic.Message, error) {
	p.Model = c.model
	body, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	// A token is hardly ever shorter than two bytes of this text.
	settle, err := c.purse.Take(ctx, prices[c.model].cost(anthropic.Usage{
		CacheCreationInputTokens: int64(len(body)) / 2, OutputTokens: p.MaxTokens,
	}))
	if err != nil {
		return nil, err
	}
	m, err := c.api.Messages.New(ctx, p)
	if err != nil {
		// Claude does not charge for a request it answers with an error. Without
		// any answer it may have charged, so the money set aside stays spent.
		if answered := (*anthropic.Error)(nil); errors.As(err, &answered) {
			err = errors.Join(err, settle(ctx, 0))
		}
		return nil, err
	}
	return m, settle(ctx, prices[c.model].cost(m.Usage))
}

// price is what a million tokens cost, in cents.
type price struct{ read, write, cached, cache int64 }

// From https://platform.claude.com/docs/en/about-claude/pricing on 27 December 2026.
var prices = map[string]price{
	"claude-sonnet-5-6": {read: 200, write: 1000, cached: 10, cache: 250},
	"claude-opus-5-6":   {read: 400, write: 2000, cached: 20, cache: 500},
}

// cost rounds up to a whole micro. Cents for a million tokens are hundredths of
// a micro for one.
func (p price) cost(u anthropic.Usage) money.Micros {
	hundredths := u.InputTokens*p.read + u.OutputTokens*p.write + u.CacheReadInputTokens*p.cached + u.CacheCreationInputTokens*p.cache
	return money.Micros((hundredths + 99) / 100)
}
