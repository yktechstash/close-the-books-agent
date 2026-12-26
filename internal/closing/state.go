package closing

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
)

// Decision is one person's answer to some of the open exceptions. Several fixes
// can be approved together, and each one gets its own line in the audit trail.
type Decision struct {
	By      string   `json:"by"`
	Approve []string `json:"approve"` // apply the proposed fix
	Dismiss []string `json:"dismiss"` // leave the books as they are
	Note    string   `json:"note"`    // required when dismissing
}

// Event is one line of the audit trail.
type Event struct {
	At        time.Time `json:"at"`
	By        string    `json:"by"`
	Action    string    `json:"action"`
	Exception string    `json:"exception,omitempty"`
	Note      string    `json:"note,omitempty"`
}

// Item is an exception waiting for a person, in words they can act on.
type Item struct {
	check.Exception
	Explanation explain.Explanation `json:"explanation"`
}

// State is where the month end stands.
type State struct {
	Report check.Report `json:"report"`
	Open   []Item       `json:"open"`
	Audit  []Event      `json:"audit"`
}

type run struct {
	client    string
	state     State
	busy      bool  // checking the books or carrying out a decision
	failure   error // stops the month end
	dismissed map[string]bool
}

// validate refuses a bad decision before anything is recorded, and says why.
func (r *run) validate(d Decision) error {
	if r.busy {
		return errors.New("the books are being checked, so look at the new state and try again")
	}
	if strings.TrimSpace(d.By) == "" {
		return errors.New("a decision needs the name of the person making it")
	}
	if len(d.Dismiss) > 0 && strings.TrimSpace(d.Note) == "" {
		return errors.New("dismissing an exception needs a note")
	}
	ids := slices.Concat(d.Approve, d.Dismiss)
	if len(ids) == 0 {
		return errors.New("the decision does not name any exception")
	}
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return fmt.Errorf("%s is listed twice", id)
		}
		at := slices.IndexFunc(r.state.Open, func(item Item) bool { return item.ID == id })
		if at < 0 {
			return fmt.Errorf("%s is not open, or has changed since you saw it", id)
		}
		if i < len(d.Approve) && r.state.Open[at].Fix == nil {
			return fmt.Errorf("%s has no proposed fix to approve", id)
		}
	}
	return nil
}
