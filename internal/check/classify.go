package check

import (
	"slices"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// classify turns everything that did not match into exceptions. Each entry ends
// up in exactly one, so together their effects explain the whole difference.
func classify(matches []Match, missing, extra []books.Entry) []Exception {
	var out []Exception
	allMissing := missing
	report := func(t Type, expected, actual []books.Entry, fix *Fix) {
		out = append(out, newException(t, expected, actual, total(actual)-total(expected), fix))
	}
	take := func(ok func(books.Entry) bool) []books.Entry {
		found := filter(missing, ok)
		missing = slices.DeleteFunc(slices.Clone(missing), ok)
		return found
	}

	for len(extra) > 0 {
		a := extra[0]
		extra = extra[1:]
		one := []books.Entry{a}
		sharesReference := func(e books.Entry) bool { return sameReference(e, a) }
		same := filter(missing, sharesReference)

		// One record on each side with this reference leaves no doubt which is which.
		if len(same) == 1 && !slices.ContainsFunc(extra, sharesReference) {
			t, sale := WrongAmount, same[0]
			if net, ok := afterFee(sale, missing); ok && a.Amount == net {
				t = AfterFees
			}
			expected := take(func(e books.Entry) bool { return e.ID == sale.ID || (t == AfterFees && e.ID == feeID(sale)) })
			report(t, expected, one, &Fix{Remove: one, Add: expected})
			continue
		}
		twin := func(e books.Entry) bool { return couldBe(e, a, missing) }
		if !slices.ContainsFunc(missing, twin) && matched(matches, a) {
			report(Duplicate, nil, one, &Fix{Remove: one})
			continue
		}

		// Gather every record that could be confused with this one. Adding any of
		// them to the books could record the same money twice.
		group, candidates := one, []books.Entry(nil)
		for grew := true; grew; {
			found := take(func(e books.Entry) bool {
				return slices.ContainsFunc(group, func(g books.Entry) bool { return couldBe(e, g, missing) })
			})
			rival := func(g books.Entry) bool {
				return slices.ContainsFunc(found, func(e books.Entry) bool { return couldBe(e, g, missing) })
			}
			joined := filter(extra, rival)
			extra = slices.DeleteFunc(slices.Clone(extra), rival)
			fees := take(func(f books.Entry) bool {
				return slices.ContainsFunc(found, func(e books.Entry) bool { return f.ID == feeID(e) })
			})
			candidates = slices.Concat(candidates, found, fees)
			group = slices.Concat(group, joined)
			grew = len(joined) > 0
		}
		if len(candidates) == 0 {
			report(Unexpected, nil, one, nil)
			continue
		}
		report(Unclear, candidates, group, nil)
	}
	for _, e := range missing {
		one := []books.Entry{e}
		report(Missing, one, nil, &Fix{Add: one})
	}
	return withoutUnsafeFixes(out, allMissing)
}

// withoutUnsafeFixes withdraws every fix that adds money the books might already
// hold. Unexplained money could be anything missing of the same sign, or include
// a fee. An entry with the wrong amount could be another missing record.
func withoutUnsafeFixes(exceptions []Exception, missing []books.Entry) []Exception {
	unsafe := func(add books.Entry, own int) bool {
		for i, e := range exceptions {
			for _, a := range e.Actual {
				switch {
				case i == own || e.Type == Duplicate:
				case couldBe(add, a, missing):
					return true
				case unexplained(e, a) && (add.Kind == books.Fee || (add.Amount > 0) == (a.Amount > 0)):
					return true
				}
			}
		}
		return false
	}
	for i, e := range exceptions {
		if e.Fix != nil && slices.ContainsFunc(e.Fix.Add, func(add books.Entry) bool { return unsafe(add, i) }) {
			exceptions[i].Fix = nil
		}
	}
	return exceptions
}

// unexplained reports whether a holds money that nothing in its exception accounts for.
func unexplained(e Exception, a books.Entry) bool {
	if e.Type == WrongAmount {
		return (a.Amount > 0) == (e.Effect > 0) // too much money, not too little
	}
	alike := func(x books.Entry) bool { return x.Kind == a.Kind && x.Amount == a.Amount }
	return e.Type != AfterFees && len(filter(e.Expected, alike)) < len(filter(e.Actual, alike))
}

// couldBe reports whether an entry might be a badly recorded version of e.
func couldBe(e, a books.Entry, missing []books.Entry) bool {
	net, ok := afterFee(e, missing)
	return e.Kind == a.Kind && (e.Amount == a.Amount || (ok && net == a.Amount) || sameReference(e, a))
}

// afterFee returns a sale less its fee, when the fee is missing from the books too.
func afterFee(sale books.Entry, missing []books.Entry) (money.Micros, bool) {
	i := slices.IndexFunc(missing, hasID(feeID(sale)))
	if i < 0 || sale.Kind != books.Sale {
		return 0, false
	}
	return sale.Amount + missing[i].Amount, true
}

// matched reports whether an identical entry has already been matched.
func matched(matches []Match, a books.Entry) bool {
	for _, m := range matches {
		if m.Expected.Amount == a.Amount && sameReference(m.Expected, a) {
			return true
		}
	}
	return false
}
