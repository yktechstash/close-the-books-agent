// Package ask answers questions about a client's books.
package ask

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Period is a stretch of days, up to but not including Until.
type Period struct {
	From, Until time.Time
	Said        bool // false when the question names no time, so that we chose one
}

// span is a time that some words name.
type span struct {
	Period
	words int
	ends  bool // it says itself where it ends, as in 1 to 10 December
}

// calendar knows what day it is where the client is.
type calendar struct{ now time.Time }

func (c calendar) date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, c.now.Location())
}

// day is a number of days from today.
func (c calendar) day(add int) time.Time {
	y, m, d := c.now.Date()
	return c.date(y, m, d+add)
}

// ago is a number of days, weeks, months or years back.
func (c calendar) ago(n int, unit string) time.Time {
	switch unit {
	case "day":
		return c.day(-n)
	case "week":
		return c.day(-7 * n)
	}
	if unit == "year" {
		n *= 12
	}
	y, m, d := c.now.Date()
	last := c.date(y, m-time.Month(n)+1, 0).Day() // a shorter month has no 31st
	return c.date(y, m-time.Month(n), min(d, last))
}

// whole is this day, week, month or year, or an earlier one.
func (c calendar) whole(back int, unit string) Period {
	y, m, _ := c.now.Date()
	switch unit {
	case "year":
		return Period{From: c.date(y-back, 1, 1), Until: c.date(y-back+1, 1, 1)}
	case "day":
		return Period{From: c.day(-back), Until: c.day(1 - back)}
	case "week":
		monday := -(int(c.now.Weekday())+6)%7 - 7*back
		return Period{From: c.day(monday), Until: c.day(monday + 7)}
	}
	return Period{From: c.date(y, m-time.Month(back), 1), Until: c.date(y, m-time.Month(back)+1, 1)}
}

// read finds a time that starts at a word.
func (c calendar) read(words []string, i int) (span, bool) {
	first, second, third := at(words, i), at(words, i+1), at(words, i+2)
	last := first == "last" || first == "past" || first == "previous"
	switch {
	case first == "today":
		return span{Period: c.whole(0, "day"), words: 1}, true
	case first == "yesterday":
		return span{Period: c.whole(1, "day"), words: 1}, true
	case first == "day" && second == "before" && third == "yesterday":
		return span{Period: c.whole(2, "day"), words: 3}, true
	case first == "past" && isUnit(second): // the past week is the last 7 days, but last week is a calendar week
		return span{Period: Period{From: c.ago(1, second).AddDate(0, 0, 1), Until: c.day(1)}, words: 2}, true
	case last && isUnit(second):
		return span{Period: c.whole(1, second), words: 2}, true
	case first == "this" && isUnit(second):
		return span{Period: c.whole(0, second), words: 2}, true
	}
	if second == "couple" && third == "of" {
		s, ok := c.read(append([]string{"last", "2"}, words[min(i+3, len(words)):]...), 0)
		s.words++
		return s, ok && last
	}
	unit := singular(third)
	if n := count(second); last && n > 0 && isUnit(unit) { // counting today
		return span{Period: Period{From: c.ago(n, unit).AddDate(0, 0, 1), Until: c.day(1)}, words: 3}, true
	}
	unit = singular(second)
	if n := count(first); n > 0 && isUnit(unit) && third == "ago" {
		from := c.ago(n, unit)
		return span{Period: Period{From: from, Until: from.AddDate(0, 0, 1)}, words: 3}, true
	}
	n := 1
	if last || first == "this" {
		first, n = second, 2
	}
	for back := 1; back <= 7; back++ { // the last one before today
		if from := c.day(-back); strings.ToLower(from.Weekday().String()) == first {
			return span{Period: Period{From: from, Until: from.AddDate(0, 0, 1)}, words: n}, true
		}
	}
	return span{}, false
}

func isWeekday(word string) bool {
	return slices.Contains(strings.Fields("monday tuesday wednesday thursday friday saturday sunday"), word)
}

func isUnit(word string) bool {
	return word == "day" || word == "week" || word == "month" || word == "year"
}

var numbers = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen")

// count reads a number of days, weeks or months, or returns 0.
func count(word string) int {
	if n, err := strconv.Atoi(word); err == nil && n < 1000 {
		return n
	}
	switch word {
	case "a", "an":
		return 1
	case "couple":
		return 2
	case "few":
		return 3
	case "thirty":
		return 30
	}
	return max(slices.Index(numbers, word), 0)
}

// at is a word without capitals and punctuation, or empty past either end.
func at(words []string, i int) string {
	if i < 0 || i >= len(words) {
		return ""
	}
	return plain(words[i])
}

func plain(word string) string {
	word = strings.Trim(strings.ToLower(word), `.,;:?!"'()`)
	return strings.TrimSuffix(strings.TrimSuffix(word, "'s"), "’s") // yesterday's payments
}

// singular returns the unit in a word such as days, which people also type as ddays or dayss.
func singular(word string) string {
	unit := strings.TrimRight(word, "s")
	if strings.Trim(unit, "day") == "" && strings.Contains(unit, "ay") {
		return "day"
	}
	return unit
}
