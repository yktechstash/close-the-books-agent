package web

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/ask"
	"github.com/yktechstash/close-the-books-agent/internal/office"
)

const (
	longest    = 500              // bytes in a question
	understand = 20 * time.Second // for the model, which leaves time to look things up
)

type askRequest struct {
	Client   string `json:"client"`
	Question string `json:"question"`
}

// Ask adds the address that answers questions. Only the question itself goes to
// the model, never the books.
func Ask(open office.Open, m ask.Model) func(*http.ServeMux) {
	return func(mux *http.ServeMux) {
		mux.HandleFunc("POST /api/ask", answer(open, func(ctx context.Context, o *office.Office, r askRequest) (any, error) {
			month, err := o.Month(r.Client)
			if err != nil {
				return nil, err
			}
			if text := strings.TrimSpace(r.Question); text == "" || len(text) > longest {
				return nil, office.Refuse("a question needs some words, but not more than 500 characters")
			}
			now := time.Now().In(month.Start.Location())
			first, cancel := context.WithTimeout(ctx, understand)
			q, err := ask.Understand(first, m, r.Question, now)
			cancel()
			if errors.Is(err, ask.ErrUnclear) {
				return nil, office.Refuse(err.Error() + ". Try one time, such as \"in the last 15 days\" or \"from 1 to 10 December\"")
			}
			if err != nil {
				log.Printf("sorting a question: %v", err)
				return nil, office.Refuse("the AI model is away, so only questions with a time or a record work now, such as \"what happened in the last 15 days\"")
			}
			b := ask.Books{Client: month.Client, Currency: month.Currency}
			if q.About != ask.Past && q.About != ask.Now {
				return ask.Refusal(q), nil
			}
			if b.Past, err = o.Ledger.Recall(ctx, month.Client, time.Time{}, now.Add(time.Minute)); err != nil {
				return nil, err
			}
			if q.About == ask.Past {
				return ask.Tell(q, b, now), nil
			}
			state, err := o.State(ctx, month.Client, patience)
			if err != nil {
				return nil, err
			}
			return ask.Standing(q, b, state, now), nil
		}))
	}
}
