package finance

// currencyMinorUnits is how many places a currency's amounts have where
// that is not two (ISO 4217). An amount with more places than its currency
// has was misread, or is not an amount of that currency.
var currencyMinorUnits = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0, "RWF": 0,
	"UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
}

// CurrencyMinorUnits is how many places an amount in the currency has.
func CurrencyMinorUnits(currencyCode string) int {
	if places, isKnown := currencyMinorUnits[currencyCode]; isKnown {
		return places
	}
	return 2
}
