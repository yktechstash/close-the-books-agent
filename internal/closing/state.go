package closing

import (
	"slices"
	"time"

	"github.com/yktechstash/close-the-books-agent/flows"
	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/explain"
	"github.com/yktechstash/close-the-books-agent/internal/flow"
	"github.com/yktechstash/close-the-books-agent/internal/history"
	"github.com/yktechstash/close-the-books-agent/internal/recon"
	"github.com/yktechstash/close-the-books-agent/internal/signin"
)

// Request starts a month end. It carries the firm's states, so a month end that
// is under way keeps the ones it started with when the firm changes its file.
type Request struct {
	Client string    `json:"client"`
	Flows  flows.Set `json:"flows"`
}

// Decision is one person's move, for some of the exceptions or for the month.
// Each exception gets its own line in the audit trail.
type Decision struct {
	By   string      `json:"by"`
	Role signin.Role `json:"role,omitempty"` // what the person may do, when they signed in
	Move string      `json:"move"`           // a move from the firm's flow, such as "approve"
	On   []string    `json:"on"`             // exception IDs, or empty to move the month itself
	Note string      `json:"note"`
}

// Event is one line of the audit trail. From and To are equal when a move was
// not carried out.
type Event struct {
	At        time.Time `json:"at"`
	By        string    `json:"by"`
	Action    string    `json:"action"`
	Exception string    `json:"exception,omitempty"`
	Record    string    `json:"record,omitempty"` // set when a check moved one record
	From      string    `json:"from,omitempty"`
	To        string    `json:"to,omitempty"`
	Note      string    `json:"note,omitempty"`
}

// Item is an exception, in words a person can act on, and where it stands.
type Item struct {
	check.Exception
	Explanation explain.Explanation `json:"explanation"`
	State       string              `json:"state"`
	Moves       []string            `json:"moves"` // what a person can do next
}

// State is where the month end stands.
type State struct {
	Busy    bool           `json:"busy"` // checking the books or carrying out a decision, so about to change
	Over    bool           `json:"over"` // the month is done
	Month   string         `json:"month"`
	Moves   []string       `json:"moves"` // what a person can do with the month itself
	Report  check.Report   `json:"report"`
	Records []recon.Record `json:"records"` // every line being reconciled, and its state
	Open    []Item         `json:"open"`
	Settled []Item         `json:"settled"` // done without a fix, such as dismissed
	Audit   []Event        `json:"audit"`
}

type run struct {
	client  string
	flows   flows.Set
	state   State
	busy    bool         // checking the books or carrying out a decision
	failure error        // stops the month end
	board   *recon.Board // the state of every record
	unsaved []history.Event
	told    int // how many lines the history has been given
}

// refresh sorts the exceptions into open and settled, each with its next moves.
func (r *run) refresh() {
	r.state.Open, r.state.Settled = nil, nil
	for _, e := range r.state.Report.Exceptions {
		f := r.flows.For(e.Type)
		at := r.board.State(e.ID)
		item := Item{e, explain.Plain(e), at, names(f.From(at), e.Fix != nil)}
		if f.Done(at) {
			r.state.Settled = append(r.state.Settled, item)
		} else {
			r.state.Open = append(r.state.Open, item)
		}
	}
	r.state.Records = slices.Clone(r.board.Records)
	r.state.Moves = names(r.flows.Month.From(r.state.Month), false)
}

// names lists the moves a person can make. Some need an exception with a fix.
func names(moves []flow.Move, hasFix bool) []string {
	var out []string
	for _, m := range moves {
		if !m.Auto && (hasFix || !m.Requires(flow.Fix)) {
			out = append(out, m.Name)
		}
	}
	return out
}

// find returns an exception by its ID, open or settled.
func (r *run) find(id string) (Item, bool) {
	for _, item := range slices.Concat(r.state.Open, r.state.Settled) {
		if item.ID == id {
			return item, true
		}
	}
	return Item{}, false
}
