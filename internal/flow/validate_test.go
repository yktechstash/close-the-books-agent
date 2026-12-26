package flow

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestUnsafeRecordFlowsAreRefused(t *testing.T) {
	settles, raises := []string{Matched}, []string{"duplicate"}
	if err := simple.ValidateRecords(settles, raises); err != nil {
		t.Fatalf("a safe flow was refused: %v", err)
	}
	for want, change := range map[string]func(*Flow){
		"nobody has acted yet":             func(f *Flow) { f.Moves[0].Needs = []Need{AnotherPerson} },
		"cannot be automatic":              func(f *Flow) { f.Moves[0].Auto = true },
		"must need a note":                 func(f *Flow) { f.Moves[1].Needs = nil },
		"must lead to a state that is":     func(f *Flow) { f.States[2].Done = false },
		"get stuck in \"Open\"":            func(f *Flow) { f.Moves[1].Needs = []Need{Note, Fix} },
		"does something unknown":           func(f *Flow) { f.Moves[1].Does = "delete_books" },
		"needs something unknown":          func(f *Flow) { f.Moves[1].Needs = []Need{Note, "luck"} },
		"which is not in the list":         func(f *Flow) { f.Moves[1].To = "Lost" },
		"more than once":                   func(f *Flow) { f.Moves[1].Name = "approve" },
		"nothing leads to \"Unused\"":      func(f *Flow) { f.States = append(f.States, State{Name: "Unused", Done: true}) },
		"repeated, too long or not":        func(f *Flow) { f.States = append(f.States, State{Name: "Open"}) },
		"must be one of the states":        func(f *Flow) { f.Start = "Nowhere" },
		"needs a plain name and a state":   func(f *Flow) { f.Moves[2].Name = "check: matched" },
		"which only the check can leave":   func(f *Flow) { f.Moves[2].From = []string{"New"} },
		"must say where \"matched\"":       func(f *Flow) { delete(f.OnCheck, Matched) },
		"sends \"exception\" to \"Fixed\"": func(f *Flow) { f.OnCheck[Problem] = "Fixed" },
		"sends \"matched\" to \"Open\"":    func(f *Flow) { f.OnCheck[Matched] = "Open" },
		"unknown result":                   func(f *Flow) { f.OnCheck["guess"] = "Open" },
	} {
		f := simple
		f.States, f.Moves, f.OnCheck = slices.Clone(f.States), slices.Clone(f.Moves), maps.Clone(f.OnCheck)
		change(&f)
		if err := f.ValidateRecords(settles, raises); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want a refusal with %q, got %v", want, err)
		}
	}
}
