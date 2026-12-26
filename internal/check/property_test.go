package check

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

// Whatever the books say, the exceptions must explain the whole difference.
func TestEffectsExplainTheDifference(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	side := func(prefix string) []books.Entry {
		var out []books.Entry
		for i := range r.IntN(8) {
			ref := []string{"", "7", "8"}[r.IntN(3)]
			e := sale(fmt.Sprint(prefix, i), ref, fmt.Sprint(100*(1+r.IntN(2))), 1+r.IntN(8))
			switch r.IntN(4) {
			case 0:
				e.Kind, e.Amount = books.Refund, -e.Amount
			case 1:
				fee := books.Entry{ID: feeID(e), Kind: books.Fee, Reference: ref, Amount: usd("-3"), Date: e.Date}
				out = append(out, fee)
			case 2:
				e.Amount -= usd("3") // entered after fees
			}
			out = append(out, e)
		}
		return out
	}
	for range 5000 {
		expected, actual := side("e"), side("a")
		sum := usd("0")
		exceptions := compare(expected, actual)
		for _, e := range exceptions {
			sum += e.Effect
		}
		if want := total(actual) - total(expected); sum != want {
			t.Fatalf("effects come to %s, want %s\nexpected %v\nactual %v", sum, want, expected, actual)
		}

		reversed := slices.Clone(actual)
		slices.Reverse(reversed)
		if again := compare(expected, reversed); !reflect.DeepEqual(again, exceptions) {
			t.Fatalf("input order changed the result\n%+v\n%+v", exceptions, again)
		}
		// Approving every fix, round after round, must reach a point with none left.
		for round := 0; slices.ContainsFunc(exceptions, hasFix); round++ {
			if round == 5 {
				t.Fatalf("fixes keep leading to more fixes: %+v", exceptions)
			}
			for _, e := range filterFixes(exceptions) {
				actual = e.Fix.Apply(actual)
			}
			exceptions = compare(expected, actual)
		}
	}
}

func hasFix(e Exception) bool { return e.Fix != nil }

func filterFixes(in []Exception) []Exception {
	return slices.DeleteFunc(slices.Clone(in), func(e Exception) bool { return !hasFix(e) })
}
