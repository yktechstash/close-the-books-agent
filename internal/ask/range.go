package ask

import (
	"slices"
	"time"
)

// span reads one time, or a range of two, that starts at a word. It is not ok
// when it has words, but they name no time that exists.
func (c calendar) span(words []string, i int) (span, bool) {
	d, n := readDate(words, i)
	first, isDate := span{words: n, ends: d.from != d.to}, n > 0
	if !isDate {
		var ok bool
		if first, ok = c.read(words, i); !ok {
			return span{}, false
		}
		next := i + first.words
		if at(words, next) == "of" { // the last week of November: the whole month is close enough
			next++
		}
		if d, n := readDate(words, next); n > 0 && (next > i+first.words || first.Until.Sub(first.From) < 26*time.Hour) { // Monday 7 December
			whole, ok := d.begun(c, c.now)
			return span{Period: whole, words: next - i + n}, ok
		}
	}
	ok := true
	next := i + first.words
	if at(words, next) == "up" {
		next++
	}
	if isTo(at(words, next)) {
		if w := at(words, next+1); w == "date" || w == "now" {
			words = append(slices.Clone(words[:next+1]), "today")
		}
		if at(words, next+1) == "the" {
			next++
		}
		if end, n := readDate(words, next+1); n > 0 {
			if isDate && d.year == 0 && end.year > 0 { // 1 November to 5 December 2025
				last, _ := end.in(c, end.year)
				first.Period, ok = d.begun(c, last.Until)
			} else if isDate {
				first.Period, ok = d.begun(c, c.now)
			}
			last, valid := end.after(c, first.From)
			// An end that is far off means that the range is back to front.
			return span{Period{From: first.From, Until: last.Until}, next + 1 + n - i, true}, ok && valid && !d.backwards(end) && last.Until.Before(c.day(63))
		}
		if end, isTime := c.read(words, next+1); isTime {
			if isDate {
				first.Period, ok = d.begun(c, c.now)
			}
			if isWeekday(at(words, next+1)) && !end.From.After(first.From) {
				end.Until = end.Until.AddDate(0, 0, 7) // Friday to Sunday
			}
			return span{Period{From: first.From, Until: end.Until}, next + 1 + end.words - i, true}, ok && first.From.Before(end.Until)
		}
	}
	if isDate {
		first.Period, ok = d.begun(c, c.now)
	}
	return first, ok
}

// backwards says that a range within one month ends before it starts.
func (d date) backwards(end date) bool {
	return d.month == end.month && d.year == 0 && end.year == 0 && end.to > 0 && end.to < d.from
}

// after is the first such date on or after a day.
func (d date) after(c calendar, day time.Time) (Period, bool) {
	if d.year > 0 {
		p, ok := d.in(c, d.year)
		return p, ok && !p.From.Before(day)
	}
	for year := day.Year(); year < day.Year()+9; year++ {
		if p, ok := d.in(c, year); ok && p.Until.After(day) {
			return p, true
		}
	}
	return Period{}, false
}
