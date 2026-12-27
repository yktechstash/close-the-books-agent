package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Form is a pointer to something the model fills in. Valid says what is wrong with it, because
// not every server holds the model to the schema.
type Form interface{ Valid() error }

// Fill has the model fill in a form about a text. Shape is the JSON schema of
// the form. If the result is not valid, the model hears why and tries once more.
func (m Model) Fill(ctx context.Context, rules, text string, shape map[string]any, form Form) error {
	asked := []message{{"system", rules}, {"user", text}}
	written, err := m.fill(ctx, asked, shape, form)
	if errors.Is(err, errInvalid) {
		asked = append(asked, message{"assistant", written}, message{"user", "That form cannot be used: " + err.Error() + ". Fill it in again."})
		_, err = m.fill(ctx, asked, shape, form)
	}
	return err
}

// fill also returns what the model wrote.
func (m Model) fill(ctx context.Context, asked []message, shape map[string]any, form Form) (string, error) {
	written, err := m.ask(ctx, asked, shape)
	if err != nil {
		return written, err
	}
	// Some models think aloud first, or wrap the form in a code block.
	inside := written[strings.LastIndex(written, "</think>")+1:]
	from, to := strings.Index(inside, "{"), strings.LastIndex(inside, "}")
	if from < 0 || to < from {
		return written, fmt.Errorf("%w: there is no form in it", errInvalid)
	}
	reflect.ValueOf(form).Elem().SetZero() // nothing may stay from an earlier try
	err = json.Unmarshal([]byte(inside[from:to+1]), form)
	if err == nil {
		err = form.Valid()
	}
	if err != nil {
		return written, fmt.Errorf("%w: %w", errInvalid, err)
	}
	return written, nil
}
