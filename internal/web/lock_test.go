package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/closing"
	"github.com/yktechstash/close-the-books-agent/internal/office"
	"github.com/yktechstash/close-the-books-agent/internal/signin"
)

func TestOnlyMembersGetIn(t *testing.T) {
	open := func(context.Context) (*office.Office, func(), error) { return &office.Office{}, func() {}, nil }
	sessions, err := signin.NewSessions("a secret that is long enough to use")
	require.NoError(t, err)
	members, err := signin.ParseMembers("ada@gmail.com=preparer")
	require.NoError(t, err)
	site := New(open, SignIn(signin.Doors{Sessions: sessions, Members: members}))

	for name, c := range map[string]struct {
		email, method, path, from string
		want                      int
		says                      string
	}{
		"signed out":      {"", "GET", "/", "", 303, "/signin"},
		"signed-out icon": {"", "GET", "/favicon.ico", "", 404, ""},
		"signed-out data": {"", "GET", "/api/clients", "", 401, "signed out"},
		"signed-out post": {"", "POST", "/api/decide", "same-origin", 401, "signed out"},
		"signing in":      {"", "GET", "/signin", "", 303, "accounts.google.com"},
		"not invited":     {"eve@gmail.com", "GET", "/api/me", "", 401, "signed out"},
		"member":          {"ada@gmail.com", "GET", "/", "", 200, "<h1>Multi-way Reconciliation Engine</h1>"},
		"who":             {"ada@gmail.com", "GET", "/api/me", "", 200, `{"email":"ada@gmail.com","role":"preparer"}`},
		"another website": {"ada@gmail.com", "POST", "/api/start", "cross-site", 403, ""},
		"wiping":          {"ada@gmail.com", "POST", "/api/start", "same-origin", 422, "needs a partner"},
		"forced sign-out": {"ada@gmail.com", "POST", "/signout", "cross-site", 403, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, c.path, strings.NewReader(`{"steps":"default","over":true}`))
			r.Header.Set("Sec-Fetch-Site", c.from)
			if c.email != "" {
				note, err := sessions.Seal(c.email, time.Now())
				require.NoError(t, err)
				r.AddCookie(&http.Cookie{Name: "__Host-session", Value: note})
			}
			w := httptest.NewRecorder()
			site.ServeHTTP(w, r)
			require.Equal(t, c.want, w.Code)
			require.Contains(t, w.Body.String()+w.Header().Get("Location"), c.says)
		})
	}
}

func TestABrowserCannotChooseWhoDecides(t *testing.T) {
	var sent closing.Decision
	temporal := &mocks.Client{}
	temporal.On("UpdateWorkflow", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		sent = args.Get(1).(client.UpdateWorkflowOptions).Args[0].(closing.Decision)
	}).Return(nil, errors.New("stop here"))
	o := &office.Office{Temporal: temporal, Clients: []books.Month{{Client: "x"}}}
	forged := `{"client":"x","by":"bo@gmail.com","role":"partner"}`

	for who, want := range map[signin.Member]closing.Decision{
		{}: {By: "bo@gmail.com"}, // no sign-in, so the typed name counts, but never the role
		{Email: "ada@gmail.com", Role: signin.Preparer}: {By: "ada@gmail.com", Role: signin.Preparer},
	} {
		r := httptest.NewRequest("POST", "/api/decide", strings.NewReader(forged))
		if who.Email != "" {
			r = r.WithContext(context.WithValue(r.Context(), memberKey{}, who))
		}
		open := func(context.Context) (*office.Office, func(), error) { return o, func() {}, nil }
		New(open, func(mux *http.ServeMux) http.Handler { return mux }).ServeHTTP(httptest.NewRecorder(), r)
		require.Equal(t, want, sent)
	}
}
