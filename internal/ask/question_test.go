package ask

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/model"
)

// says is a model that always gives the same answer.
type says string

func (s says) Fill(_ context.Context, _, _ string, _ map[string]any, form model.Form) error {
	return json.Unmarshal([]byte(s), form)
}

func TestUnderstand(t *testing.T) {
	m := says(`{"about":"question_about_history","only":"everything","person":"Dana"}`)
	q, err := Understand(t.Context(), m, "What did dana do with po_2 in the last 15 days?", time.Now())
	require.NoError(t, err)
	require.Equal(t, "Dana", q.Person)
	require.Equal(t, "po_2", q.Find, "and not the 15 of the days")

	q, err = Understand(t.Context(), m, "Who dismissed the $1,015.00 fee?", time.Now())
	require.NoError(t, err)
	require.Empty(t, q.Person, "the question names nobody")
	require.Equal(t, "1,015.00", q.Find)
}

func TestUnderstandAlone(t *testing.T) {
	away := model.Model{URL: "http://127.0.0.1:1"}
	q, err := Understand(t.Context(), away, "what happened in the last 15 days", time.Now())
	require.NoError(t, err)
	require.True(t, q.Guessed)
	require.Equal(t, Past, q.About)

	_, err = Understand(t.Context(), away, "tell me a joke", time.Now())
	require.ErrorIs(t, err, model.ErrAway)
}

func TestPart(t *testing.T) {
	for text, want := range map[string]string{
		"what happened": Everything, "Who approved it?": Decisions, "which problems were fixed": Solved, "new problems": New,
		"what was flagged": New, "did anyone start over": Restarts, "has the month end been started over": Restarts, "any start-overs": Restarts,
	} {
		require.Equal(t, want, part(text), text)
	}
}
