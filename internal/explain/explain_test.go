package explain

import (
	"strings"
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/sample"
)

func TestPlainCoversTheSample(t *testing.T) {
	seen := map[check.Type]bool{}
	for _, c := range sample.Firm() {
		r, err := check.Run(c.Month)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range r.Exceptions {
			seen[e.Type] = true
			got := Plain(e)
			if got.Title == "" || got.Why == "" {
				t.Errorf("%s has no title or reason", e.ID)
			}
			if (got.Proposal != "") != (e.Fix != nil) {
				t.Errorf("%s: a proposal must appear exactly when there is a fix", e.ID)
			}
		}
	}
	if len(seen) != 5 {
		t.Errorf("the sample covers %d types of exception, want 5", len(seen))
	}
}

func TestPlainStatesBothAmounts(t *testing.T) {
	for _, c := range sample.Firm() {
		r, _ := check.Run(c.Month)
		for _, e := range r.Exceptions {
			if e.Type != check.AfterFees {
				continue
			}
			why := Plain(e).Why
			if !strings.Contains(why, e.Expected[0].Amount.String()) || !strings.Contains(why, e.Actual[0].Amount.String()) {
				t.Errorf("the reason should state both amounts: %s", why)
			}
		}
	}
}
