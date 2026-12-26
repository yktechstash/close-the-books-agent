package check

import (
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

func compare(expected, actual []books.Entry) []Exception {
	return classify(match(expected, actual))
}

// The worked example: the books are 350.00 off, and a third mistake never shows in the total.
func TestWorkedExample(t *testing.T) {
	expected := Expected(november())
	var actual []books.Entry
	for _, e := range expected {
		e.ID = "qb/" + e.ID
		switch e.ID {
		case "qb/ch_2":
			actual = append(actual, e)
			e.ID += "/again"
		case "qb/ch_3":
			e.Amount = usd("388.10")
		case "qb/ch_3/fee", "qb/re_1":
			continue
		}
		actual = append(actual, e)
	}
	want := map[string]string{
		"duplicate:qb/ch_2/again": "300.00", "after_fees:qb/ch_3": "0.00", "missing:re_1": "50.00",
	}
	got := compare(expected, actual)
	for _, e := range got {
		if want[e.Problem()] != e.Effect.String() {
			t.Errorf("%s has effect %s, want %q", e.ID, e.Effect, want[e.Problem()])
		}
	}
	for _, e := range got {
		actual = e.Fix.Apply(actual)
	}
	if left := compare(expected, actual); len(left) != 0 {
		t.Errorf("the fixes should repair the books, but left %+v", left)
	}
	if len(got) != len(want) {
		t.Errorf("got %d exceptions, want %d", len(got), len(want))
	}
}
