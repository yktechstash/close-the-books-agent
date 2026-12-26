package check

import (
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/books"
)

func TestIDCoversTheContent(t *testing.T) {
	first := newException(Missing, []books.Entry{sale("e", "7", "300", 1)}, nil, 0, nil)
	again := newException(Missing, []books.Entry{sale("e", "7", "300", 1)}, nil, 0, nil)
	changed := newException(Missing, []books.Entry{sale("e", "7", "301", 1)}, nil, 0, nil)
	if first.ID != again.ID || first.ID == changed.ID {
		t.Errorf("the ID should change only with the content: %s, %s, %s", first.ID, again.ID, changed.ID)
	}
	if first.Problem() != "missing:e" || changed.Problem() != "missing:e" {
		t.Errorf("the problem should stay the same, got %s", changed.Problem())
	}
}

func TestApply(t *testing.T) {
	before := []books.Entry{sale("a", "7", "388.10", 1), sale("b", "8", "10", 1)}
	fix := Fix{Remove: before[:1], Add: []books.Entry{sale("c", "7", "400", 1)}}
	after := fix.Apply(before)
	if len(after) != 2 || after[0].ID != "b" || after[1].ID != "c" {
		t.Errorf("got %+v, want b and c", after)
	}
	if before[0].ID != "a" || len(before) != 2 {
		t.Error("the fix changed the original entries")
	}
}
