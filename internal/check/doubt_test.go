package check

import (
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// A fix that adds a sale is only safe when nothing in the books could already be it.
func TestDoubtMeansNoFix(t *testing.T) {
	fee := books.Entry{ID: "e/fee", Kind: books.Fee, Reference: "7", Amount: usd("-9"), Date: day(1)}
	one := []books.Entry{sale("e", "7", "300", 1), fee}
	for name, c := range map[string]struct{ expected, actual []books.Entry }{
		"mistyped invoice":         {one[:1], []books.Entry{sale("a", "70", "300", 1)}},
		"unlabelled, distant date": {one[:1], []books.Entry{sale("a", "", "300", 9)}},
		"unlabelled, after fees":   {one, []books.Entry{sale("a", "", "291", 1)}},
		"two partial entries":      {one[:1], []books.Entry{sale("a", "7", "30", 1), sale("b", "7", "290", 1)}},
		"twin of a duplicate": {
			[]books.Entry{sale("e1", "7", "300", 1), sale("e2", "8", "300", 20)},
			[]books.Entry{sale("a", "7", "300", 1), sale("b", "7", "300", 20)},
		},
	} {
		got := compare(c.expected, c.actual)
		if len(got) != 1 || got[0].Type != Unclear || got[0].Fix != nil {
			t.Errorf("%s: want one unclear exception without a fix, got %+v", name, got)
		}
	}
}

// An unexplained entry might already be the money, so nothing may be added.
func TestUnexplainedEntriesBlockFixes(t *testing.T) {
	dispute := func(id, ref, amount string) books.Entry {
		return books.Entry{ID: id, Kind: books.Dispute, Reference: ref, Amount: usd(amount), Date: day(1)}
	}
	fee := books.Entry{ID: "d/fee", Kind: books.Fee, Reference: "7", Amount: usd("-15"), Date: day(1)}
	for name, c := range map[string]struct{ expected, actual []books.Entry }{
		"split sale":           {[]books.Entry{sale("e", "7", "300", 1)}, []books.Entry{sale("a", "7", "30", 1), sale("b", "", "270", 1)}},
		"part of a sale":       {[]books.Entry{sale("e", "7", "300", 1)}, []books.Entry{sale("a", "", "30", 1)}},
		"dispute with its fee": {[]books.Entry{dispute("d", "7", "-300"), fee}, []books.Entry{dispute("a", "", "-315")}},
		"dispute entered as a refund": {
			[]books.Entry{dispute("d", "7", "-300")},
			[]books.Entry{{ID: "a", Kind: books.Refund, Reference: "7", Amount: usd("-300"), Date: day(1)}},
		},
		"beside an unclear pair": {
			[]books.Entry{sale("e1", "7", "200", 1), sale("e2", "8", "500", 1)},
			[]books.Entry{sale("a", "7", "210", 1), sale("b", "7", "490", 1)},
		},
	} {
		for _, e := range compare(c.expected, c.actual) {
			if e.Fix != nil {
				t.Errorf("%s: %s should not have a fix", name, e.ID)
			}
		}
	}
}

// Too much money in one place may be the sale that is missing in another.
func TestMissingSaleWaitsForOtherDoubts(t *testing.T) {
	stripe := []books.Entry{sale("e1", "7", "300", 1), sale("e2", "8", "500", 1)}
	for name, actual := range map[string][]books.Entry{
		"typed as the wrong invoice":  {sale("a", "7", "500", 1)},
		"two sales entered as one":    {sale("a", "7", "800", 1)},
		"two entries for one of them": {sale("a", "", "500", 10), sale("b", "", "500", 11)},
	} {
		for _, e := range compare(stripe, actual) {
			if e.Type == Missing && e.Fix != nil {
				t.Errorf("%s: %s should not have a fix yet", name, e.ID)
			}
		}
	}
}

func TestUnclearAndUnexpected(t *testing.T) {
	twins := []books.Entry{sale("e1", "7", "300", 1), sale("e2", "8", "300", 1)}
	got := compare(twins, []books.Entry{sale("a", "", "300", 1)})
	if len(got) != 1 || got[0].Type != Unclear || got[0].Fix != nil || len(got[0].Expected) != 2 {
		t.Errorf("two possible sales should be one unclear exception without a fix, got %+v", got)
	}
	got = compare(nil, []books.Entry{sale("a", "", "300", 1)})
	if len(got) != 1 || got[0].Type != Unexpected || got[0].Fix != nil {
		t.Errorf("a sale Stripe never saw should be unexpected without a fix, got %+v", got)
	}
}
