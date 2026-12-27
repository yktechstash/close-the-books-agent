// Package ledger holds the books being checked and applies approved fixes to them.
package ledger

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
)

var (
	// ErrChanged means the books changed after the fix was approved, so it was not applied.
	ErrChanged = errors.New("the books changed after this fix was approved")
	// ErrNoClient means the ledger holds no books for the client.
	ErrNoClient = errors.New("no books for this client")
)

// Memory keeps the sample firm's books in memory.
type Memory struct {
	mu      sync.Mutex
	months  map[string]books.Month
	applied map[string]bool
	past    []line
}

// NewMemory returns a ledger that holds the given months, one for each client.
func NewMemory(months ...books.Month) *Memory {
	l := &Memory{months: map[string]books.Month{}, applied: map[string]bool{}}
	for _, m := range months {
		l.months[m.Client] = m
	}
	return l
}

// Put stores a client's month, replacing what was there.
func (l *Memory) Put(_ context.Context, m books.Month) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.months[m.Client] = m
	return nil
}

// Change replaces a client's month with what change makes of it.
func (l *Memory) Change(_ context.Context, client string, change func(books.Month) books.Month) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	m, ok := l.months[client]
	if !ok {
		return fmt.Errorf("%w: %q", ErrNoClient, client)
	}
	m.Entries = slices.Clone(m.Entries)
	l.months[client] = change(m)
	return nil
}

// Load returns a client's month as it is now.
func (l *Memory) Load(_ context.Context, client string) (books.Month, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	m, ok := l.months[client]
	if !ok {
		return books.Month{}, fmt.Errorf("%w: %q", ErrNoClient, client)
	}
	m.Entries = slices.Clone(m.Entries)
	return m, nil
}

// Apply makes an approved fix once. Repeating a key does nothing, so a retry is
// safe. It refuses if the exception is no longer the one that was approved.
func (l *Memory) Apply(_ context.Context, client, key, exceptionID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	m, ok := l.months[client]
	if !ok {
		return fmt.Errorf("%w: %q", ErrNoClient, client)
	}
	if l.applied[key] {
		return nil
	}
	m, err := fix(m, exceptionID)
	if err != nil {
		return err
	}
	l.months[client] = m
	l.applied[key] = true
	return nil
}

// fix returns the month with one approved fix made. It checks the books again
// first, and refuses unless the same exception is still there.
func fix(m books.Month, exceptionID string) (books.Month, error) {
	r, err := check.Run(m)
	if err != nil { // the books passed this check before, so someone has changed them
		return m, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	i := slices.IndexFunc(r.Exceptions, func(e check.Exception) bool { return e.ID == exceptionID })
	if i < 0 || r.Exceptions[i].Fix == nil {
		return m, fmt.Errorf("%w: %s", ErrChanged, exceptionID)
	}
	m.Entries = r.Exceptions[i].Fix.Apply(m.Entries)
	return m, nil
}

// Edit changes a client's entries directly, as a person working in the books would.
func (l *Memory) Edit(client string, change func([]books.Entry) []books.Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	m := l.months[client]
	m.Entries = change(slices.Clone(m.Entries))
	l.months[client] = m
}
