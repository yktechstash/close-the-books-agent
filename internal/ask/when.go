package ask

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

const usual = 15 // days, when a question names no time

// leads are words before a time that say nothing without it.
var leads = strings.Fields("in on over during for between since from after until till through before")

// unread is a time that is not supported. Ignoring it would answer for other days.
var unread = regexp.MustCompile(`(?i)(^|\s)(` + strings.Join([]string{
	`(in|during|for|of|since|from|until) 202\d`,
	`(on|since|until|before|after|by) (the )?\d+(st|nd|rd|th)`,
	`(in|on|at|for|over|from|since|until|before|after|by|to) (the )?(\d{1,2}/\d{1,2}(/\d+)?|christmas|easter|present|end of|weekend)`,
	`(this|last|past|next) (quarter|night|morning|evening|fortnight|weekend)`,
	`(last|past) (\S+ )?(hours?|quarters|weekends|fortnights)`,
	`q[1-4]`, `ago`,
}, "|") + `)([\s.,;?!]|$)`)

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
	if s.words == 0 && unread.MatchString(text) {
		return Period{}, "", fmt.Errorf("%w: it names a time in a way that cannot be read here", ErrUnclear)
	}
	if s.words == 0 {
		all := slices.ContainsFunc(words, func(w string) bool { return plain(w) == "ever" })
		if all {
			return Period{Until: c.day(1), Said: true}, text, nil
		}
		return Period{From: c.day(1 - usual), Until: c.day(1)}, text, nil
	}
	b, partly := before(words, i), strings.Fields("start beginning middle end week")
	if b == "of" && (slices.Contains(partly, at(words, i-2)) || slices.Contains(partly, at(words, i-3))) {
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
	if again := at(words, i-1) == "over" && regexp.MustCompile("^(start|beg)").MatchString(at(words, i-2)); !again && slices.Contains(leads, at(words, i-1)) {
		i, s.words = i-1, s.words+1
	}
	half := (b == "from" || b == "between") && !s.ends && isTo(at(words, i+s.words)) // from 1 December to some day
	words = slices.Delete(words, i, i+s.words)
	if _, more, _ := c.first(words); more.words > 0 || half || unread.MatchString(strings.Join(words, " ")) {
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
