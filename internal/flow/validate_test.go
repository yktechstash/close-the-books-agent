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

func TestUnsafeMonthFlowsAreRefused(t *testing.T) {
	move := func(name, from, to string) Move { return Move{Name: name, From: []string{from}, To: to} }
	month := func() Flow {
		return Flow{Start: "Review", States: []State{{Name: "Review"}, {Name: "Sign-off"}, {Name: "Closed", Done: true}},
			Moves: []Move{move("submit", "Review", "Sign-off"), move("sign", "Sign-off", "Closed"), move("return", "Sign-off", "Review")}}
	}
	if err := month().ValidateMonth(); err != nil {
		t.Fatalf("a safe flow was refused: %v", err)
	}
	for want, change := range map[string]func(*Flow){
		"no move can lead back to it": func(f *Flow) { f.Moves[0].Auto = true },
		"cannot need anything":        func(f *Flow) { f.Moves[1].Auto, f.Moves[1].Needs = true, []Need{Note} },
		"which has no fix":            func(f *Flow) { f.Moves[1].Does = ApplyFix },
		"the month end is over":       func(f *Flow) { f.Moves[2].From = []string{"Closed"} },
		"more than one automatic":     func(f *Flow) { f.Moves[1].Auto, f.Moves[2].Auto = true, true },
	} {
		f := month()
		change(&f)
		if err := f.ValidateMonth(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want a refusal with %q, got %v", want, err)
		}
	}
}
