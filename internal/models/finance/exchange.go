package finance

import (
	"errors"
	"math/big"
)

// EuroCurrencyCode is the currency the ECB's rates are quoted against. It
// has no row of its own: its rate is one, always.
const EuroCurrencyCode = "EUR"

// ErrNoExchangeRate is a currency with no rate: the ECB does not publish
// it (most currencies, and every cryptocurrency), or not for the day
// asked. An amount in it is reported unconverted rather than guessed.
type ErrNoExchangeRate struct {
	CurrencyCode string
}

func (self *ErrNoExchangeRate) Error() string {
	return "finance: no exchange rate for " + self.CurrencyCode
}

// CrossRate is what one unit of the from currency buys in the to currency,
// given what one euro buys in each: the ratio of the two, written with
// RateDecimalPlaces places, halves rounded away from zero.
func CrossRate(fromEuroRate, toEuroRate string) (string, error) {
	fromValue, err := parseDecimal(fromEuroRate)
	if err != nil {
		return "", err
	}
	toValue, err := parseDecimal(toEuroRate)
	if err != nil {
		return "", err
	}
	if fromValue.Sign() <= 0 || toValue.Sign() <= 0 {
		return "", errors.New("finance: an exchange rate must be positive")
	}
	return FormatDecimal(new(big.Rat).Quo(toValue, fromValue), RateDecimalPlaces), nil
}
