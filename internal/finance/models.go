package finance

import (
	"math/big"

	financemodel "github.com/ziyan/teanode/internal/models/finance"
)

// Providers and their callers use the same records as the database.
type (
	ErrNoExchangeRate    = financemodel.ErrNoExchangeRate
	ProviderKind         = financemodel.ProviderKind
	Account              = financemodel.Account
	Transaction          = financemodel.Transaction
	Security             = financemodel.Security
	Holding              = financemodel.Holding
	Trade                = financemodel.Trade
	SyncResult           = financemodel.SyncResult
	ReceiptMatchCoverage = financemodel.ReceiptMatchCoverage
)

const (
	AmountDecimalPlaces                 = financemodel.AmountDecimalPlaces
	QuantityDecimalPlaces               = financemodel.QuantityDecimalPlaces
	EuroCurrencyCode                    = financemodel.EuroCurrencyCode
	ProviderKindPlaid                   = financemodel.ProviderKindPlaid
	ProviderKindSimpleFIN               = financemodel.ProviderKindSimpleFIN
	AccountKindDepository               = financemodel.AccountKindDepository
	AccountKindCredit                   = financemodel.AccountKindCredit
	AccountKindLoan                     = financemodel.AccountKindLoan
	AccountKindInvestment               = financemodel.AccountKindInvestment
	AccountKindOther                    = financemodel.AccountKindOther
	SecurityKindCash                    = financemodel.SecurityKindCash
	SecurityKindCryptocurrency          = financemodel.SecurityKindCryptocurrency
	SecurityKindDerivative              = financemodel.SecurityKindDerivative
	SecurityKindEquity                  = financemodel.SecurityKindEquity
	SecurityKindETF                     = financemodel.SecurityKindETF
	SecurityKindFixedIncome             = financemodel.SecurityKindFixedIncome
	SecurityKindLoan                    = financemodel.SecurityKindLoan
	SecurityKindMutualFund              = financemodel.SecurityKindMutualFund
	SecurityKindOther                   = financemodel.SecurityKindOther
	TradeKindBuy                        = financemodel.TradeKindBuy
	TradeKindSell                       = financemodel.TradeKindSell
	TradeKindCancel                     = financemodel.TradeKindCancel
	TradeKindTransfer                   = financemodel.TradeKindTransfer
	SpendingCategoryIncome              = financemodel.SpendingCategoryIncome
	SpendingCategoryGroceries           = financemodel.SpendingCategoryGroceries
	SpendingCategoryDining              = financemodel.SpendingCategoryDining
	SpendingCategoryTransport           = financemodel.SpendingCategoryTransport
	SpendingCategoryShopping            = financemodel.SpendingCategoryShopping
	SpendingCategoryLoans               = financemodel.SpendingCategoryLoans
	SpendingCategoryOther               = financemodel.SpendingCategoryOther
	SpendingCategoryTransfer            = financemodel.SpendingCategoryTransfer
	ProviderCategoryMappingVersion      = financemodel.ProviderCategoryMappingVersion
	ProviderKindStatement               = financemodel.ProviderKindStatement
	StatementCategoryPrefix             = financemodel.StatementCategoryPrefix
	StatementCategoryPrimaryCreditCard  = financemodel.StatementCategoryPrimaryCreditCard
	StatementCategoryPrimaryBankAccount = financemodel.StatementCategoryPrimaryBankAccount
	StatementPersonAccountNameField     = financemodel.StatementPersonAccountNameField
	StatementPersonAccountMaskField     = financemodel.StatementPersonAccountMaskField
)

func parseDecimal(text string) (*big.Rat, error) {
	return financemodel.ParseAmount(text)
}

func CurrencyMinorUnits(currencyCode string) int {
	return financemodel.CurrencyMinorUnits(currencyCode)
}

func ParseAmount(text string) (*big.Rat, error) {
	return financemodel.ParseAmount(text)
}

func FormatAmount(amountValue *big.Rat) string {
	return financemodel.FormatAmount(amountValue)
}

func CanonicalAmount(amount string) (string, error) {
	return financemodel.CanonicalAmount(amount)
}

func CanonicalQuantity(quantity string) (string, error) {
	return financemodel.CanonicalQuantity(quantity)
}

func FormatReceiptAmount(amount, currencyCode string) string {
	return financemodel.FormatReceiptAmount(amount, currencyCode)
}

func MapProviderCategory(primary, detailed string) (spendingCategoryName string, isTransfer bool) {
	return financemodel.MapProviderCategory(primary, detailed)
}
