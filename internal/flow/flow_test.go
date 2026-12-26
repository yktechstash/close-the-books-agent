package flow

import (
	"strings"
	"testing"
)

var simple = Flow{
	Start: "New",
	States: []State{{Name: "New"}, {Name: "Open"}, {Name: "Fixed", Done: true}, {Name: "Dismissed", Done: true},
		{Name: "Matched", Done: true}},
	OnCheck: map[string]string{Matched: "Matched", Problem: "Open"},
	Moves: []Move{
		{Name: "approve", From: []string{"Open"}, To: "Fixed", Does: ApplyFix},
		{Name: "dismiss", From: []string{"Open"}, To: "Dismissed", Needs: []Need{Note}},
		{Name: "comment", From: []string{"Open"}, To: "Open", Needs: []Need{Note}},
	},
}

func TestFire(t *testing.T) {
	for _, c := range []struct {
		state, move, want string
		ok                bool
	}{
		{"Open", "approve", "Fixed", true},
		{"Open", "comment", "Open", true},
		{"Fixed", "approve", "Fixed", false},
		{"Open", "invent", "Open", false},
		{"Open", Matched, "Open", false}, // a result of the check is not a move
	} {
		got, err := simple.Fire(c.state, c.move)
		if got != c.want || (err == nil) != c.ok {
			t.Errorf("%s from %s: got %q, %v", c.move, c.state, got, err)
		}
	}
}

func TestCheckMovesARecordFromAnyState(t *testing.T) {
	for _, c := range [][3]string{
		{"New", Matched, "Matched"}, {"Fixed", Matched, "Matched"}, {"Matched", "duplicate", "Open"}, {"Open", Problem, "Open"},
	} {
		if got, err := simple.Check(c[0], c[1]); got != c[2] || err != nil {
			t.Errorf("%s when %s: got %q, %v", c[1], c[0], got, err)
		}
	}
}

func TestDiagram(t *testing.T) {
	got := simple.Diagram()
	for _, want := range []string{`state "Open" as s1`, "[*] --> s0", "s0 --> s4: matched", "s1 --> s2: approve", "s2 --> [*]"} {
		if !strings.Contains(got, want) {
			t.Errorf("the diagram does not contain %q:\n%s", want, got)
		}
	}
}
