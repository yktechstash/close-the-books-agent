package model

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

const cutOff = `{"when":"today","why":"cut off"}`

// server gives the answers in order, then the last one again. An answer that is
// a number is a status.
func server(t *testing.T, answers ...any) (Model, *[]string) {
	sent := &[]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*sent = append(*sent, r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		finish := "stop"
		answer := answers[min(len(*sent), len(answers))-1]
		if answer == cutOff {
			finish = "length"
		}
		if status, ok := answer.(int); ok {
			w.WriteHeader(status)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": finish, "message": map[string]any{"role": "assistant", "content": answer},
		}}})
	}))
	t.Cleanup(s.Close)
	return Model{s.URL + "/v1/", "small", "secret"}, sent
}

func problem(m Model) error {
	_, err := m.ask(context.Background(), []message{{"user", "hello"}}, nil)
	return err
}

func TestAsk(t *testing.T) {
	m, sent := server(t, "hi", cutOff, http.StatusBadRequest)
	written, err := m.ask(t.Context(), []message{{"system", "the rules"}, {"user", "the text"}}, map[string]any{"type": "object"})
	require.NoError(t, err)
	require.Equal(t, "hi", written)
	require.Contains(t, (*sent)[0], "/v1/chat/completions Bearer secret ")
	require.Contains(t, (*sent)[0], `"model":"small"`)
	require.Contains(t, (*sent)[0], `"schema":{"type":"object"}`)
	require.Contains(t, (*sent)[0], `{"role":"user","content":"the text"}`)

	require.ErrorIs(t, problem(m), errInvalid, "it was cut off")
	err = problem(m)
	require.ErrorContains(t, err, "400")
	require.NotErrorIs(t, err, ErrAway)
}

func TestAway(t *testing.T) {
	for _, status := range []int{http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusBadGateway} {
		m, _ := server(t, status)
		require.ErrorIs(t, problem(m), ErrAway)
	}
	require.ErrorIs(t, problem(Model{URL: "http://127.0.0.1:1"}), ErrAway)
}
