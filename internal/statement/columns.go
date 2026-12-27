package statement

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// The names that banks give their columns, in lower case.
var (
	dates   = []string{"date", "transaction date", "posting date", "value date"}
	amounts = []string{"amount", "transaction amount"}
	ins     = []string{"credit", "credit amount", "deposit", "deposits", "money in", "paid in"}
	outs    = []string{"debit", "debit amount", "withdrawal", "withdrawals", "money out", "paid out"}
	ways    = []string{"dr/cr", "cr/dr", "debit/credit", "credit/debit", "direction"}
	texts   = []string{
		"description", "transaction description", "details", "transaction details", "narrative", "memo", "reference",
		"transaction ref1", "transaction ref2", "transaction ref3",
	}
)

var plain = regexp.MustCompile(`^-?(\d+|\d{1,3}(,\d{3})+)(\.\d{1,2})?$`)

// moved returns the amount of one line, which is negative when money left the bank.
func moved(head, cells []string, currency string) (money.Micros, error) {
	in, out := filled(first(head, cells, ins)), filled(first(head, cells, outs))
	signed, way := first(head, cells, amounts), strings.ToLower(first(head, cells, ways))
	text := cmp.Or(signed, in, out)
	if !plain.MatchString(text) {
		return 0, fmt.Errorf("%q is not an amount", text)
	}
	n, err := money.Parse(strings.ReplaceAll(text, ",", ""))
	switch {
	case err != nil:
		return 0, err
	case !n.Postable(currency):
		return 0, fmt.Errorf("%s is not a whole amount in %s", text, currency)
	case signed != "" && n > 0 && (!slices.Contains([]string{"", "cr", "c", "credit", "in"}, way) || has(lower(cells), []string{"dr", "debit"})):
		return 0, fmt.Errorf("%s has no minus sign, but is not marked as money in", text)
	case signed != "":
		return n, nil
	case in != "" && out != "":
		return 0, errors.New("money goes both in and out")
	case n < 0:
		return 0, fmt.Errorf("%s has a minus sign, although its column already says which way it went", text)
	case out != "":
		return -n, nil
	}
	return n, nil
}

func lower(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = strings.ToLower(c)
	}
	return out
}

func has(head, names []string) bool {
	return slices.ContainsFunc(head, func(h string) bool { return slices.Contains(names, h) })
}

// all returns the cells that are filled in under any of the names.
func all(head, cells, names []string) []string {
	var out []string
	for i, h := range head {
		if i < len(cells) && cells[i] != "" && slices.Contains(names, h) {
			out = append(out, cells[i])
		}
	}
	return out
}

// filled leaves out the zero that some banks put in the column they don't use.
func filled(amount string) string {
	if strings.Trim(amount, "0.") == "" {
		return ""
	}
	return amount
}

func first(head, cells, names []string) string {
	return append(all(head, cells, names), "")[0]
}
