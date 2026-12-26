// Package flow lets a firm decide which states its work passes through. A flow
// is data, usually a JSON file, so changing one needs no new code.
package flow

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/looplab/fsm"
)

// Flow is one state machine: the states, and the moves between them.
type Flow struct {
	Start  string  `json:"start"`
	States []State `json:"states"`
	Moves  []Move  `json:"moves"`

	// OnCheck says which state a record enters when the check finds something
	// new about it, whatever state it was in. A month has no such results.
	OnCheck map[string]string `json:"on_check,omitempty"`
}

// What a check can find about a record. A problem can also have a more exact
// name, such as "duplicate". One that the firm does not list counts as Problem.
const (
	Matched   = "matched"
	InTransit = "in_transit"
	Removed   = "removed" // no longer there, such as after a fix
	Problem   = "exception"
)

// State is a stage that the firm names.
type State struct {
	Name string `json:"name"`
	Done bool   `json:"done,omitempty"` // nothing more has to happen
}

// Move takes work from one state to another.
type Move struct {
	Name  string   `json:"name"`
	From  []string `json:"from"`
	To    string   `json:"to"`
	Does  Action   `json:"does,omitempty"`
	Needs []Need   `json:"needs,omitempty"`
	Auto  bool     `json:"auto,omitempty"` // happens by itself once every exception is settled
}

// Action is something a move does besides changing the state.
type Action string

// ApplyFix changes the books, so only a person can make a move that does it.
const ApplyFix Action = "apply_fix"

// Need is something a move requires.
type Need string

const (
	Note          Need = "note"           // a written reason
	Fix           Need = "fix"            // a problem that has a proposed fix
	AnotherPerson Need = "another_person" // someone other than whoever made the last move
)

// Requires reports whether the move has a need. Applying a fix always needs one.
func (m Move) Requires(n Need) bool {
	return slices.Contains(m.Needs, n) || (n == Fix && m.Does == ApplyFix)
}

// Check returns the state a record enters after the check has found something.
// It is separate from Fire, so nobody can pass a result of the check off as a move.
func (f Flow) Check(state, found string) (string, error) {
	if _, ok := f.OnCheck[found]; !ok {
		found = Problem
	}
	to, ok := f.OnCheck[found]
	if !ok {
		return state, fmt.Errorf("the flow does not say where %q leads", found)
	}
	var anywhere []string
	for _, s := range f.States {
		anywhere = append(anywhere, s.Name)
	}
	return fire(state, found, fsm.Events{{Name: found, Src: anywhere, Dst: to}})
}

// Fire makes one of the flow's moves and returns the new state.
func (f Flow) Fire(state, move string) (string, error) {
	var events fsm.Events
	for _, m := range f.Moves {
		events = append(events, fsm.EventDesc{Name: m.Name, Src: m.From, Dst: m.To})
	}
	return fire(state, move, events)
}

func fire(state, event string, events fsm.Events) (string, error) {
	machine := fsm.NewFSM(state, events, nil)
	err := machine.Event(context.Background(), event)
	if stays := (fsm.NoTransitionError{}); err != nil && !errors.As(err, &stays) {
		return state, fmt.Errorf("%q is not possible in the state %q", event, state)
	}
	return machine.Current(), nil
}

// From returns the moves that lead out of a state, in the order the firm wrote them.
func (f Flow) From(state string) []Move {
	var out []Move
	for _, m := range f.Moves {
		if slices.Contains(m.From, state) {
			out = append(out, m)
		}
	}
	return out
}

// Find returns the move with this name that leads out of a state.
func (f Flow) Find(state, move string) (Move, bool) {
	for _, m := range f.From(state) {
		if m.Name == move {
			return m, true
		}
	}
	return Move{}, false
}

// Done reports whether a state is an end.
func (f Flow) Done(state string) bool {
	return slices.Contains(f.States, State{Name: state, Done: true})
}

// Diagram draws the flow in Mermaid, which GitHub and many other tools can show.
// Results of the check are drawn from the start only, though they apply anywhere.
func (f Flow) Diagram() string {
	id := func(name string) string {
		return fmt.Sprintf("s%d", slices.IndexFunc(f.States, func(s State) bool { return s.Name == name }))
	}
	var b strings.Builder
	b.WriteString("stateDiagram-v2\n")
	for _, s := range f.States {
		fmt.Fprintf(&b, "    state \"%s\" as %s\n", s.Name, id(s.Name))
	}
	fmt.Fprintf(&b, "    [*] --> %s\n", id(f.Start))
	for _, found := range slices.Sorted(maps.Keys(f.OnCheck)) {
		fmt.Fprintf(&b, "    %s --> %s: %s\n", id(f.Start), id(f.OnCheck[found]), found)
	}
	for _, m := range f.Moves {
		for _, from := range m.From {
			fmt.Fprintf(&b, "    %s --> %s: %s\n", id(from), id(m.To), m.Name)
		}
	}
	for _, s := range f.States {
		if s.Done {
			fmt.Fprintf(&b, "    %s --> [*]\n", id(s.Name))
		}
	}
	return b.String()
}
