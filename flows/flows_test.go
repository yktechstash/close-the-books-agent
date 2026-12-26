package flows

import (
	"strings"
	"testing"
)

func TestShippedFlowsAreSafe(t *testing.T) {
	if _, err := Default(); err != nil {
		t.Error(err)
	}
}

func TestBadFilesAreRefused(t *testing.T) {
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
