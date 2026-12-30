package finance

import (
	"errors"
	"math/big"
	"strings"
)

// AmountDecimalPlaces is how many places an amount this package writes has.
// The tables hold amounts as numeric(19,4), so four places is every digit
// they keep and no more; writing the same number the same way every time
// also means two syncs of an unchanged transaction compare equal as text.
const AmountDecimalPlaces = 4

// QuantityDecimalPlaces is how many places a quantity or a unit price this
// package writes has, matching the numeric(24,8) the tables hold them as:
// fractional shares and coins go to eight places.
const QuantityDecimalPlaces = 8

// RateDecimalPlaces is how many places an exchange rate this package writes
// has, matching the numeric(20,10) the exchange rate table holds. The ECB
// publishes at most six significant digits, so ten places loses nothing
// from a rate and keeps a cross rate between two small currencies exact
// enough that converting a large amount does not drift by a cent.
const RateDecimalPlaces = 10

// parseDecimal reads a decimal written the way a person or a provider's
// string field writes one: an optional sign, digits, and an optional
// fraction. No exponent and no thousands separators, because a provider
// that sends those has changed its format and a silent misreading of an
// amount is worse than a failed sync.
func parseDecimal(text string) (*big.Rat, error) {
	text = strings.TrimSpace(text)
	digits := strings.TrimLeft(text, "+-")
	if len(text)-len(digits) > 1 {
		return nil, errors.New("finance: not a decimal: more than one sign")
	}
	whole, fraction, hasPoint := strings.Cut(digits, ".")
	if whole == "" || !IsAllDigits(whole) || (hasPoint && (fraction == "" || !IsAllDigits(fraction))) {
		return nil, errors.New("finance: not a decimal")
	}
	// Longer than any amount or rate anybody has, and short enough that a
	// hostile provider cannot make this allocate.
	if len(digits) > 64 {
		return nil, errors.New("finance: not a decimal: too long")
	}
	decimalValue, isParsed := new(big.Rat).SetString(text)
	if !isParsed {
		return nil, errors.New("finance: not a decimal")
	}
	return decimalValue, nil
}

// FormatDecimal writes a value with a fixed number of places. big.Rat
// rounds the last digit to nearest with halves away from zero, which is
// the rounding people do by hand and the one a bank statement shows.
func FormatDecimal(decimalValue *big.Rat, places int) string {
	return decimalValue.FloatString(places)
}

// ParseAmount reads an amount or a rate as parseDecimal does, for a caller
// that does arithmetic on amounts (the budget pace) and must not do it in
// floating point.
func ParseAmount(text string) (*big.Rat, error) {
	return parseDecimal(text)
}

// FormatAmount writes a value as an amount, with AmountDecimalPlaces
// places.
func FormatAmount(amountValue *big.Rat) string {
	return FormatDecimal(amountValue, AmountDecimalPlaces)
}

// CanonicalAmount writes an amount with exactly AmountDecimalPlaces places,
// so "12.5" becomes "12.5000".
func CanonicalAmount(amount string) (string, error) {
	amountValue, err := parseDecimal(amount)
	if err != nil {
		return "", err
	}
	return FormatDecimal(amountValue, AmountDecimalPlaces), nil
}

// CanonicalQuantity writes a quantity or a unit price with exactly
// QuantityDecimalPlaces places.
func CanonicalQuantity(quantity string) (string, error) {
	quantityValue, err := parseDecimal(quantity)
	if err != nil {
		return "", err
	}
	return FormatDecimal(quantityValue, QuantityDecimalPlaces), nil
}

func IsAllDigits(text string) bool {
	for _, character := range text {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}
