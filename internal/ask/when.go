package ask

import (
	"slices"
	"strings"
	"time"
)

const usual = 15 // days, when a question names no time

// leads are words before a time that say nothing without it.
var leads = strings.Fields("in on over during for between since from after until till before")

// When reads the time that a question is about, and returns the words around
// it. Weeks start on Monday. Days begin and end where the client is, which now
// says. Code does this, because small models are bad at dates.
func When(text string, now time.Time) (Period, string) {
	words := strings.Fields(text)
	c := calendar{now}
	for i := range words {
		s, ok := c.span(words, i)
		if _, n := readDate(words, i); !ok && n > 0 {
			break // a date that does not exist is not guessed at
		}
		if !ok {
			continue
		}
		switch b := before(words, i); {
		case s.ends:
		case b == "since", b == "after": // but fixes from last month are only of that month
			s.Until = c.day(1)
		case b == "until", b == "till":
			s.From = time.Time{}
		case b == "before":
			s.From, s.Until = time.Time{}, s.From
		}
		if at(words, i-1) == "the" {
			i, s.words = i-1, s.words+1
		}
		if slices.Contains(leads, at(words, i-1)) {
			i, s.words = i-1, s.words+1
		}
		s.Said = true
		return s.Period, strings.Join(slices.Delete(words, i, i+s.words), " ")
	}
	return Period{From: c.day(1 - usual), Until: c.day(1)}, strings.Join(words, " ")
}

// before is the word before another, but for "the".
func before(words []string, i int) string {
	if i > 0 && plain(words[i-1]) == "the" {
		i--
	}
	return at(words, i-1)
}
