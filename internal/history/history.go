// Package history describes what happened to a client's books, one line at a
// time. Unlike a month end, the lines are never thrown away.
package history

import (
	"time"

	"github.com/yktechstash/close-the-books-agent/internal/books"
	"github.com/yktechstash/close-the-books-agent/internal/money"
)

// Kind says what sort of thing happened.
type Kind string

const (
	Checked     Kind = "checked"      // the books were compared, giving Difference and Open
	Found       Kind = "found"        // a check found an exception that was not there before
	Gone        Kind = "gone"         // a check no longer finds an exception
	Decided     Kind = "decided"      // a person made a move on an exception
	Refused     Kind = "refused"      // a move that could not be carried out, with the reason in Note
	MonthMoved  Kind = "month_moved"  // the month end itself changed state
	Reminded    Kind = "reminded"     // people were reminded that the month end is waiting
	StartedOver Kind = "started_over" // a month end was thrown away to begin again
	Asked       Kind = "asked"        // the agent brought a problem to people, with its advice in Note
	Followed    Kind = "followed"     // the agent saw that what it asked about is settled
)

// Event is one line of the history. Fields that say nothing about its kind stay empty.
type Event struct {
	ID     string    `json:"id"` // the same line always has the same ID, so saving it again is safe
	Client string    `json:"client"`
	Month  time.Time `json:"month"` // the first moment of the month being checked
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Kind   Kind      `json:"kind"`

	Difference money.Micros `json:"difference,omitempty"` // how far off the books are
	Open       int          `json:"open,omitempty"`       // exceptions still waiting for a person

	Exception string        `json:"exception,omitempty"` // its ID
	Title     string        `json:"title,omitempty"`     // the exception in plain words
	Effect    money.Micros  `json:"effect,omitempty"`    // its share of Difference
	Expected  []books.Entry `json:"expected,omitempty"`  // the records behind it
	Actual    []books.Entry `json:"actual,omitempty"`

	Move string `json:"move,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	Note string `json:"note,omitempty"`
}
