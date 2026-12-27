package ask

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

func TestFacts(t *testing.T) {
	found := func(id string) history.Event { return history.Event{Kind: history.Found, Exception: id} }
	require.Equal(t, []string{
		"2 problems were found.", "1 problem went away.", "People made 2 decisions.", "The month end was started over once.",
	}, facts([]history.Event{
		found("a"), found("b"), {Kind: history.StartedOver}, found("a"),
		{Kind: history.Decided, Exception: "a"}, {Kind: history.Decided, Exception: "a"}, {Kind: history.Gone, Exception: "a"},
	}), "the same problem counts once, but every decision counts")
	require.Empty(t, facts(nil))
}

func TestDifference(t *testing.T) {
	check := func(off money.Micros) history.Event { return history.Event{Kind: history.Checked, Difference: off} }
	one, two := []history.Event{check(-674_960_000)}, []history.Event{check(0), check(15_000_000)}
	require.Equal(t, []string{"The books went from USD 674.96 off to USD 15.00 off."}, difference(one, two, "USD"))
	require.Equal(t, []string{"The books went from USD 0.00 off to USD 15.00 off."}, difference(nil, two, "USD"))
	require.Equal(t, []string{"The books stayed USD 674.96 off."}, difference(nil, one, "USD"))
	require.Empty(t, difference(one, nil, "USD"), "nobody checked")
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
