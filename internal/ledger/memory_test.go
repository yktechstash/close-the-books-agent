package ledger

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

const client = "Harbor Coffee"

// open returns the ID of a problem as it stands in the books now.
func open(t *testing.T, l *Memory, problem string) string {
	t.Helper()
	m, err := l.Load(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	r, err := check.Run(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range r.Exceptions {
		if e.Problem() == problem {
			return e.ID
		}
	}
	return ""
}

func newLedger() *Memory { return NewMemory(sample.Firm()[1].Month) }

func TestApplyOnce(t *testing.T) {
	l, ctx := newLedger(), context.Background()
	id := open(t, l, "missing:re_1")
	before, _ := l.Load(ctx, client)
	for range 2 { // a retry must not apply it again
		if err := l.Apply(ctx, client, "key", id); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := l.Load(ctx, client)
	if len(after.Entries) != len(before.Entries)+1 || open(t, l, "missing:re_1") != "" {
		t.Error("the missing refund should have been added once")
	}
	if err := l.Apply(ctx, client, "another key", id); !errors.Is(err, ErrChanged) {
		t.Errorf("approving it again gave %v, want ErrChanged", err)
	}
}

func TestApplyRefusesWhenTheBooksChanged(t *testing.T) {
	addRefund := func(in []books.Entry) []books.Entry {
		all := check.Expected(sample.Firm()[1].Month)
		refund := all[slices.IndexFunc(all, func(e books.Entry) bool { return e.ID == "re_1" })]
		refund.ID = "by_hand"
		return append(in, refund)
	}
	removeOriginal := func(in []books.Entry) []books.Entry {
		return slices.DeleteFunc(in, func(e books.Entry) bool { return e.ID == "qb_ch_9" })
	}
	for problem, change := range map[string]func([]books.Entry) []books.Entry{
		"missing:re_1":            addRefund,
		"duplicate:qb_ch_9_again": removeOriginal,
	} {
		l := newLedger()
		id := open(t, l, problem)
		l.Edit(client, change)
		if err := l.Apply(context.Background(), client, "key", id); !errors.Is(err, ErrChanged) {
			t.Errorf("%s: got %v, want ErrChanged", problem, err)
		}
	}
}

func TestUnknownClient(t *testing.T) {
	if _, err := newLedger().Load(context.Background(), "nobody"); !errors.Is(err, ErrNoClient) {
		t.Errorf("got %v, want ErrNoClient", err)
	}
}
