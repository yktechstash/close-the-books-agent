// Package flows holds the state machines a firm works with: one for each
// reconciliation, and one for the month end.
package flows

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/check"
	"github.com/yktechstash/close-the-books-agent/internal/flow"
)

//go:embed *.json
var files embed.FS

// Set is everything a firm decides about its states.
type Set struct {
	Books flow.Flow `json:"books"` // each record compared between Stripe and QuickBooks
	Bank  flow.Flow `json:"bank"`  // each payout and deposit compared with the bank
	Month flow.Flow `json:"month"` // the month end as a whole
}

// Default returns the flows for a firm that has not chosen its own.
func Default() (Set, error) { return Named("default") }

// Named returns one of the flows that come with the agent, such as "partner-review".
func Named(name string) (Set, error) {
	file, err := files.ReadFile(name + ".json")
	if err != nil {
		return Set{}, fmt.Errorf("there are no steps called %q", name)
	}
	return Parse(file)
}

// Open reads a firm's file from disk.
func Open(path string) (Set, error) {
	file, err := os.ReadFile(path)
	if err != nil {
		return Set{}, err
	}
	return Parse(file)
}

// Parse reads a firm's file and refuses it if it breaks a safety rule. A
// misspelled setting is refused too, because ignoring it could hide a mistake.
func Parse(file []byte) (Set, error) {
	d := json.NewDecoder(bytes.NewReader(file))
	d.DisallowUnknownFields()
	var s Set
	if err := d.Decode(&s); err != nil {
		return Set{}, err
	}
	if _, err := d.Token(); err != io.EOF {
		return Set{}, errors.New("the file has something after the flows")
	}
	return s, s.Validate()
}

// Validate checks every flow in the set.
func (s Set) Validate() error {
	var errs []error
	for name, err := range map[string]error{
		"books": s.Books.ValidateRecords([]string{flow.Matched, flow.Removed}, problems(false)),
		"bank":  s.Bank.ValidateRecords([]string{flow.Matched, flow.InTransit, flow.Removed}, problems(true)),
		"month": s.Month.ValidateMonth(),
	} {
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
	return errors.Join(errs...)
}

// For returns the flow for the records behind a type of exception.
func (s Set) For(t check.Type) flow.Flow {
	if t.AtBank() {
		return s.Bank
	}
	return s.Books
}

// problems lists the types of exception that belong to one reconciliation.
func problems(atBank bool) []string {
	var out []string
	for _, t := range check.Types {
		if t.AtBank() == atBank {
			out = append(out, string(t))
		}
	}
	return out
}
