// Package agent follows a month end without being asked. It looks at the books
// every day, investigates what is wrong, brings it to a person and waits. Once
// they decide, it wakes up, checks the result and goes on. It never decides
// anything itself: nothing here can approve, dismiss or change the books.
package agent

import (
	"slices"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/investigate"
)

const remembers = 50 // settled questions

// State is what an agent knows.
type State struct {
	Busy   bool       `json:"busy"` // looking at the books right now
	Looked time.Time  `json:"looked"`
	Looks  int        `json:"looks"`
	Asked  []Question `json:"asked"`
	Early  int        `json:"early"` // problems too recent to bring up
}

// Question is a case that the agent brought to a person.
type Question struct {
	investigate.Case
	At      time.Time `json:"at"`
	Settled time.Time `json:"settled"` // zero while it waits
}

// Sight is what the agent sees when it looks.
type Sight struct {
	Cases []investigate.Case `json:"cases"`
	Open  []string           `json:"open"` // IDs of the exceptions that wait for a person
	Over  bool               `json:"over"` // the month end is done
}

// News is what changed since the last look.
type News struct {
	Client  string     `json:"client"`
	Key     string     `json:"key"` // with Look, the same on every retry and never used again
	Look    int        `json:"look"`
	Asked   []Question `json:"asked"`
	Settled []Question `json:"settled"`
	Waiting int        `json:"waiting"` // questions without an answer, new ones included
	Over    bool       `json:"over"`
}

// take compares what it sees with what it has asked before.
func (s *State) take(now Sight, at time.Time) News {
	s.Looks++
	s.Looked, s.Early = at, 0
	open := func(id string) bool { return slices.Contains(now.Open, id) }
	n := News{Look: s.Looks, Over: now.Over}
	for _, c := range now.Cases {
		if !slices.ContainsFunc(c.Exceptions, open) {
			continue // a person has dealt with it
		}
		if c.Early {
			s.Early++
			continue
		}
		asked := func(id string) bool {
			return slices.ContainsFunc(s.Asked, func(q Question) bool { return q.Settled.IsZero() && slices.Contains(q.Exceptions, id) })
		}
		if !slices.ContainsFunc(c.Exceptions, func(id string) bool { return open(id) && !asked(id) }) {
			continue
		}
		// It has grown, so the new question replaces the old one.
		s.Asked = slices.DeleteFunc(s.Asked, func(q Question) bool {
			return q.Settled.IsZero() && overlap(q.Exceptions, c.Exceptions)
		})
		q := Question{Case: c, At: at}
		s.Asked, n.Asked = append(s.Asked, q), append(n.Asked, q)
	}
	for i, q := range s.Asked {
		if !q.Settled.IsZero() {
			continue
		}
		if slices.ContainsFunc(q.Exceptions, open) {
			n.Waiting++
			continue
		}
		s.Asked[i].Settled = at
		n.Settled = append(n.Settled, s.Asked[i])
	}
	for i := 0; len(s.Asked) > remembers && i < len(s.Asked); {
		if s.Asked[i].Settled.IsZero() {
			i++
			continue
		}
		s.Asked = slices.Delete(s.Asked, i, i+1)
	}
	return n
}

// overlap says whether two cases have a problem in common, even if its details
// changed. The part of an ID before the @ stays the same then.
func overlap(a, b []string) bool {
	problem := func(id string) string { id, _, _ = strings.Cut(id, "@"); return id }
	return slices.ContainsFunc(a, func(x string) bool {
		return slices.ContainsFunc(b, func(y string) bool { return problem(x) == problem(y) })
	})
}
