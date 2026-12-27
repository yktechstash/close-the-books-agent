package ask

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// date is a day or a month as someone writes it, perhaps without its year.
type date struct {
	year  int // 0 when it is not given
	month time.Month
	from  int // the first day, or 0 for the whole month
	to    int // the last day
}

// in is the date in a year, or false when that year has no such day.
func (d date) in(c calendar, year int) (Period, bool) {
	if d.from == 0 {
		return Period{From: c.date(year, d.month, 1), Until: c.date(year, d.month+1, 1)}, true
	}
	last := time.Date(year, d.month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return Period{From: c.date(year, d.month, d.from), Until: c.date(year, d.month, d.to+1)}, d.from <= d.to && d.to <= last
}

// begun is the last such date that began before a moment.
func (d date) begun(c calendar, before time.Time) (Period, bool) {
	if d.year > 0 {
		return d.in(c, d.year)
	}
	for year := before.Year(); year > before.Year()-9; year-- { // 9, because 29 February can be 8 years ago
		if p, ok := d.in(c, year); ok && p.From.Before(before) {
			return p, true
		}
	}
	return Period{}, false
}

// readDate finds a date that starts at a word, and says how many words it takes.
func readDate(words []string, i int) (d date, n int) {
	if day, err := time.Parse(time.DateOnly, at(words, i)); err == nil {
		return date{day.Year(), day.Month(), day.Day(), day.Day()}, 1
	}
	if d.from, d.to = days(at(words, i)); d.from > 0 && !isRecord(at(words, i-1)) { // 5 December, 1-10 December, 1 to 10 December
		n = 1
		if last, more := lastDay(words, i+1); last > 0 {
			d.to, n = last, 1+more
		}
		if at(words, i+n) == "of" {
			n++
		}
		d.month = monthOf(at(words, i+n))
		n++
		if d.month == time.May && slices.Contains([]string{"be", "have", "not", "need", "also"}, at(words, i+n)) {
			return date{}, 0 // invoice 12 may be wrong
		}
	} else if d.month = monthOf(at(words, i)); d.month > 0 { // December, December 5, December 1-10
		n = 1
		if d.from, d.to = days(at(words, i+1)); d.from > 0 {
			n = 2
			if last, more := lastDay(words, i+2); last > 0 && monthOf(at(words, i+2+more)) == 0 {
				d.to, n = last, 2+more
			}
		}
	}
	if d.month == 0 {
		return date{}, 0
	}
	if year, err := strconv.Atoi(at(words, i+n)); err == nil && year >= 1900 && year < 2100 {
		d.year = year
		n++
	}
	if d.year == 0 && !isMonth(words, i, n) {
		return date{}, 0 // may I, we march on, did June approve it
	}
	return d, n
}

// lastDay reads the end of a range of days, such as "to the 10th".
func lastDay(words []string, i int) (day, n int) {
	if !isTo(at(words, i)) {
		return 0, 0
	}
	n = 2
	if at(words, i+1) == "the" {
		n = 3
	}
	_, day = days(at(words, i+n-1))
	return day, n
}

// isRecord says whether the number after a word is no day, as in invoice 12.
func isRecord(word string) bool {
	return slices.Contains([]string{"invoice", "invoices", "bill", "bills", "inv", "po", "number", "no"}, word)
}

// isMonth says whether a month is meant, because some are also a verb or a name.
func isMonth(words []string, i, n int) bool {
	before, after := at(words, i-1), at(words, i+n)
	switch at(words, i) {
	case "may":
		said := strings.Fields("in on since from between during after before until till for of last this the")
		return slices.Contains(said, before) || n == 1 && strings.HasSuffix(after, "s") ||
			isTo(before) && monthOf(at(words, i-2)) > 0 ||
			isTo(after) && monthOf(at(words, i+n+1)) > 0
	case "march":
		return !slices.Contains(strings.Fields("to will we they must should"), before)
	case "jan", "april", "june", "august":
		return n > 1 || !slices.Contains(strings.Fields("did has had does was is"), before) && !strings.HasSuffix(after, "ed")
	}
	return true
}

// days reads 5, 5th or 1-10.
func days(word string) (from, to int) {
	first, last, isRange := strings.Cut(strings.ReplaceAll(word, "–", "-"), "-")
	if from = dayOf(first); !isRange {
		return from, from
	}
	if to = dayOf(last); to == 0 {
		return 0, 0
	}
	return from, to
}

func dayOf(word string) int {
	for _, end := range []string{"st", "nd", "rd", "th"} {
		word = strings.TrimSuffix(word, end)
	}
	if n, err := strconv.Atoi(word); err == nil && n >= 1 && n <= 31 {
		return n
	}
	return 0
}

func monthOf(word string) time.Month {
	for m := time.January; m <= time.December; m++ {
		name := strings.ToLower(m.String())
		if word == name || word == name[:3] || word == "sept" && m == time.September {
			return m
		}
	}
	return 0
}

func isTo(word string) bool {
	return slices.Contains([]string{"to", "until", "till", "through", "and", "-", "–"}, word)
}
