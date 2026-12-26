package main

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	out, err := render()
	if err != nil {
		t.Fatal(err)
	}
	page := string(out)
	for _, want := range []string{"Juniper Yoga", "Harbor Coffee", "Needs review", "Fable Print Shop", "Entered twice: sale on invoice 1009"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not contain %q", want)
		}
	}
	if strings.Contains(page, marker) {
		t.Error("the data was not filled in")
	}
}
