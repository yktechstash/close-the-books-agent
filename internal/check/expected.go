// Package check compares a client's books with what Stripe and the bank say happened.
package check

import (
	"fmt"
	"maps"
	"slices"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// feeSuffix turns the ID of a Stripe item into the ID of its fee.
const feeSuffix = "/fee"

func feeID(e books.Entry) string { return e.ID + feeSuffix }

// Expected works out the entries the books should contain for the month. Each
// one takes its ID from the Stripe record it comes from.
func Expected(m books.Month) []books.Entry {
	var out []books.Entry
	for _, item := range m.Items {
		if !m.Contains(item.Created) {
			continue
		}
		out = append(out, books.Entry{
			ID: item.ID, Kind: item.Kind, Reference: item.Reference, Amount: item.Gross, Date: item.Created,
		})
		if item.Fee != 0 {
			out = append(out, books.Entry{
				ID: item.ID + feeSuffix, Kind: books.Fee, Reference: item.Reference, Amount: -item.Fee, Date: item.Created,
			})
		}
	}
	for _, p := range m.Payouts {
		if m.Contains(p.Created) {
			out = append(out, books.Entry{
				ID: p.ID, Kind: books.Payout, Reference: p.ID, Amount: -p.Amount, Date: p.Created,
			})
		}
	}
	return out
}

// Verify confirms that the Stripe data is complete before anything is checked
// against it: every payout must be present and equal the items inside it. No ID
// may repeat, because a fix finds the entries to remove by their IDs.
func Verify(m books.Month) error {
	var bank []books.Entry
	for _, line := range m.Bank {
		bank = append(bank, books.Entry{ID: line.ID})
	}
	for _, side := range [][]books.Entry{Expected(m), m.Entries, bank} {
		seen := map[string]bool{}
		for _, e := range side {
			if seen[e.ID] {
				return fmt.Errorf("the ID %s appears more than once", e.ID)
			}
			seen[e.ID] = true
		}
	}
	inside := map[string]money.Micros{}
	for _, item := range m.Items {
		if item.PayoutID != "" {
			inside[item.PayoutID] += item.Gross - item.Fee
		}
	}
	for _, p := range m.Payouts {
		if inside[p.ID] != p.Amount {
			return fmt.Errorf("payout %s is %s, but its items come to %s", p.ID, p.Amount, inside[p.ID])
		}
		delete(inside, p.ID)
	}
	if len(inside) > 0 {
		return fmt.Errorf("items belong to payouts that are not in the data: %v", slices.Sorted(maps.Keys(inside)))
	}
	return nil
}
