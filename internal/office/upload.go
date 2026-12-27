package office

import (
	"context"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/statement"
)

// Upload keeps a bank statement for the next time the client's month end starts,
// and returns how many of its lines fall in the month. It replaces an earlier one.
func (o *Office) Upload(ctx context.Context, name, file, by string) (int, error) {
	m, err := o.month(name)
	if err != nil {
		return 0, err
	}
	if o.Live[name] == nil || o.SaveStatement == nil {
		return 0, Refuse("this client is invented, so it already has a bank statement")
	}
	lines, err := statement.Read(strings.NewReader(file), m.Currency)
	if err != nil {
		return 0, Refuse(err.Error())
	}
	if m.Bank, err = statement.During(m, lines); err != nil {
		return 0, Refuse(err.Error())
	}
	return len(m.Bank), o.SaveStatement(ctx, m, by)
}
