package contracts

import (
	"time"

	"github.com/ziyan/teanode/internal/models"
)

// SharedFinanceAccountView is somebody else's finance account as the level it
// is shared at shows it. Everything here is shown at every level; spending and
// transactions are read with ListSharedFinanceSpending and
// ListSharedFinanceTransactions.
type SharedFinanceAccountView struct {
	FinanceAccountID string `json:"financeAccountId"`

	OwnerUserID   string `json:"ownerUserId"`
	OwnerUsername string `json:"ownerUsername"`
	OwnerName     string `json:"ownerName"`

	// balance, spending or transactions: the highest level that reaches the
	// caller.
	FinanceShareLevel string `json:"financeShareLevel"`

	AccountName  string                    `json:"accountName"`
	AccountMask  string                    `json:"accountMask,omitempty" graphapi:"nullable"`
	AccountKind  models.FinanceAccountKind `json:"accountKind"`
	CurrencyCode string                    `json:"currencyCode"`

	// CurrentBalance is as the provider reports it, in the account's own
	// currency, and BalanceAt the day of it; empty when it does not say.
	CurrentBalance string     `json:"currentBalance,omitempty" graphapi:"nullable"`
	BalanceAt      *time.Time `json:"balanceAt,omitempty" graphapi:"nullable"`

	// CreditUsage is what a credit card owes against its limit; null for any
	// other account and for a credit line from an imported statement.
	CreditUsage *SharedCreditUsageView `json:"creditUsage" graphapi:"nullable"`
}

// SharedCreditUsageView is what a shared credit card owes against its credit
// limit, in the card's own currency.
type SharedCreditUsageView struct {
	// OwedAmount is never negative: a card paid past its balance owes
	// nothing. Empty when the provider gave no balance.
	OwedAmount string `json:"owedAmount,omitempty" graphapi:"nullable"`

	// CreditLimitAmount is the limit usage is measured against, and
	// CreditLimitSource where it comes from: the provider, or derived as what
	// is owed plus the credit still available.
	CreditLimitAmount string                   `json:"creditLimitAmount,omitempty" graphapi:"nullable"`
	CreditLimitSource models.CreditLimitSource `json:"creditLimitSource"`

	// UsageShare is OwedAmount over CreditLimitAmount, 0.25 for a quarter of
	// the credit used; empty when either is unknown.
	UsageShare *float64 `json:"usageShare,omitempty" graphapi:"nullable"`
}
