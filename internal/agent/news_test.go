package agent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/investigate"
)

func about(ids ...string) investigate.Case { return investigate.Case{Title: ids[0], Exceptions: ids} }

func TestTake(t *testing.T) {
	var s State
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	look := func(cases []investigate.Case, open ...string) (asked, settled []string) {
		at = at.AddDate(0, 0, 1)
		n := s.take(Sight{Cases: cases, Open: open}, at)
		for _, q := range n.Asked {
			asked = append(asked, q.Title)
		}
		for _, q := range n.Settled {
			settled = append(settled, q.Title)
		}
		return asked, settled
	}
	fee, lost, late := about("fee:1@a"), about("lost:2@a"), about("late:3@a")
	late.Early = true

	asked, settled := look([]investigate.Case{fee, lost, late}, "fee:1@a", "lost:2@a", "late:3@a")
	require.Equal(t, []string{"fee:1@a", "lost:2@a"}, asked, "the recent one may solve itself")
	require.Empty(t, settled)
	require.Equal(t, 1, s.Early)

	asked, settled = look([]investigate.Case{fee, lost}, "fee:1@a", "lost:2@a")
	require.Empty(t, asked, "it does not ask twice")
	require.Empty(t, settled)

	asked, settled = look([]investigate.Case{fee, lost}, "fee:1@a")
	require.Empty(t, asked)
	require.Equal(t, []string{"lost:2@a"}, settled, "a person dismissed it, so it is still in the books")

	asked, settled = look([]investigate.Case{about("fee:1@b", "fee:4@a")}, "fee:1@b", "fee:4@a")
	require.Equal(t, []string{"fee:1@b"}, asked, "it changed and grew")
	require.Empty(t, settled, "and is not settled")
	require.Len(t, s.Asked, 2)

	_, settled = look(nil)
	require.Equal(t, []string{"fee:1@b"}, settled)

	for range 2 * remembers {
		look([]investigate.Case{fee}, "fee:1@a")
		look(nil)
	}
	require.Len(t, s.Asked, remembers)
}
