package recon

import (
	"slices"
	"testing"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

// month follows Harbor Coffee, which has one duplicate and one missing refund.
type month struct {
	t     *testing.T
	books books.Month
	board *Board
}

func start(t *testing.T) (*month, check.Report) {
	set, err := flows.Default()
	if err != nil {
		t.Fatal(err)
	}
	m := &month{t, sample.Firm()[1].Month, NewBoard(set)}
	r, _ := m.check()
	return m, r
}

func (m *month) check() (check.Report, []Change) {
	m.t.Helper()
	r, err := check.Run(m.books)
	if err != nil {
		m.t.Fatal(err)
	}
	changes, err := m.board.Update(r)
	if err != nil {
		m.t.Fatal(err)
	}
	return r, changes
}

func TestEveryRecordHasAState(t *testing.T) {
	m, r := start(t)
	if got, want := m.board.Summary(), "126 Matched, 3 Received, 5 In transit, 2 Needs review"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if want := len(r.Matches) + len(r.BankMatches) + len(r.InTransit) + 2; len(m.board.Records) != want {
		t.Errorf("got %d records, want %d", len(m.board.Records), want)
	}
	if _, changes := m.check(); len(changes) != 0 {
		t.Errorf("checking the same books again moved %v", changes)
	}
}

func TestTheNextCheckConfirmsAFix(t *testing.T) {
	m, r := start(t)
	for _, x := range r.Exceptions {
		if err := m.board.Move(x, "approve"); err != nil {
			t.Fatal(err)
		}
		if got := m.board.State(x.ID); got != "Fix applied" {
			t.Errorf("%s is %q after the approval", x.ID, got)
		}
		m.books.Entries = x.Fix.Apply(m.books.Entries)
	}
	_, changes := m.check()
	for _, want := range []Change{
		{"books/quickbooks:qb_ch_9_again", "removed", "Fix applied", "Removed"},
		{"books/stripe:re_1", "matched", "Fix applied", "Matched"},
	} {
		if !slices.Contains(changes, want) {
			t.Errorf("want %v, got %v", want, changes)
		}
	}
}

func TestAFixThatDidNotWorkIsRaisedAgain(t *testing.T) {
	m, r := start(t)
	if err := m.board.Move(r.Exceptions[0], "approve"); err != nil {
		t.Fatal(err)
	}
	m.check() // the books have not changed
	if got := m.board.State(r.Exceptions[0].ID); got != "Needs review" {
		t.Errorf("a fix that changed nothing left the problem in %q", got)
	}
}

// A dismissed problem stays dismissed, until its details change or it comes back.
func TestAProblemThatChangesNeedsReviewAgain(t *testing.T) {
	m, r := start(t)
	i := slices.IndexFunc(r.Exceptions, func(x check.Exception) bool { return x.Type == check.Duplicate })
	if err := m.board.Move(r.Exceptions[i], "dismiss"); err != nil {
		t.Fatal(err)
	}
	m.check()
	if got := m.board.State(r.Exceptions[i].ID); got != "Dismissed" {
		t.Errorf("an unchanged problem moved to %q", got)
	}
	extra := slices.IndexFunc(m.books.Entries, func(e books.Entry) bool { return e.ID == "qb_ch_9_again" })
	m.books.Entries = slices.Clone(m.books.Entries)
	m.books.Entries[extra].Amount++
	r, _ = m.check()
	for _, x := range r.Exceptions {
		if got := m.board.State(x.ID); got != "Needs review" {
			t.Errorf("%s is %q, want it to need review", x.ID, got)
		}
	}
}
