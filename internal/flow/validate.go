package flow

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

var validName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _-]{0,39}$`)

// ValidateRecords checks a flow for the records in a reconciliation. A firm can
// choose any states, but these rules always hold: only a proven record settles
// by itself, a problem always waits for a person, settling one without a fix
// needs a note, and no problem can get stuck. The firm must say where each of
// the results in settles leads. It may give a problem in raises its own state.
func (f Flow) ValidateRecords(settles, raises []string) error {
	errs := []error{f.validate()}
	entered := []string{}
	for _, found := range slices.Sorted(maps.Keys(f.OnCheck)) {
		to := f.OnCheck[found]
		entered = append(entered, to)
		settled := slices.Contains(settles, found)
		switch {
		case !settled && found != Problem && !slices.Contains(raises, found):
			errs = append(errs, fmt.Errorf("on_check has an unknown result: %q", found))
		case !slices.ContainsFunc(f.States, func(s State) bool { return s.Name == to }) || to == f.Start:
			errs = append(errs, fmt.Errorf("on_check sends %q to %q, which must be a listed state after the start", found, to))
		case settled != f.Done(to):
			errs = append(errs, fmt.Errorf("on_check sends %q to %q, but only a settled record can be done, and it must be", found, to))
		}
	}
	for _, found := range append(slices.Clone(settles), Problem) {
		if _, ok := f.OnCheck[found]; !ok {
			errs = append(errs, fmt.Errorf("on_check must say where %q leads", found))
		}
	}
	for _, m := range f.Moves {
		if m.Auto {
			errs = append(errs, fmt.Errorf("%q cannot be automatic, because a person decides every problem", m.Name))
		}
		if m.Does == ApplyFix && !f.Done(m.To) {
			errs = append(errs, fmt.Errorf("%q applies a fix, so it must lead to a state that is done", m.Name))
		}
		if m.Does != ApplyFix && f.Done(m.To) && !m.Requires(Note) {
			errs = append(errs, fmt.Errorf("%q settles a problem without a fix, so it must need a note", m.Name))
		}
		if m.To == f.Start || slices.Contains(m.From, f.Start) {
			errs = append(errs, fmt.Errorf("%q uses %q, which only the check can leave", m.Name, f.Start))
		}
		for _, s := range m.From {
			if m.Requires(AnotherPerson) && slices.Contains(entered, s) {
				errs = append(errs, fmt.Errorf("%q needs another person, but nobody has acted yet in %q", m.Name, s))
			}
		}
	}
	return errors.Join(append(errs, f.canFinish(func(m Move) bool { return !m.Requires(Fix) }))...)
}

// ValidateMonth checks a flow for the month end itself.
func (f Flow) ValidateMonth() error {
	errs := []error{f.validate()}
	for _, s := range f.States {
		if s.Done && len(f.From(s.Name)) > 0 {
			errs = append(errs, fmt.Errorf("no move can lead out of %q, because the month end is over", s.Name))
		}
		automatic := 0
		for _, m := range f.From(s.Name) {
			if m.Auto {
				automatic++
			}
		}
		if automatic > 1 {
			errs = append(errs, fmt.Errorf("%q has more than one automatic move", s.Name))
		}
		if automatic > 0 && f.reachable(s.Name, all, false)[s.Name] {
			errs = append(errs, fmt.Errorf("%q has an automatic move, so no move can lead back to it", s.Name))
		}
	}
	if len(f.OnCheck) > 0 {
		errs = append(errs, errors.New("on_check belongs to records, not to the month"))
	}
	for _, m := range f.Moves {
		if m.Requires(AnotherPerson) && slices.Contains(m.From, f.Start) {
			errs = append(errs, fmt.Errorf("%q needs another person, but nobody has acted yet in %q", m.Name, f.Start))
		}
		if m.Does != "" || m.Requires(Fix) {
			errs = append(errs, fmt.Errorf("%q belongs to the month, which has no fix", m.Name))
		}
		if m.Auto && len(m.Needs) > 0 {
			errs = append(errs, fmt.Errorf("%q is automatic, so it cannot need anything", m.Name))
		}
	}
	return errors.Join(append(errs, f.canFinish(all))...)
}

// validate checks what every flow needs: known names, no ambiguity and no dead ends.
func (f Flow) validate() error {
	var errs []error
	known := map[string]bool{}
	for _, s := range f.States {
		if !validName.MatchString(s.Name) || known[s.Name] {
			errs = append(errs, fmt.Errorf("the state name %q is repeated, too long or not plain text", s.Name))
		}
		known[s.Name] = true
	}
	if !known[f.Start] || f.Done(f.Start) {
		errs = append(errs, fmt.Errorf("the start %q must be one of the states, and not done", f.Start))
	}
	taken := map[[2]string]bool{}
	for _, m := range f.Moves {
		if !validName.MatchString(m.Name) || len(m.From) == 0 {
			errs = append(errs, fmt.Errorf("the move %q needs a plain name and a state to start from", m.Name))
		}
		if m.Does != "" && m.Does != ApplyFix {
			errs = append(errs, fmt.Errorf("%q does something unknown: %q", m.Name, m.Does))
		}
		for _, n := range m.Needs {
			if !slices.Contains([]Need{Note, Fix, AnotherPerson}, n) {
				errs = append(errs, fmt.Errorf("%q needs something unknown: %q", m.Name, n))
			}
		}
		for _, s := range append(slices.Clone(m.From), m.To) {
			if !known[s] {
				errs = append(errs, fmt.Errorf("%q uses the state %q, which is not in the list", m.Name, s))
			}
		}
		for _, s := range m.From {
			if taken[[2]string{s, m.Name}] {
				errs = append(errs, fmt.Errorf("%q leads out of %q more than once", m.Name, s))
			}
			taken[[2]string{s, m.Name}] = true
		}
	}
	return errors.Join(errs...)
}

// canFinish checks that every state can be reached, and can reach a done state
// using only the moves allowed. The check always takes records out of the start.
func (f Flow) canFinish(allowed func(Move) bool) error {
	var errs []error
	used := f.reachable(f.Start, all, true)
	for _, to := range f.OnCheck {
		maps.Copy(used, f.reachable(to, all, true))
	}
	for _, s := range f.States {
		if !used[s.Name] {
			errs = append(errs, fmt.Errorf("nothing leads to %q", s.Name))
		}
		if s.Name == f.Start && len(f.OnCheck) > 0 {
			continue
		}
		ends := f.reachable(s.Name, allowed, true)
		if !slices.ContainsFunc(f.States, func(end State) bool { return end.Done && ends[end.Name] }) {
			errs = append(errs, fmt.Errorf("work could get stuck in %q", s.Name))
		}
	}
	return errors.Join(errs...)
}

func all(Move) bool { return true }

// reachable returns the states that moves can lead to. It counts the first
// state only when asked, or when a move leads back to it.
func (f Flow) reachable(from string, allowed func(Move) bool, countFirst bool) map[string]bool {
	seen := map[string]bool{from: countFirst}
	for next := []string{from}; len(next) > 0; next = next[1:] {
		for _, m := range f.From(next[0]) {
			if allowed(m) && !seen[m.To] {
				seen[m.To] = true
				next = append(next, m.To)
			}
		}
	}
	return seen
}
