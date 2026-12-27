package flows

import (
	"strings"
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/check"
)

func TestShippedFlowsAreSafe(t *testing.T) {
	if _, err := Default(); err != nil {
		t.Error(err)
	}
	s, err := Open("partner-review.json")
	if err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[check.Type]string{
		check.Missing: "Open", check.Unclear: "Waiting for client", check.NotReceived: "Lost",
	} {
		if got, err := s.For(kind).Check("To check", string(kind)); got != want || err != nil {
			t.Errorf("%s leads to %q, want %q (%v)", kind, got, want, err)
		}
	}
}

func TestBadFilesAreRefused(t *testing.T) {
	defaultFile, err := files.ReadFile("default.json")
	if err != nil {
		t.Fatal(err)
	}
	for want, change := range map[string][2]string{
		"unknown field":                    {`"needs"`, `"neds"`},
		"must need a note":                 {`, "needs": ["note"]`, ``},
		`books: on_check must say where`:   {`"matched": "Matched", `, ``},
		`unknown result: "not_received"`:   {`"matched": "Matched"`, `"matched": "Matched", "not_received": "Needs review"`},
		`sends "exception" to "Dismissed"`: {`"exception": "Needs review"`, `"exception": "Dismissed"`},
		"month: ":                          {`"to": "Closed"`, `"to": "Reviewing"`},
	} {
		file := strings.Replace(string(defaultFile), change[0], change[1], 1)
		if _, err := Parse([]byte(file)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want a refusal with %q, got %v", want, err)
		}
	}
	if _, err := Parse(append(defaultFile[:len(defaultFile):len(defaultFile)], "{}"...)); err == nil {
		t.Error("a file with two sets should be refused")
	}
}
