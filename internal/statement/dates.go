// Package statement reads the bank statement that a person uploads.
package statement

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// layouts are the ways that banks write a date, after it is tidied up.
var layouts = []string{
	"2006/1/2", "20060102", "2/1/2006", "1/2/2006", "2/1/06", "1/2/06", "2 Jan 2006", "2 Jan 06", "2 January 2006", "Jan 2, 2006",
}

// date is one date as the file has it.
type date struct {
	line int
	text string
}

// days reads every date in the one way that fits them all.
func days(written []date) ([]time.Time, error) {
	var found []time.Time
	furthest := 0
next:
	for _, layout := range layouts {
		var all []time.Time
		for i, w := range written {
			text := w.text
			if strings.Contains(layout, "/") {
				text = strings.NewReplacer("-", "/", ".", "/").Replace(text)
			} else {
				text = strings.ReplaceAll(text, "-", " ")
			}
			d, err := time.Parse(layout, text)
			if err != nil {
				furthest = max(furthest, i)
				continue next
			}
			all = append(all, d)
		}
		if found != nil && !slices.Equal(found, all) {
			return nil, errors.New("the dates could be day first or month first, so use a file with dates like 2026-12-31")
		}
		found = all
	}
	if found == nil && len(written) > 0 {
		return nil, fmt.Errorf("line %d: the date %q cannot be read like the others", written[furthest].line, written[furthest].text)
	}
	return found, nil
}
