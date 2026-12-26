// Package money holds exact amounts, stored as whole millionths of a currency unit.
package money

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Micros is an amount in millionths of a currency unit, so $300.00 is 300,000,000.
type Micros int64

const unit = 1_000_000

// FromMinor converts an amount in Stripe's smallest unit, such as cents.
func FromMinor(amount int64, currency string) (Micros, error) {
	per, err := microsPerMinor(currency)
	if err != nil {
		return 0, err
	}
	if amount > math.MaxInt64/per || amount < math.MinInt64/per {
		return 0, fmt.Errorf("amount %d %s is too large", amount, currency)
	}
	return Micros(amount * per), nil
}

// Parse reads a plain decimal such as "-388.10". It rejects anything finer than a micro.
func Parse(s string) (Micros, error) {
	digits, negative := strings.CutPrefix(s, "-")
	whole, frac, hasPoint := strings.Cut(digits, ".")
	if !allDigits(whole) || (hasPoint && !allDigits(frac)) || len(frac) > 6 {
		return 0, fmt.Errorf("%q is not a decimal amount", s)
	}
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", 6-len(frac)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is too large", s)
	}
	if negative {
		n = -n
	}
	return Micros(n), nil
}

// Postable reports whether the amount can be written to the books without rounding.
func (m Micros) Postable(currency string) bool {
	per, err := microsPerMinor(currency)
	return err == nil && int64(m)%per == 0
}

// Abs returns the amount without its sign.
func (m Micros) Abs() Micros {
	if m < 0 {
		return -m
	}
	return m
}

// String shows at least two decimals, and more only when they are needed.
func (m Micros) String() string {
	sign, n := "", uint64(m)
	if m < 0 {
		sign, n = "-", -n
	}
	frac := strings.TrimRight(fmt.Sprintf("%06d", n%unit), "0")
	for len(frac) < 2 {
		frac += "0"
	}
	return fmt.Sprintf("%s%d.%s", sign, n/unit, frac)
}

// microsPerMinor covers the supported currencies. Others are refused, because
// guessing the smallest unit would silently change an amount.
func microsPerMinor(currency string) (int64, error) {
	switch strings.ToUpper(currency) {
	case "USD", "EUR", "GBP", "CAD", "AUD", "SGD", "AED":
		return unit / 100, nil
	case "JPY", "KRW":
		return unit, nil
	}
	return 0, fmt.Errorf("currency %q is not supported", currency)
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
