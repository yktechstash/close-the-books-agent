package model

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

type when struct{ When string }

func (w *when) Valid() error {
	if w.When != "today" {
		return errors.New("only today will do")
	}
	return nil
}

// server gives the answers in order, then the last one again. An answer that is
// a number is a status.
func server(t *testing.T, answers ...any) (Model, *[]string) {
	sent := &[]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*sent = append(*sent, r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		answer := answers[min(len(*sent), len(answers))-1]
		if status, ok := answer.(int); ok {
			w.WriteHeader(status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": answer},
		}}})
	}))
	t.Cleanup(s.Close)
	return Model{s.URL + "/v1/", "small", "secret"}, sent
}

func TestFill(t *testing.T) {
	right := `{"when":"today"}`
	for name, c := range map[string]struct {
		answers []any
		asked   int
		problem string
	}{
		"right":                 {[]any{right}, 1, ""},
		"thinks aloud":          {[]any{"<think>{hm}</think>\n```json\n" + right + "\n```"}, 1, ""},
		"right the second time": {[]any{`{"when":"never"}`, right}, 2, ""},
		"never right":           {[]any{`{"when":"never"}`}, 2, "only today"},
		"no form":               {[]any{"I would rather not"}, 2, "no form"},
		"broken form":           {[]any{`{"when":}`}, 2, "cannot be used"},
		"wrong request":         {[]any{http.StatusBadRequest}, 1, "400"},
	} {
		t.Run(name, func(t *testing.T) {
			m, sent := server(t, c.answers...)
			var form when
			err := m.Fill(t.Context(), "the rules", "the text", map[string]any{"type": "object"}, &form)
			require.Len(t, *sent, c.asked)
			if c.problem != "" {
				require.ErrorContains(t, err, c.problem)
				require.NotErrorIs(t, err, ErrAway)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "today", form.When)
			require.Contains(t, (*sent)[0], "/v1/chat/completions Bearer secret ")
			require.Contains(t, (*sent)[0], `"model":"small"`)
			require.Contains(t, (*sent)[0], `"schema":{"type":"object"}`)
			require.Contains(t, (*sent)[0], `{"role":"user","content":"the text"}`)
		})
	}
}

func TestAway(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests} {
		m, _ := server(t, status)
		require.ErrorIs(t, m.Fill(t.Context(), "", "", nil, &when{}), ErrAway)
	}
	require.ErrorIs(t, Model{URL: "http://127.0.0.1:1"}.Fill(t.Context(), "", "", nil, &when{}), ErrAway)
}
