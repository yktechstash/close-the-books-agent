package quickbooks

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// row is a line of a report, or a section that holds more of them.
type row struct {
	Cells  []cell `json:"ColData"`
	Header struct {
		Cells []cell `json:"ColData"`
	} `json:"Header"`
	Rows struct {
		Row []row `json:"Row"`
	} `json:"Rows"`
}

type cell struct {
	Value string `json:"value"`
	ID    string `json:"id"`
}

type report struct {
	Header struct{ StartPeriod, EndPeriod, Currency string }
	Column struct {
		Column []struct {
			MetaData []struct{ Name, Value string }
		}
	} `json:"Columns"`
	Rows struct {
		Row []row `json:"Row"`
	} `json:"Rows"`
}

const columns = "tx_date,txn_type,doc_num,memo,split_acc,currency,subt_nat_amount,nat_foreign_amount"

// Entries returns everything in the Stripe account during the month, whatever
// kind of transaction it came from. It fails rather than leave something out.
func (c Company) Entries(ctx context.Context, m books.Month, a Accounts) ([]books.Entry, error) {
	first, last := m.Start.Format(time.DateOnly), m.End.AddDate(0, 0, -1).Format(time.DateOnly)
	var r report
	err := c.get(ctx, "/reports/GeneralLedger", url.Values{
		"account": {a.Stripe}, "start_date": {first}, "end_date": {last}, "accounting_method": {"Accrual"}, "columns": {columns},
	}, &r)
	if err != nil {
		return nil, err
	}
	// QuickBooks answers with its own choice of dates when it does not take ours.
	if r.Header.StartPeriod != first || r.Header.EndPeriod != last {
		return nil, fmt.Errorf("quickbooks: asked for %s to %s, but got %s to %s", first, last, r.Header.StartPeriod, r.Header.EndPeriod)
	}
	at := map[string]int{}
	for i, column := range r.Column.Column {
		for _, d := range column.MetaData {
			if d.Name == "ColKey" {
				at[d.Value] = i
			}
		}
	}
	amount := "subt_nat_amount" // in the company's own currency
	if r.Header.Currency != m.Currency {
		amount = "nat_foreign_amount"
	}
	for _, need := range []string{"tx_date", "txn_type", "doc_num", "memo", "split_acc", amount} {
		if _, ok := at[need]; !ok {
			return nil, fmt.Errorf("quickbooks: the report has no %s column", need)
		}
	}
	var out []books.Entry
	lines := map[string]int{} // of each transaction
	var read func(rows []row) error
	read = func(rows []row) error {
		for _, w := range rows {
			if h := w.Header.Cells; len(h) > 0 && h[0].ID != a.Stripe {
				return fmt.Errorf("quickbooks: asked for account %s, but got %q", a.Stripe, h[0].Value)
			}
			if err := read(w.Rows.Row); err != nil {
				return err
			}
			if len(w.Cells) == 0 || w.Cells[0].Value == "Beginning Balance" {
				continue
			}
			if len(w.Cells) < len(r.Column.Column) {
				return fmt.Errorf("quickbooks: a line is not complete: %v", w.Cells)
			}
			get := func(name string) string { return w.Cells[at[name]].Value }
			date, err := time.Parse(time.DateOnly, get("tx_date"))
			if err != nil {
				return fmt.Errorf("quickbooks: a line has no date: %v", w.Cells)
			}
			id := strings.ReplaceAll(get("txn_type"), " ", "") + ":" + w.Cells[at["txn_type"]].ID
			if i, ok := at["currency"]; ok && w.Cells[i].Value != m.Currency {
				return fmt.Errorf("quickbooks: %s is in %q, but the Stripe account is in %s", id, w.Cells[i].Value, m.Currency)
			}
			text := strings.ReplaceAll(get(amount), ",", "")
			if text == "" && amount == "nat_foreign_amount" {
				text = "0"
			}
			n, err := money.Parse(text)
			if err != nil {
				return fmt.Errorf("quickbooks: %s: %w", id, err)
			}
			if n == 0 { // such as a new exchange rate, which moves no money
				continue
			}
			if lines[id]++; lines[id] > 1 {
				id = fmt.Sprintf("%s#%d", id, lines[id])
			}
			kind := a.kind(get("split_acc"), n)
			out = append(out, books.Entry{
				ID: id, Kind: kind, Reference: reference(kind, get("doc_num"), get("memo")), Amount: n, Date: date,
			})
		}
		return nil
	}
	if err := read(r.Rows.Row); err != nil {
		return nil, err
	}
	return out, nil
}
