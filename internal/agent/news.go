// Package agent follows a month end without being asked. It looks at the books
// every day, investigates what is wrong, brings it to a person and waits. Once
// they decide, it wakes up, checks the result and goes on. It never decides
// anything itself: nothing here can approve, dismiss or change the books.
package agent

import (
	"slices"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/investigate"
)

const remembers = 50 // settled questions

// State is what an agent knows.
type State struct {
	Busy   bool       `json:"busy"` // looking at the books right now
	Looked time.Time  `json:"looked"`
	Tried  time.Time  `json:"tried"`  // when it last looked, or tried to
	Unseen bool       `json:"unseen"` // it could not see the books then
	Looks  int        `json:"looks"`
	Asked  []Question `json:"asked"`
	Early  int        `json:"early"` // problems too recent to bring up
}

// Question is a case that the agent brought to a person.
type Question struct {
	investigate.Case
	At      time.Time `json:"at"`
	Settled time.Time `json:"settled"` // zero while it waits
	Sent    bool      `json:"sent"`    // people had an email about it, if emails are set up
}

// Sight is what the agent sees when it looks.
type Sight struct {
	Cases []investigate.Case `json:"cases"` // only what still waits for a person
	Over  bool               `json:"over"`  // the month end is done
	// Unseen says that it could not look, so nothing may count as settled.
	Unseen bool `json:"unseen"`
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
	n := News{Look: s.Looks, Over: now.Over}
	n.Settled = s.settle(now.Cases, at)
	for _, c := range now.Cases {
		if c.Early {
			s.Early++
			continue
		}
		known := func(p investigate.Part) bool { // in every detail
			return slices.ContainsFunc(s.Asked, func(q Question) bool {
				return q.Settled.IsZero() && slices.ContainsFunc(q.Parts, func(o investigate.Part) bool { return o.ID == p.ID })
			})
		}
		if !slices.ContainsFunc(c.Parts, func(p investigate.Part) bool { return !known(p) }) {
			continue
		}
		// It has changed or grown, so the new question replaces the old one, or its part.
		s.Asked = slices.DeleteFunc(s.Asked, func(q Question) bool { return q.Settled.IsZero() && !slices.ContainsFunc(q.Parts, outside(c)) })
		for i, q := range s.Asked {
			if q.Settled.IsZero() {
				s.Asked[i].Parts = slices.DeleteFunc(slices.Clone(q.Parts), func(p investigate.Part) bool { return within(p, c) })
			}
		}
		q := Question{Case: c, At: at}
		s.Asked, n.Asked = append(s.Asked, q), append(n.Asked, q)
	}
	for i, q := range s.Asked {
		if !q.Settled.IsZero() {
			continue
		}
		n.Waiting++
		for _, c := range now.Cases { // what is left of a question reads as it is now
			if slices.EqualFunc(q.Parts, c.Parts, func(a, b investigate.Part) bool { return a.ID == b.ID }) {
				s.Asked[i].Case = c
			}
		}
	}
	return n
}

// unsent returns the open questions that people had no email about.
func (s *State) unsent() (out []Question) {
	for _, q := range s.Asked {
		if q.Settled.IsZero() && !q.Sent {
			out = append(out, q)
		}
	}
	return out
}

// settle finds what was asked about and is no longer there. If that is only part
// of a question, the rest keeps waiting.
func (s *State) settle(cases []investigate.Case, at time.Time) (out []Question) {
	gone := func(p investigate.Part) bool {
		return !slices.ContainsFunc(cases, func(c investigate.Case) bool { return within(p, c) })
	}
	var waiting []Question
	for _, q := range s.Asked {
		if !q.Settled.IsZero() {
			waiting = append(waiting, q)
			continue
		}
		var left []investigate.Part
		for _, p := range q.Parts {
			if !gone(p) {
				left = append(left, p)
				continue
			}
			done := q
			done.Title, done.Effect, done.Parts, done.Settled = p.Title, p.Effect, []investigate.Part{p}, at
			waiting, out = append(waiting, done), append(out, done)
		}
		if q.Parts = left; len(left) > 0 {
			waiting = append(waiting, q)
		}
	}
	for i := 0; i < len(waiting) && len(waiting) > remembers; {
		if waiting[i].Settled.IsZero() {
			i++
			continue
		}
		waiting = slices.Delete(waiting, i, i+1)
	}
	s.Asked = waiting
	return out
}

func outside(c investigate.Case) func(investigate.Part) bool {
	return func(p investigate.Part) bool { return !within(p, c) }
}

// within says whether a case is about the same records.
func within(p investigate.Part, c investigate.Case) bool {
	return slices.ContainsFunc(c.Parts, func(o investigate.Part) bool {
		return slices.ContainsFunc(o.Records, func(r string) bool { return slices.Contains(p.Records, r) })
	})
}
