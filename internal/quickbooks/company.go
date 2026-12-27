package quickbooks

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// Sandbox is where Intuit keeps test companies. Real ones are not supported yet.
const Sandbox = "https://sandbox-quickbooks.api.intuit.com"

// Company is one company in QuickBooks, opened with an access token.
type Company struct {
	Base   string // such as Sandbox
	ID     string
	Access string
}

// get reads one address into out.
func (c Company) get(ctx context.Context, path string, query url.Values, out any) error {
	query.Set("minorversion", "75")
	address := cmp.Or(c.Base, Sandbox) + "/v3/company/" + url.PathEscape(c.ID) + path + "?" + query.Encode()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+c.Access)
	r.Header.Set("Accept", "application/json")
	answer, err := direct.Do(r)
	if err != nil {
		return fmt.Errorf("quickbooks: %w", err)
	}
	defer answer.Body.Close()
	switch answer.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(answer.Body).Decode(out)
	case http.StatusUnauthorized:
		return ErrDisconnected
	}
	said, _ := io.ReadAll(io.LimitReader(answer.Body, 500)) // the status alone is enough to go on
	return fmt.Errorf("quickbooks: %s: %s %s", path, answer.Status, said)
}
