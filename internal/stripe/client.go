// Package stripe reads a client's sales, fees, refunds, disputes and payouts from Stripe.
package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// version pins what Stripe's answers look like.
const version = "2026-12-16.endive"

// Client reads one Stripe account. It has no way to change anything.
type Client struct {
	key  string
	base string // changed only in tests
	http *http.Client
}

// New takes a key that starts with rk_. Such a key can be limited to reading,
// while an sk_ key could also move money.
func New(key string) (*Client, error) {
	if !strings.HasPrefix(key, "rk_test_") && !strings.HasPrefix(key, "rk_live_") {
		return nil, errors.New("the Stripe key needs to be a restricted one, which starts with rk_")
	}
	// Following a redirect could send the key, or trust an answer, somewhere else.
	stay := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{key, "https://api.stripe.com", &http.Client{Timeout: 15 * time.Second, CheckRedirect: stay}}, nil
}

// String keeps the key out of logs.
func (c *Client) String() string { return "a Stripe client" }

// get reads one address into out.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+c.key)
	r.Header.Set("Stripe-Version", version)
	answer, err := c.http.Do(r)
	if err != nil {
		return fmt.Errorf("stripe: %w", err)
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		var said struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(answer.Body).Decode(&said) // the status alone is enough to go on
		return fmt.Errorf("stripe: %s: %s %s", path, answer.Status, said.Error.Message)
	}
	return json.NewDecoder(answer.Body).Decode(out)
}

// list reads every page of a list. It fails rather than return only a part.
func list[T interface{ id() string }](ctx context.Context, c *Client, path string, query url.Values) ([]T, error) {
	query = maps.Clone(query)
	query.Set("limit", "100")
	var all []T
	seen := map[string]bool{"": true} // where earlier pages ended
	for {
		var page struct {
			Object string `json:"object"`
			Data   []T    `json:"data"`
			More   *bool  `json:"has_more"`
		}
		if err := c.get(ctx, path, query, &page); err != nil {
			return nil, err
		}
		if page.Object != "list" || page.Data == nil || page.More == nil {
			return nil, fmt.Errorf("stripe: %s did not answer with a list", path)
		}
		all = append(all, page.Data...)
		if !*page.More {
			return all, nil
		}
		last := ""
		if n := len(page.Data); n > 0 {
			last = page.Data[n-1].id()
		}
		if seen[last] {
			return nil, fmt.Errorf("stripe: %s has more to read, but does not say where it goes on", path)
		}
		seen[last] = true
		query.Set("starting_after", last)
	}
}
