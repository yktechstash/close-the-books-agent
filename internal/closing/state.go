package closing

import (
	"time"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
)

// Request starts a month end. It carries the firm's states, so a month end that
// is under way keeps the ones it started with when the firm changes its file.
type Request struct {
	Client string    `json:"client"`
	Flows  flows.Set `json:"flows"`
}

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
	flows     flows.Set
	client    string
	state     State
	busy      bool  // checking the books or carrying out a decision
	failure   error // stops the month end
	dismissed map[string]bool
}
