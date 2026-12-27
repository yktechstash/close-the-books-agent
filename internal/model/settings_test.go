package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSettings(t *testing.T) {
	from := func(set map[string]string) Model { return Settings(func(name string) string { return set[name] }) }
	require.Equal(t, Model{"https://api.cloudflare.com/client/v4/accounts/abc/ai/v1", "@cf/qwen/qwen3-30b-a3b-fp8", "k"},
		from(map[string]string{"CLOUDFLARE_ACCOUNT": "abc", "MODEL_KEY": "k"}))
	require.Equal(t, Model{URL: "http://127.0.0.1:8080/v1"}, from(map[string]string{"MODEL_URL": "http://127.0.0.1:8080/v1"}))
	require.ErrorIs(t, from(nil).Fill(t.Context(), "", "", nil, &when{}), ErrAway)
}
