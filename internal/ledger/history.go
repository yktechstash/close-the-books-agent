package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/history"
)

// line is an event as it is stored.
type line struct {
	client, id string
	at         time.Time
	data       []byte
}

// lines prepares events for storing. Postgres keeps microseconds, so the times
// are cut to that everywhere.
func lines(events []history.Event) ([]line, error) {
	var out []line
	for _, e := range events {
		if e.Client == "" || e.ID == "" {
			return nil, errors.New("a line of the history needs a client and an ID")
		}
		e.At = e.At.UTC().Truncate(time.Microsecond)
		data, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		out = append(out, line{e.Client, e.ID, e.At, data})
	}
	return out, nil
}

// Remember adds lines to the history. A line that is already there stays as it was.
func (l *Memory) Remember(_ context.Context, events []history.Event) error {
	all, err := lines(events)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, x := range all {
		if !slices.ContainsFunc(l.past, func(old line) bool { return old.client == x.client && old.id == x.id }) {
			l.past = append(l.past, x)
		}
	}
	return nil
}

// Recall returns what happened to a client's books from one moment until just
// before another, oldest first.
func (l *Memory) Recall(_ context.Context, client string, from, until time.Time) ([]history.Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	past := slices.Clone(l.past)
	slices.SortStableFunc(past, func(a, b line) int { return a.at.Compare(b.at) })
	var out []history.Event
	for _, x := range past {
		if x.client != client || x.at.Before(from) || !x.at.Before(until) {
			continue
		}
		var e history.Event
		if err := json.Unmarshal(x.data, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}
