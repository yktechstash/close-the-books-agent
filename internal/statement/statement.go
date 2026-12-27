package statement

import (
	"bufio"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// settled are the words banks use for money that has moved.
var settled = []string{"", "completed", "posted", "settled", "cleared", "booked"}

// row is one line of the file, before its date is understood.
type row struct {
	text   string
	amount money.Micros
}

// Read reads a CSV file. It refuses a file that it does not fully understand,
// because a line that is skipped or guessed at would look like a mistake in the books.
func Read(file io.Reader, currency string) ([]books.BankLine, error) {
	if !money.Micros(0).Postable(currency) {
		return nil, fmt.Errorf("statements in %s are not supported yet", currency)
	}
	text := bufio.NewReader(file)
	if mark, _ := text.Peek(3); string(mark) == "\ufeff" { // Excel starts its files with one
		_, _ = text.Discard(3)
	}
	c := csv.NewReader(text)
	c.FieldsPerRecord = -1 // banks put notes above the table
	var head []string
	var rows []row
	var written []date
	for {
		cells, err := c.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("this is not a CSV file: %w", err)
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		line, _ := c.FieldPos(0)
		switch {
		case strings.Join(cells, "") == "":
		case head == nil:
			if names := lower(cells); has(names, dates) && has(names, texts) && (has(names, amounts) || has(names, ins) && has(names, outs)) {
				head = names
			}
		case len(cells) > len(head) && strings.Join(cells[len(head):], "") != "":
			return nil, fmt.Errorf("line %d has more cells than the table has columns", line)
		default:
			r := row{text: strings.Join(all(head, cells, texts), " ")}
			if r.amount, err = moved(head, cells, currency); err != nil {
				return nil, fmt.Errorf("line %d: %w", line, err)
			}
			if c := first(head, cells, []string{"currency"}); c != "" && !strings.EqualFold(c, currency) {
				return nil, fmt.Errorf("line %d is in %s, but the books are in %s", line, c, currency)
			}
			if s := first(head, cells, []string{"status", "state"}); !slices.Contains(settled, strings.ToLower(s)) {
				return nil, fmt.Errorf("line %d is marked %q, so it may not have moved any money", line, s)
			}
			rows = append(rows, r)
			written = append(written, date{line, first(head, cells, dates)})
		}
	}
	if head == nil {
		return nil, errors.New("no row names the columns for the date, the description and the amount (or money in and money out)")
	}
	when, err := days(written)
	if err != nil {
		return nil, err
	}
	seen := map[string]int{}
	out := make([]books.BankLine, len(rows))
	for i, r := range rows {
		// The ID comes from the line itself, so uploading a file again changes nothing.
		what := fmt.Sprintf("%s|%s|%s", when[i].Format(time.DateOnly), r.text, r.amount)
		seen[what]++
		id := fmt.Sprintf("bank_%x", sha256.Sum256(fmt.Appendf(nil, "%s|%d", what, seen[what])))[:21]
		out[i] = books.BankLine{ID: id, Description: r.text, Amount: r.amount, Date: when[i]}
	}
	return out, nil
}

// During returns the lines that fall in the month. A statement with none is
// refused, because it is for another month or its dates were read wrongly.
func During(m books.Month, lines []books.BankLine) ([]books.BankLine, error) {
	var out []books.BankLine
	for _, l := range lines {
		if m.Contains(l.Date) {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no line on this statement is from %s", m.Start.Format("January 2006"))
	}
	return out, nil
}
