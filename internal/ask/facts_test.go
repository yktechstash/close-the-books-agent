package ask

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

func TestFacts(t *testing.T) {
	at := func(hour int, kind history.Kind, id string, records ...string) history.Event {
		e := history.Event{At: time.Date(2026, 12, 14, hour, 0, 0, 0, time.UTC), Kind: kind, Exception: id}
		for _, r := range records {
			e.Expected = append(e.Expected, books.Entry{ID: r})
		}
		return e
	}
	found, gone, checked, over := history.Found, history.Gone, history.Checked, history.StartedOver
	for name, c := range map[string]struct {
		past []history.Event
		want []string
	}{
		"nothing": {nil, nil},
		"fixed":   {[]history.Event{at(1, found, "a@1"), at(1, found, "b@1"), at(2, gone, "a@1")}, []string{"2 problems were found.", "1 problem went away."}},
		"a new amount": {[]history.Event{at(1, found, "a@1"), at(2, gone, "a@1"), at(2, found, "a@2")},
			[]string{"1 problem was found.", "1 problem changed, and is still there."}},
		"another type": {[]history.Event{at(1, found, "missing:x@1", "x"), at(2, gone, "missing:x@1", "x"), at(2, found, "after_fees:y@1", "y", "x")},
			[]string{"1 problem was found.", "1 problem changed, and is still there."}},
		"back again": {[]history.Event{at(1, found, "a@1"), at(2, gone, "a@1"), at(3, found, "a@1")},
			[]string{"1 problem was found.", "1 problem came back.", "1 problem went away."}},
		"started over": {[]history.Event{at(1, found, "a@1"), at(1, found, "b@1"), at(2, over, ""), at(3, checked, ""), at(3, found, "a@1")},
			[]string{"2 problems were found.", "1 problem went away.", "The month end was started over once."}},
		"decided twice": {[]history.Event{at(1, history.Decided, "a@1"), at(2, history.Decided, "a@1")}, []string{"People made 2 decisions about problems."}},
	} {
		require.Equal(t, c.want, facts(settle(c.past)), name)
	}
}

func TestDifference(t *testing.T) {
	december := time.Date(2026, 12, 1, 0, 0, 0, 0, dubai)
	check := func(off money.Micros, open int) history.Event {
		return history.Event{Kind: history.Checked, Month: december, Difference: off, Open: open}
	}
	low, high, right := check(-15_000_000, 2), check(15_000_000, 1), check(0, 0)
	over := history.Event{Kind: history.StartedOver, Month: december}
	november := right
	november.Month = december.AddDate(0, -1, 0)
	type events = []history.Event
	for want, c := range map[string][2]events{
		"went from USD 15.00 too low to USD 15.00 too high, with 1 still to decide.": {{right, low}, {high}},
		"went from USD 15.00 too high to USD 0.00 off, with 0 still to decide.":      {nil, {high, low, right}},
		"are USD 15.00 too low, with 2 still to decide.":                             {{low}, {right, low}},
		"went from USD 15.00 too low to USD 15.00 too high, with 1 still to decide":  {{right}, {over, low, high}},
	} {
		got := difference(c[0], c[1], "USD")
		require.Len(t, got, 1)
		require.Contains(t, got[0], "The books for December 2026 "+want)
	}
	require.Len(t, difference(nil, events{november, low}, "USD"), 2, "each month by itself")
	require.Empty(t, difference(events{low}, events{over}, "USD"), "nobody checked since")
}

func TestMentions(t *testing.T) {
	e := history.Event{
		Exception: "wrong_amount:pay_1@5f0c21ab", Title: "Wrong amount: invoice 1040", Effect: -1_015_000_000, Note: "Dana checked INV-7.",
		Expected: []books.Entry{{ID: "x1", Reference: "1040", Amount: 20_500_000}}, Actual: []books.Entry{{ID: "qb_12"}},
	}
	for _, find := range []string{"", "1040", "pay_1", "PAY_1", "1,015.00", "1015", "20.50", "qb_12", "inv-7"} {
		require.True(t, mentions(e, find), find)
	}
	for _, find := range []string{"104", "pay_12", "15.00", "12"} {
		require.False(t, mentions(e, find), find)
	}
}
