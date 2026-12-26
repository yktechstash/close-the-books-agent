package money

import (
	"math"
	"testing"
)

func TestFromMinor(t *testing.T) {
	for _, c := range []struct {
		amount   int64
		currency string
		want     Micros
	}{
		{30000, "usd", 300_000_000},
		{-5000, "USD", -50_000_000},
		{500, "JPY", 500_000_000},
	} {
		got, err := FromMinor(c.amount, c.currency)
		if err != nil || got != c.want {
			t.Errorf("FromMinor(%d, %s) = %d, %v; want %d", c.amount, c.currency, got, err, c.want)
		}
	}
	if _, err := FromMinor(1, "XYZ"); err == nil {
		t.Error("an unknown currency was accepted")
	}
	if _, err := FromMinor(math.MaxInt64, "USD"); err == nil {
		t.Error("an overflow was accepted")
	}
}

func TestParseAndString(t *testing.T) {
	for in, want := range map[string]string{
		"388.10": "388.10", "-50": "-50.00", "0.000001": "0.000001", "-0.5": "-0.50", "1200.125": "1200.125",
	} {
		m, err := Parse(in)
		if err != nil || m.String() != want {
			t.Errorf("Parse(%q) = %s, %v; want %s", in, m, err, want)
		}
	}
	for _, bad := range []string{"", "-", ".", "1.", ".5", "1,000", "1e3", "0.0000001", "+1", "--1", "99999999999999"} {
		if m, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) = %s, want an error", bad, m)
		}
	}
}

func TestPostable(t *testing.T) {
	if !Micros(388_100_000).Postable("USD") {
		t.Error("a whole cent was refused")
	}
	if Micros(388_105_000).Postable("USD") {
		t.Error("half a cent was accepted")
	}
	if Micros(500_500_000).Postable("JPY") {
		t.Error("half a yen was accepted")
	}
}
