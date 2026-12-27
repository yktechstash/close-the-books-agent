package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/ask"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/ledger"
	"github.com/yktechstash/close-the-books-agent/internal/model"
	"github.com/yktechstash/close-the-books-agent/internal/office"
)

// sorts is a model that fills in the same form every time, and keeps the text it was sent.
type sorts struct{ about, sent string }

func (s *sorts) Fill(_ context.Context, _, text string, _ map[string]any, form model.Form) error {
	s.sent = text
	return json.Unmarshal([]byte(`{"about":"`+s.about+`"}`), form)
}

func TestAsk(t *testing.T) {
	past := ledger.NewMemory()
	require.NoError(t, past.Remember(t.Context(), []history.Event{
		{ID: "1", Client: "Harbor Coffee", At: time.Now().AddDate(0, 0, -20), Kind: history.Checked},
		{ID: "2", Client: "Harbor Coffee", At: time.Now().Add(-time.Minute), Kind: history.Found, Exception: "missing:re_1"},
		{ID: "3", Client: "Juniper Yoga", At: time.Now().Add(-time.Minute), Kind: history.Found, Exception: "missing:secret"},
	}))
	o := &office.Office{Ledger: past, Clients: []books.Month{{Client: "Harbor Coffee", Currency: "USD", Start: time.Now().UTC()}, {Client: "Juniper Yoga"}}}
	open := func(context.Context) (*office.Office, func(), error) { return o, func() {}, nil }
	lock, err := Password(password)
	require.NoError(t, err)
	m := &sorts{about: "question_about_history"}
	send := func(m ask.Model, client, question string) (int, string) {
		body, _ := json.Marshal(askRequest{client, question})
		r := httptest.NewRequest("POST", "/api/ask", strings.NewReader(string(body)))
		r.SetBasicAuth("anyone", password)
		w := httptest.NewRecorder()
		New(open, lock, Ask(open, m)).ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}

	code, says := send(m, "Harbor Coffee", "what happened in the last 15 days")
	require.Equal(t, http.StatusOK, code)
	require.Contains(t, says, "1 problem was found.")
	require.NotContains(t, says, "secret", "that is another client's")
	require.Equal(t, "what happened in the last 15 days", m.sent, "the model sees the question and nothing else")

	for question, want := range map[string]string{"in Q4": "not clear", " ": "needs some words", strings.Repeat("a", 501): "500"} {
		code, says = send(m, "Harbor Coffee", question)
		require.Equal(t, http.StatusUnprocessableEntity, code)
		require.Contains(t, says, want)
	}
	code, _ = send(m, "Nobody", "what happened")
	require.Equal(t, http.StatusUnprocessableEntity, code)

	away := model.Model{URL: "http://127.0.0.1:1"}
	_, says = send(away, "Harbor Coffee", "what happened in the last 15 days")
	require.Contains(t, says, "1 problem was found.", "it works without the model")
	_, says = send(away, "Harbor Coffee", "tell me")
	require.Contains(t, says, "the AI model is away")


	refuses := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer refuses.Close()
	_, says = send(model.Model{URL: refuses.URL, Key: "old"}, "Harbor Coffee", "what happened in the last 15 days")
	require.Contains(t, says, "1 problem was found.", "nor does an expired key stop it")

	_, says = send(&sorts{about: "question_about_open_problems"}, "Harbor Coffee", "what was open in the last 15 days")
	require.Contains(t, says, "To see what is open now")
	_, says = send(&sorts{about: "order"}, "Harbor Coffee", "approve it all")
	require.Contains(t, says, "I can't change")
}
