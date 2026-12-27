// Package model asks a small open AI model. It can run on the owner's own
// computer or on a hosted service, as long as it speaks the OpenAI format.
package model

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ErrAway means the model cannot answer now, for example because the computer it
// runs on is asleep, or because the free use for today is over.
var ErrAway = errors.New("the model is not available")

var errInvalid = errors.New("the model's answer cannot be used")

const (
	maxWritten = 600     // tokens in one answer, so that a confused model stops
	maxRead    = 1 << 20 // bytes
)

// Model is one model on one server.
type Model struct {
	URL  string // up to and including v1, such as http://127.0.0.1:8080/v1
	Name string // empty for a server that has only one
	Key  string // empty for a server on the same computer
}

// Form is something the model fills in. Valid says what is wrong with it, because
// not every server holds the model to the schema.
type Form interface{ Valid() error }

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Fill has the model fill in a form about a text. Shape is the JSON schema of
// the form. A form that is not valid gets one more try.
func (m Model) Fill(ctx context.Context, rules, text string, shape map[string]any, form Form) error {
	err := m.fill(ctx, rules, text, shape, form)
	if errors.Is(err, errInvalid) {
		err = m.fill(ctx, rules, text, shape, form)
	}
	return err
}

func (m Model) fill(ctx context.Context, rules, text string, shape map[string]any, form Form) error {
	body, err := json.Marshal(map[string]any{
		"model":                m.Name,
		"messages":             []message{{"system", rules}, {"user", text}},
		"response_format":      map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "form", "strict": true, "schema": shape}},
		"temperature":          0, // the same question gets the same answer
		"max_tokens":           maxWritten,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(m.URL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	if m.Key != "" {
		r.Header.Set("Authorization", "Bearer "+m.Key)
	}
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAway, err)
	}
	defer answer.Body.Close()
	data, err := io.ReadAll(io.LimitReader(answer.Body, maxRead))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrAway, err)
	}
	if answer.StatusCode == http.StatusServiceUnavailable || answer.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("%w: %s", ErrAway, answer.Status)
	}
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("the model answered %s: %.300s", answer.Status, data)
	}
	var out struct {
		Choices []struct {
			Message message `json:"message"`
			Finish  string  `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return err
	}
	if len(out.Choices) != 1 || out.Choices[0].Finish != "stop" {
		return fmt.Errorf("%w: it did not finish", errInvalid)
	}
	// Some models think aloud first, or wrap the form in a code block.
	written := out.Choices[0].Message.Content
	written = written[strings.LastIndex(written, "</think>")+1:]
	from, to := strings.Index(written, "{"), strings.LastIndex(written, "}")
	if from < 0 || to < from {
		return fmt.Errorf("%w: there is no form in it", errInvalid)
	}
	if err := json.Unmarshal([]byte(written[from:to+1]), form); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	if err := form.Valid(); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	return nil
}
