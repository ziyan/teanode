package cmd

import (
	"testing"
)

// Amounts read as money: the places the currency is written with, halves
// away from zero, none for the yen.
func TestFinanceMoney(test *testing.T) {
	test.Parallel()
	for _, example := range []struct{ amount, currencyCode, wanted string }{
		{"-42.1700", "USD", "-42.17 USD"},
		{"18000", "USD", "18000.00 USD"},
		{"15599.272", "EUR", "15599.27 EUR"},
		{"139286.605", "USD", "139286.61 USD"},
		{"0.1250", "USD", "0.13 USD"},
		{"-0.001", "USD", "0.00 USD"},
		{"1500.4", "JPY", "1500 JPY"},
		{"12.3456", "KWD", "12.346 KWD"},
		{"5.5", "", "5.50"},
		{"", "USD", ""},
	} {
		if have := Money(example.amount, example.currencyCode); have != example.wanted {
			test.Errorf("%q %s: %q, not %q", example.amount, example.currencyCode, have, example.wanted)
		}
	}
}
