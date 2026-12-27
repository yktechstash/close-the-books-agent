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
	"time"
)

// ErrAway means the model cannot answer now, for example because the computer it
// runs on is asleep, or because the free use for today is over.
var ErrAway = errors.New("the model is not available")

var errInvalid = errors.New("the model's answer cannot be used")

const (
	maxWritten = 600         // tokens in one answer, so that a confused model stops
	maxRead    = 1 << 20     // bytes
	patience   = time.Minute // for one try
)

// Model is one model on one server.
type Model struct {
	URL  string // up to and including v1, such as http://127.0.0.1:8080/v1
	Name string // empty for a server that has only one
	Key  string // empty for a server on the same computer
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ask sends a conversation, and returns what the model wrote. Shape is the JSON
// schema of the answer, which not every server enforces.
func (m Model) ask(ctx context.Context, asked []message, shape map[string]any) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	body, err := json.Marshal(map[string]any{
		"model":                m.Name,
		"messages":             asked,
		"response_format":      map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "form", "strict": true, "schema": shape}},
		"temperature":          0, // the same question gets the same answer
		"max_tokens":           maxWritten,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return "", err
	}
	url := strings.TrimSuffix(m.URL, "/") + "/chat/completions"
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/json")
	if m.Key != "" {
		r.Header.Set("Authorization", "Bearer "+m.Key)
	}
	answer, err := http.DefaultClient.Do(r)
	var data []byte
	if err == nil {
		defer answer.Body.Close()
		data, err = io.ReadAll(io.LimitReader(answer.Body, maxRead))
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrAway, err)
	}
	if s := answer.StatusCode; s >= 500 || s == http.StatusTooManyRequests || s == http.StatusRequestTimeout {
		return "", fmt.Errorf("%w: %s", ErrAway, answer.Status)
	}
	if answer.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the model answered %s: %.300s", answer.Status, data)
	}
	var out struct {
		Choices []struct {
			Message message
			Finish  string `json:"finish_reason"`
		}
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Choices) != 1 {
		return "", fmt.Errorf("the model sent no answer: %.300s", data)
	}
	written := out.Choices[0].Message.Content
	if out.Choices[0].Finish != "stop" {
		return written, fmt.Errorf("%w: it did not finish", errInvalid)
	}
	return written, nil
}
