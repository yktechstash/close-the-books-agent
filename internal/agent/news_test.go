package agent

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/investigate"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

// about makes a case from IDs such as "missing:ch_5@a", which is about record ch_5.
func about(ids ...string) investigate.Case {
	c := investigate.Case{Title: strings.Join(ids, "+")}
	for _, id := range ids {
		_, record, _ := strings.Cut(id, ":")
		record, _, _ = strings.Cut(record, "@")
		c.Parts = append(c.Parts, investigate.Part{ID: id, Title: id, Records: []string{record}})
	}
	return c
}

func early(c investigate.Case) investigate.Case { c.Early = true; return c }

func TestTake(t *testing.T) {
	var s State
	for _, look := range []struct {
		why            string
		cases          []investigate.Case
		asked, settled []string
	}{
		{"a recent one may solve itself", []investigate.Case{about("fee:1@a", "fee:2@a"), early(about("missing:3@a"))}, []string{"fee:1@a+fee:2@a"}, nil},
		{"it does not ask twice", []investigate.Case{about("fee:1@a", "fee:2@a")}, nil, nil},
		{"one part is settled, and the rest waits", []investigate.Case{about("fee:2@a")}, nil, []string{"fee:1@a"}},
		{"it grew", []investigate.Case{about("fee:2@a", "fee:4@a")}, []string{"fee:2@a+fee:4@a"}, nil},
		{"its type and details changed, so it is not settled", []investigate.Case{about("wrong:2@b"), about("fee:4@a")}, []string{"wrong:2@b"}, nil},
		{"recent again, but still there", []investigate.Case{early(about("missing:2@c")), about("fee:4@a")}, nil, nil},
		{"all gone", nil, nil, []string{"fee:4@a", "wrong:2@b"}},
		{"back again", []investigate.Case{about("fee:4@a")}, []string{"fee:4@a"}, nil},
	} {
		n := s.take(Sight{Cases: look.cases}, time.Now())
		titles := func(all []Question) (out []string) {
			for _, q := range all {
				out = append(out, q.Title)
			}
			return out
		}
		require.Equal(t, look.asked, titles(n.Asked), look.why)
		require.ElementsMatch(t, look.settled, titles(n.Settled), look.why)
		for _, q := range s.unsent() {
			require.Len(t, q.Parts, 1+strings.Count(q.Title, "+"), look.why+": it reads as it is now")
		}
	}
	for range 2 * remembers {
		s.take(Sight{Cases: []investigate.Case{about("fee:1@a")}}, time.Now())
		s.take(Sight{}, time.Now())
	}
	require.Len(t, s.Asked, remembers)
}

// One lost payout can be wrong in the books and at the bank.
func TestTwoProblemsWithOnePayout(t *testing.T) {
	m := sample.Firm()[0].Month
	m.Bank = append(m.Bank[:1:1], m.Bank[2:]...)
	m.Entries = slices.DeleteFunc(slices.Clone(m.Entries), func(e books.Entry) bool { return e.ID == "qb_po_2" })
	r, err := check.Run(m)
	require.NoError(t, err)
	var s State
	for _, asked := range []int{2, 0, 0} {
		n := s.take(Sight{Cases: investigate.Look(m, r, m.End.AddDate(0, 0, 9))}, time.Now())
		require.Len(t, n.Asked, asked)
		require.Equal(t, 2, n.Waiting)
	}
}
