package check

import (
	"testing"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

func sale(id, ref, amount string, d int) books.Entry {
	return books.Entry{ID: id, Kind: books.Sale, Reference: ref, Amount: usd(amount), Date: day(d)}
}

func TestMatch(t *testing.T) {
	type entries = []books.Entry
	for name, c := range map[string]struct {
		expected, actual        entries
		matches, missing, extra int
	}{
		"same reference, any date":       {entries{sale("e", "7", "300", 1)}, entries{sale("a", "7", "300", 20)}, 1, 0, 0},
		"same reference, one cent off":   {entries{sale("e", "7", "300", 1)}, entries{sale("a", "7", "300.01", 1)}, 0, 1, 1},
		"no reference, close date":       {entries{sale("e", "7", "300", 1)}, entries{sale("a", "", "300", 4)}, 1, 0, 0},
		"no reference, distant date":     {entries{sale("e", "7", "300", 1)}, entries{sale("a", "", "300", 5)}, 0, 1, 1},
		"different references":           {entries{sale("e", "7", "300", 1)}, entries{sale("a", "8", "300", 1)}, 0, 1, 1},
		"two sales, one unlabelled line": {entries{sale("e1", "7", "300", 1), sale("e2", "8", "300", 1)}, entries{sale("a", "", "300", 1)}, 0, 2, 1},
		"one sale, two unlabelled lines": {entries{sale("e", "7", "300", 1)}, entries{sale("a1", "", "300", 1), sale("a2", "", "300", 1)}, 0, 1, 2},
		"a reference settles the other":  {entries{sale("e1", "7", "300", 1), sale("e2", "8", "300", 1)}, entries{sale("a1", "", "300", 1), sale("a2", "8", "300", 1)}, 2, 0, 0},
		"twin sales with references":     {entries{sale("e1", "7", "300", 1), sale("e2", "8", "300", 1)}, entries{sale("a1", "8", "300", 1), sale("a2", "7", "300", 1)}, 2, 0, 0},
	} {
		matches, missing, extra := match(c.expected, c.actual)
		if len(matches) != c.matches || len(missing) != c.missing || len(extra) != c.extra {
			t.Errorf("%s: got %d matches, %d missing, %d extra; want %d, %d, %d",
				name, len(matches), len(missing), len(extra), c.matches, c.missing, c.extra)
		}
	}
}

func TestMatchIgnoresKindMismatch(t *testing.T) {
	refund := sale("a", "7", "300", 1)
	refund.Kind = books.Refund
	if matches, _, _ := match([]books.Entry{sale("e", "7", "300", 1)}, []books.Entry{refund}); len(matches) != 0 {
		t.Error("a sale was matched to a refund")
	}
}

// Days are counted on the calendar, whatever the time of day.
func TestCloseDateIgnoresTheTime(t *testing.T) {
	for gap, want := range map[int]bool{-4: false, -3: true, 3: true, 4: false} {
		for _, shift := range []time.Duration{-11 * time.Hour, 11 * time.Hour} {
			e, a := sale("e", "7", "300", 10), sale("a", "", "300", 10+gap)
			a.Date = a.Date.Add(shift)
			if closeInDate(e, a) != want {
				t.Errorf("%d days and %s apart: got %v, want %v", gap, shift, !want, want)
			}
		}
	}
}

func TestRepeatedReferenceUsesTheClosestDate(t *testing.T) {
	good, late := sale("good", "7", "50", 2), sale("late", "7", "50", 25)
	for _, actual := range [][]books.Entry{{good, late}, {late, good}} {
		matches, _, extra := match([]books.Entry{sale("e", "7", "50", 2)}, actual)
		if len(matches) != 1 || matches[0].Actual.ID != "good" || len(extra) != 1 {
			t.Errorf("the entry on the right day should match, got %+v", matches)
		}
	}
	matches, missing, _ := match([]books.Entry{sale("e1", "7", "50", 2), sale("e2", "7", "50", 20)}, []books.Entry{sale("a", "7", "50", 20)})
	if len(matches) != 1 || len(missing) != 1 || missing[0].ID != "e1" {
		t.Errorf("the sale on day 2 should be missing, got %+v", missing)
	}
}
