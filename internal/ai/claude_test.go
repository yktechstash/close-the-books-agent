package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/budget"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// wallet is a purse in memory.
type wallet struct{ left money.Micros }

func (w *wallet) Take(_ context.Context, most money.Micros) (budget.Settle, error) {
	if most > w.left {
		return nil, budget.ErrSpent
	}
	w.left -= most
	return func(_ context.Context, cost money.Micros) error { w.left += most - cost; return nil }, nil
}

// fake stands in for the Claude API. It gives the answers in order, and keeps what it was sent.
func fake(t *testing.T, w *wallet, answers ...string) (*Claude, *[]string) {
	sent := &[]string{}
	s := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*sent = append(*sent, string(body))
		if len(*sent) > len(answers) || answers[len(*sent)-1] == "" {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(rw, answers[len(*sent)-1])
	}))
	t.Cleanup(s.Close)
	c, err := New("test", "claude-sonnet-5-6", w, option.WithBaseURL(s.URL), option.WithMaxRetries(0))
	require.NoError(t, err)
	return c, sent
}

// says is an answer from the API that cost $0.0124.
func says(stop, content string) string {
	return `{"id":"m","type":"message","role":"assistant","model":"claude-sonnet-5-6","stop_reason":"` + stop + `","content":[` + content + `],
		"usage":{"input_tokens":1000,"output_tokens":1000,"cache_read_input_tokens":4000,"cache_creation_input_tokens":0}}`
}

func TestCallPays(t *testing.T) {
	ask := anthropic.MessageNewParams{MaxTokens: 8000, Messages: []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock("hello"))}}

	w := &wallet{left: 1_000_000}
	c, _ := fake(t, w, says("end_turn", `{"type":"text","text":"hi"}`), "")
	_, err := c.call(t.Context(), ask)
	require.NoError(t, err)
	require.EqualValues(t, 1_000_000-12_400, w.left)

	_, err = c.call(t.Context(), ask)
	require.Error(t, err)
	require.EqualValues(t, 1_000_000-12_400, w.left, "a refused request is free")

	c, _ = fake(t, w)
	c.api = anthropic.NewClient(option.WithAPIKey("test"), option.WithBaseURL("http://127.0.0.1:1"), option.WithMaxRetries(0))
	_, err = c.call(t.Context(), ask)
	require.Error(t, err)
	require.Less(t, w.left, money.Micros(1_000_000-12_400-80_000), "without an answer it may have been charged")

	c, sent := fake(t, &wallet{left: 80_000}, says("end_turn", ""))
	_, err = c.call(t.Context(), ask)
	require.ErrorIs(t, err, budget.ErrSpent)
	require.Empty(t, *sent, "nothing is asked when the money may not be enough")

	_, err = New("test", "unknown", w)
	require.Error(t, err)
}

func TestCostRoundsUp(t *testing.T) {
	require.EqualValues(t, 1, prices["claude-sonnet-5-6"].cost(anthropic.Usage{CacheReadInputTokens: 1}))
}
