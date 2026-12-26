package sample

import (
	"slices"
	"testing"

	"github.com/yktechstash/close-the-books-agent/internal/check"
)

// The check must find every planted mistake and raise no false alarms.
func TestCheckFindsExactlyThePlantedMistakes(t *testing.T) {
	for _, c := range Firm() {
		r, err := check.Run(c.Month)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range r.Exceptions {
			got = append(got, e.Problem())
		}
		slices.Sort(got)
		want := slices.Sorted(slices.Values(c.Want))
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", c.Month.Client, got, want)
		}
		for _, e := range r.Exceptions {
			if e.Fix != nil {
				c.Month.Entries = e.Fix.Apply(c.Month.Entries)
			}
		}
		if r, _ = check.Run(c.Month); r.Difference != 0 {
			t.Errorf("%s: still %s off after every fix", c.Month.Client, r.Difference)
		}
		if len(r.InTransit) == 0 {
			t.Errorf("%s: the sample should have money in transit", c.Month.Client)
		}
	}
}

func TestSampleHasTwinSales(t *testing.T) {
	items := Firm()[0].Month.Items
	if a, b := items[4], items[5]; a.Gross != b.Gross || !a.Created.Equal(b.Created) || a.Reference == b.Reference {
		t.Errorf("sales 5 and 6 should be twins with different invoices, got %+v and %+v", a, b)
	}
}
