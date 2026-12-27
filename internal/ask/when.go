package ask

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const usual = 15 // days, when a question names no time

// leads are words before a time that say nothing without it.
var leads = strings.Fields("in on over during for between since from after until till through before")

// ErrUnclear means that a question has to be asked in another way.
var ErrUnclear = errors.New("the question is not clear")

// When reads the time that a question is about, and returns the words around
// it. Weeks start on Monday. Days begin and end where the client is, which now
// says. Code does this, because small models are bad at dates.
//
// It does not guess: a date that does not exist, or a time that it could only
// read in part, is an ErrUnclear.
func When(text string, now time.Time) (Period, string, error) {
	words := strings.Fields(text)
	c := calendar{now}
	i, s, ok := c.first(words)
	if s.words == 0 {
		all := slices.ContainsFunc(words, func(w string) bool { return plain(w) == "ever" })
		if all {
			return Period{Until: c.day(1), Said: true}, text, nil
		}
		return Period{From: c.day(1 - usual), Until: c.day(1)}, text, nil
	}
	b := before(words, i)
	if of := strings.Fields("start beginning middle end week"); b == "of" && slices.Contains(of, at(words, slices.Index(words[:i], "of")-1)) {
		return Period{}, "", fmt.Errorf("%w: use dates instead of the start or end of a time", ErrUnclear)
	}
	switch {
	case s.ends:
	case b == "since", b == "after": // but fixes from last month are only of that month
		s.Until = c.day(1)
	case b == "until", b == "till", b == "through", b == "to" && slices.Contains(words[:i], "up"):
		s.From = time.Time{}
	case b == "before":
		s.From, s.Until = time.Time{}, s.From
	}
	if !ok || !s.From.Before(s.Until) {
		return Period{}, "", fmt.Errorf("%w: that time does not work", ErrUnclear)
	}
	if at(words, i-1) == "the" {
		i, s.words = i-1, s.words+1
	}
	if slices.Contains(leads, at(words, i-1)) {
		i, s.words = i-1, s.words+1
	}
	words = slices.Delete(words, i, i+s.words)
	if _, more, _ := c.first(words); more.words > 0 {
		return Period{}, "", fmt.Errorf("%w: it seems to name more than one time", ErrUnclear)
	}
	s.Said = true
	return s.Period, strings.Join(words, " "), nil
}

// first finds the first time in some words. It has no words when there is none.
func (c calendar) first(words []string) (int, span, bool) {
	for i := range words {
		if s, ok := c.span(words, i); s.words > 0 {
			return i, s, ok
		}
	}
	return 0, span{}, false
}

// before is the word before another, but for "the".
func before(words []string, i int) string {
	if i > 0 && plain(words[i-1]) == "the" {
		i--
	}
	return at(words, i-1)
}
