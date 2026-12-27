// Package ask answers questions about a client's books.
package ask

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Period is a stretch of days, up to but not including Until.
type Period struct {
	From, Until time.Time
	Said        bool // false when the question names no time, so that we chose one
}

const usual = 15 // days, when a question names no time

const (
	number = `(\d{1,3}|a|one|two|three|four|five|six|seven|eight|nine|ten|twelve|fifteen|thirty|sixty|ninety|couple of|few)`
)

var numbers = map[string]int{"a": 1, "one": 1, "two": 2, "couple of": 2, "three": 3, "few": 3, "four": 4, "five": 5, "six": 6,
	"seven": 7, "eight": 8, "nine": 9, "ten": 10, "twelve": 12, "fifteen": 15, "thirty": 30, "sixty": 60, "ninety": 90}

var (
	few    = regexp.MustCompile(`\b(?:last|past|previous|recent)\s+` + number + `\s+(day|week|month)s?\b`)
	ago    = regexp.MustCompile(`\bsince\s+` + number + `\s+(day|week|month)s?\s+ago\b`)
	past   = regexp.MustCompile(`\bpast\s+(day|week|month)\b`)
	named  = regexp.MustCompile(`\b(this|last|previous)\s+(week|month)\b`)
	single = regexp.MustCompile(`\b(today|yesterday)\b`)
	onDay  = regexp.MustCompile(`\b(?:on|this|last|since)\s+(mon|tues|wednes|thurs|fri|satur|sun)day\b`)
	always = regexp.MustCompile(`\b(ever|all time|so far|(?:since|from) the (?:beginning|start))\b`)
)

// When reads the time that a question is about, and returns the rest of the
// text. Weeks start on Monday. Days begin and end where the client is, which now
// says. Code does this, because small models are bad at dates.
func When(text string, now time.Time) (Period, string) {
	text = strings.ToLower(text)
	y, m, d := now.Date()
	day := func(add int) time.Time { return time.Date(y, m, d+add, 0, 0, 0, 0, now.Location()) }
	tomorrow := day(1)
	back := func(count, unit string) time.Time {
		n, ok := numbers[count]
		if !ok {
			n, _ = strconv.Atoi(count)
		}
		switch unit {
		case "day":
			return day(-n)
		case "week":
			return day(-7 * n)
		}
		return time.Date(y, m-time.Month(n), d, 0, 0, 0, 0, now.Location())
	}
	for _, form := range []*regexp.Regexp{few, ago} {
		if f := form.FindStringSubmatch(text); f != nil {
			return Period{back(f[1], f[2]), tomorrow, true}, without(text, form)
		}
	}
	if f := past.FindStringSubmatch(text); f != nil {
		return Period{back("one", f[1]), tomorrow, true}, without(text, past)
	}
	if f := single.FindStringSubmatch(text); f != nil {
		if f[1] == "today" {
			return Period{day(0), tomorrow, true}, without(text, single)
		}
		return Period{day(-1), day(0), true}, without(text, single)
	}
	if f := named.FindStringSubmatch(text); f != nil {
		ago := 1
		if f[1] == "this" {
			ago = 0
		}
		if f[2] == "month" {
			first := time.Date(y, m-time.Month(ago), 1, 0, 0, 0, 0, now.Location())
			return Period{first, first.AddDate(0, 1, 0), true}, without(text, named)
		}
		monday := day(-(int(now.Weekday())+6)%7 - 7*ago)
		return Period{monday, monday.AddDate(0, 0, 7), true}, without(text, named)
	}
	if f := onDay.FindStringSubmatch(text); f != nil { // the last one before today
		then := day(-1)
		for !strings.HasPrefix(strings.ToLower(then.Weekday().String()), f[1]) {
			then = then.AddDate(0, 0, -1)
		}
		if strings.HasPrefix(f[0], "since") {
			return Period{then, tomorrow, true}, without(text, onDay)
		}
		return Period{then, then.AddDate(0, 0, 1), true}, without(text, onDay)
	}
	if always.MatchString(text) {
		return Period{Until: tomorrow, Said: true}, without(text, always)
	}
	return Period{day(-usual), tomorrow, false}, text
}

func without(text string, form *regexp.Regexp) string { return form.ReplaceAllString(text, " ") }
