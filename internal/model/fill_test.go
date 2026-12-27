package model

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type when struct{ When, Why string }

func (w *when) Valid() error {
	if w.When == "today" {
		return nil
	}
	return errors.New("only today will do")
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
		"right the second time": {[]any{`{"when":"never","why":"wrong"}`, right}, 2, ""},
		"never right":           {[]any{`{"when":"never"}`}, 2, "only today"},
		"cut off":               {[]any{cutOff}, 2, "did not finish"},
		"no form":               {[]any{"I would rather not"}, 2, "no form"},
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
			require.Equal(t, when{When: "today"}, form, "nothing may stay from a refused try")
			if c.asked == 2 {
				require.Contains(t, (*sent)[1], "only today will do")
			}
			require.Contains(t, (*sent)[0], `{"role":"user","content":"the text"}`)
		})
	}
}
