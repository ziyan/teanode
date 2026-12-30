package finance

import (
	"encoding/json"
	"errors"
	"math/big"
	"strconv"
	"strings"

	financemodel "github.com/ziyan/teanode/internal/models/finance"
)

// parseJsonNumber reads a number out of a JSON document exactly, which a
// float64 cannot do: 0.1 has no binary representation, and an amount that
// went through one comes out as 0.1000000000000000055511151231257827.
//
// JSON allows an exponent, and a provider whose encoder writes small values
// as 1e-05 is within its rights, so one is accepted here where
// parseDecimal refuses it; but only a small one, because big.Rat will
// happily try to build 1e999999999.
func parseJsonNumber(number json.Number) (*big.Rat, error) {
	text := strings.TrimSpace(number.String())
	if text == "" {
		return nil, errors.New("finance: no number")
	}
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(text), "e")
	if hasExponent {
		exponentValue, err := strconv.Atoi(exponent)
		if err != nil || exponentValue > 20 || exponentValue < -20 {
			return nil, errors.New("finance: not a usable number")
		}
	}
	if _, err := parseDecimal(mantissa); err != nil {
		return nil, err
	}
	decimalValue, isParsed := new(big.Rat).SetString(text)
	if !isParsed {
		return nil, errors.New("finance: not a number")
	}
	return decimalValue, nil
}

// negatedJsonAmount turns one of Plaid's amounts, where positive is money
// leaving the account, into this program's, where negative is.
func negatedJsonAmount(number json.Number) (string, error) {
	amountValue, err := parseJsonNumber(number)
	if err != nil {
		return "", err
	}
	return financemodel.FormatDecimal(amountValue.Neg(amountValue), AmountDecimalPlaces), nil
}

// canonicalJsonAmount is a JSON number written as an amount, unchanged in
// sign, or empty when the provider sent none.
func canonicalJsonAmount(number json.Number) (string, error) {
	if number == "" {
		return "", nil
	}
	amountValue, err := parseJsonNumber(number)
	if err != nil {
		return "", err
	}
	return financemodel.FormatDecimal(amountValue, AmountDecimalPlaces), nil
}

// canonicalJsonQuantity is a JSON number written as a quantity or a unit
// price, or empty when the provider sent none.
func canonicalJsonQuantity(number json.Number) (string, error) {
	if number == "" {
		return "", nil
	}
	quantityValue, err := parseJsonNumber(number)
	if err != nil {
		return "", err
	}
	return financemodel.FormatDecimal(quantityValue, QuantityDecimalPlaces), nil
}
