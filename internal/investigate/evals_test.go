package investigate

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

// Each eval plants one situation in clean books. A good investigation reaches
// the known conclusion, and never says a number or an ID that is not in them.
func TestEvals(t *testing.T) {
	entry := func(m *books.Month, id string) *books.Entry {
		for i := range m.Entries {
			if m.Entries[i].ID == "qb_"+id {
				return &m.Entries[i]
			}
		}
		panic(id)
	}
	drop := func(m *books.Month, id string) { *entry(m, id) = m.Entries[0]; m.Entries = m.Entries[1:] }
	for name, c := range map[string]struct {
		plant    func(m *books.Month)
		cases    int
		next     string
		question string // part of it, or empty when the client need not be asked
	}{
		"clean":                {func(*books.Month) {}, 0, "", ""},
		"wrong invoice number": {func(m *books.Month) { entry(m, "ch_10").Reference = "9999" }, 1, "Ask whether invoice 9999 should be 1010", "for invoice 1010"},
		"entered twice": {func(m *books.Month) {
			e := *entry(m, "ch_9")
			e.ID = "again"
			m.Entries = append(m.Entries, e)
		}, 1, "Approve the fix, unless the customer paid again", ""},
		"wrong amount":         {func(m *books.Month) { entry(m, "ch_9").Amount += 5_000_000 }, 1, "Approve the fix", ""},
		"refund left out":      {func(m *books.Month) { drop(m, "re_1") }, 1, "Approve the fix", ""},
		"dispute and its fee":  {func(m *books.Month) { drop(m, "dp_1"); drop(m, "dp_1/fee") }, 1, "Approve the fix", ""},
		"payout lost":          {func(m *books.Month) { m.Bank = append(m.Bank[:1:1], m.Bank[2:]...) }, 1, "Ask the client to look for it", "Can you check whether it arrived"},
		"statement ends early": {func(m *books.Month) { m.Bank = m.Bank[:1] }, 2, "Upload a newer bank statement", ""},
		"payout late, without its name": {func(m *books.Month) {
			m.Bank = append([]books.BankLine(nil), m.Bank...)
			m.Bank[1].Description, m.Bank[1].Date = "STRIPE TRANSFER", m.Bank[1].Date.AddDate(0, 0, 5)
		}, 2, "Check whether", ""},
		"refund with the wrong sign": {func(m *books.Month) { entry(m, "re_1").Amount *= -1 }, 1, "Approve the fix.", ""},
		"entered twice, once without a number": {func(m *books.Month) {
			e := *entry(m, "ch_9")
			entry(m, "ch_9").Reference, e.ID, e.Date = "", "again", e.Date.AddDate(0, 0, 1)
			m.Entries = append(m.Entries, e)
		}, 1, "Check whether it was entered twice", ""},
		"cash sale": {func(m *books.Month) {
			m.Entries = append(m.Entries, books.Entry{ID: "cash", Kind: books.Sale, Reference: "77", Amount: 12_340_000, Date: m.Start})
		}, 1, "Ask the client where it came from", "paid another way"},
		"another account": {func(m *books.Month) {
			m.Bank = append(m.Bank, books.BankLine{ID: "b9", Description: "STRIPE TRANSFER X", Amount: 98_760_000, Date: m.Start.AddDate(0, 0, 20)})
		}, 1, "another Stripe account", "Do you have another one"},
	} {
		t.Run(name, func(t *testing.T) {
			m := sample.Firm()[0].Month
			m.Entries = append([]books.Entry(nil), m.Entries...)
			c.plant(&m)
			r, err := check.Run(m)
			require.NoError(t, err)
			got := Look(m, r, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
			require.Len(t, got, c.cases)
			for _, g := range got {
				require.Contains(t, g.Next, c.next)
				require.Equal(t, c.question == "", g.Question == "", g.Question)
				require.Contains(t, g.Question, c.question)
				truthful(t, m, r, g)
			}
		})
	}
}

var said = regexp.MustCompile(`\d+\.\d\d|\w+_[\w/]+`)

// truthful fails when a case mentions an amount or an ID that is not in the records.
func truthful(t *testing.T, m books.Month, r check.Report, c Case) {
	known := map[string]bool{}
	for _, e := range append(check.Expected(m), m.Entries...) {
		known[e.ID], known[e.Amount.Abs().String()] = true, true
	}
	for _, p := range m.Payouts {
		known[p.ID], known[p.Amount.Abs().String()] = true, true
	}
	for _, b := range m.Bank {
		known[b.Amount.Abs().String()] = true
	}
	for _, e := range r.Exceptions {
		known[e.Effect.Abs().String()] = true
	}
	for _, word := range said.FindAllString(strings.Join(append(c.Evidence, c.Title, c.Next, c.Question), " "), -1) {
		require.True(t, known[word], "%s is not in the records", word)
	}
}
