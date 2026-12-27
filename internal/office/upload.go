package office

import (
	"context"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/statement"
)

// Upload keeps a bank statement for the next time the client's month end starts,
// and returns the month with the lines that fall in it. It replaces an earlier one.
func (o *Office) Upload(ctx context.Context, name, file, by string) (books.Month, error) {
	m, err := o.Month(name)
	if err != nil {
		return m, err
	}
	if o.Live[name] == nil || o.SaveStatement == nil {
		return m, Refuse("this client is invented, so it already has a bank statement")
	}
	lines, err := statement.Read(strings.NewReader(file), m.Currency)
	if err != nil {
		return m, Refuse(err.Error())
	}
	if m.Bank, err = statement.During(m, lines); err != nil {
		return m, Refuse(err.Error())
	}
	return m, o.SaveStatement(ctx, m, by)
}
