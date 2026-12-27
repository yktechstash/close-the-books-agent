package signin

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const secret = "a secret that is long enough to use"

func TestMembersAreInvitedByEmail(t *testing.T) {
	all, err := ParseMembers(" Ada@Example.com = partner , bo@example.com=preparer,")
	require.NoError(t, err)

	ada, ok := all.Find("ADA@example.com ")
	require.True(t, ok)
	require.Equal(t, Member{"ada@example.com", Partner}, ada)
	_, ok = all.Find("eve@example.com")
	require.False(t, ok)
	_, ok = Members{"kim@example.com": Partner}.Find("\u212aim@example.com") // a Kelvin sign
	require.False(t, ok)

	for list, says := range map[string]string{
		"":                               "nobody is invited",
		"ada=partner":                    "not an email address",
		"a@b.co c@d.co=partner":          "not an email address",
		"\u212aim@b.co=partner":          "not an email address",
		"ada@example.com":                "preparer or a partner",
		"ada@example.com=admin":          "preparer or a partner",
		"a@b.co=partner,A@b.co=preparer": "listed twice",
	} {
		_, err := ParseMembers(list)
		require.ErrorContains(t, err, says, list)
	}
}

func TestASessionCannotBeForgedOrReusedForever(t *testing.T) {
	_, err := NewSessions("short")
	require.Error(t, err)
	s, err := NewSessions(secret)
	require.NoError(t, err)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	note, err := s.Seal("ada@example.com", now)
	require.NoError(t, err)

	email, ok := s.Open(note, now.Add(sessionLength-time.Second))
	require.True(t, ok)
	require.Equal(t, "ada@example.com", email)

	other, err := NewSessions(strings.ToUpper(secret))
	require.NoError(t, err)
	forged, err := other.Seal("ada@example.com", now)
	require.NoError(t, err)
	body, _, _ := strings.Cut(note, ".")
	for name, bad := range map[string]string{"empty": "", "unsigned": body, "another secret": forged, "changed": "x" + note} {
		_, ok := s.Open(bad, now)
		require.False(t, ok, name)
	}
	_, ok = s.Open(note, now.Add(sessionLength))
	require.False(t, ok, "too old")
}
