package ask

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/history"
)

func TestTell(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, dubai)
	on := func(day int, e history.Event) history.Event {
		e.At = time.Date(2026, 12, day, 1, 0, 0, 0, dubai).UTC() // still the day before in UTC
		return e
	}
	past := []history.Event{
		on(10, history.Event{Kind: history.Checked, Difference: -20_000_000}),
		on(14, history.Event{Kind: history.Checked, Difference: -35_000_000}),
		on(14, history.Event{Kind: history.Found, Exception: "missing:fee_1", By: "agent"}),
		on(15, history.Event{Kind: history.Decided, Exception: "missing:fee_1", By: "Dana"}),
		on(15, history.Event{Kind: history.Checked, Difference: 0}),
		on(15, history.Event{Kind: history.Gone, Exception: "missing:fee_1", By: "agent"}),
	}
	tell := func(text string, past []history.Event) Answer {
		when, _, err := When(text, now)
		require.NoError(t, err)
		return Tell(Question{Only: Everything, Period: when}, Books{"Fable Print Shop", "USD", past}, now)
	}

	a := tell("last 15 days", past)
	require.Equal(t, "Fable Print Shop, 13 to 27 December 2026", a.Title)
	require.Equal(t, []string{
		"1 problem was found.", "1 problem went away.", "People made 1 decision.", "The books went from USD 20.00 off to USD 0.00 off.",
	}, a.Facts)
	require.Empty(t, a.Notes)
	require.Len(t, a.Lines, 3)

	a = tell("on 14 December", past)
	require.Equal(t, "Fable Print Shop, 14 December 2026", a.Title)
	require.Equal(t, []string{"1 problem was found.", "The books went from USD 20.00 off to USD 35.00 off."}, a.Facts)

	a = tell("last 2 months", past)
	require.Equal(t, "Fable Print Shop, 28 October to 27 December 2026", a.Title)
	require.Equal(t, []string{"The history starts on 10 December 2026, so anything before that is missing."}, a.Notes)

	a = tell("what happened", nil)
	require.Equal(t, []string{"Nothing like that happened."}, a.Facts)
	require.Equal(t, []string{"You named no time, so this covers the last 15 days.", "There is no history for this client yet."}, a.Notes)

	when, _, _ := When("ever", now)
	b := Books{"Fable Print Shop", "USD", past}
	require.Len(t, Tell(Question{Only: Decisions, Person: "dana", Period: when}, b, now).Lines, 1)
	require.Empty(t, Tell(Question{Only: Decisions, Person: "Omar", Period: when}, b, now).Lines)
	require.Len(t, Tell(Question{Only: Everything, Find: "fee_1", Period: when}, b, now).Facts, 3, "and nothing about the difference, which covers all records")
	require.Equal(t, "Fable Print Shop, 10 to 27 December 2026", Tell(Question{Period: when}, b, now).Title)
	require.Contains(t, Tell(Question{Guessed: true, Period: when}, b, now).Notes[0], "away")
}
