package cmd

import (
	"math/big"
	"strconv"
	"strings"
)

// currencyMinorUnits is how many decimal places a currency is written
// with, where ISO 4217 says other than two.
var currencyMinorUnits = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0,
	"RWF": 0, "UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
}

// CurrencyPlaces returns the number of decimal places used for an amount.
func CurrencyPlaces(currencyCode string) int {
	places, isListed := currencyMinorUnits[strings.ToUpper(currencyCode)]
	if !isListed {
		places = 2
	}
	return places
}

// Money is an amount with its currency, as a person reads it: rounded to
// the places the currency is written with, two for most and none for the
// yen. A converted total carries more places than that, which read as
// noise in a column; --json keeps them all.
func Money(amount, currencyCode string) string {
	if amount == "" {
		return ""
	}
	places := CurrencyPlaces(currencyCode)
	written := amount
	if value, isNumber := new(big.Rat).SetString(amount); isNumber {
		// Halves round away from zero, as the amounts are stored.
		written = value.FloatString(places)
		if strings.Trim(written, "-0.") == "" {
			written = strings.TrimPrefix(written, "-")
		}
	}
	if currencyCode == "" {
		return written
	}
	return written + " " + currencyCode
}

// UsageShareWords is a share of a credit limit as a percent, "34%";
// empty when it is not known.
func UsageShareWords(usageShare *float64) string {
	if usageShare == nil {
		return ""
	}
	return strconv.FormatFloat(*usageShare*100, 'f', 0, 64) + "%"
}

// FinanceAccountWords is an account as one cell: its name and, when it has
// one, its mask.
func FinanceAccountWords(accountName, accountMask string) string {
	if accountMask == "" {
		return accountName
	}
	return accountName + " ••" + accountMask
}
