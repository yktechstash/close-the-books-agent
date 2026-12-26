package closing

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// agent is the name the audit trail uses for what happens without a person.
const agent = "agent"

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
