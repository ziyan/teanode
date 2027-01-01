package finance

import (
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance/rates"
)

func SetProvidersForTest(linker financeLinker, claimer financeClaimer) {
	financeRatesFetcher = func(db.Database) *rates.Fetcher { return nil }
	newFinanceLinker = func(*config.Configuration) (financeLinker, error) { return linker, nil }
	newFinanceClaimer = func() financeClaimer { return claimer }
}

var (
	ErrFinanceNotOffered   = errFinanceNotOffered
	ErrFinanceSourceExists = errFinanceSourceExists
	FinanceSourcesOf       = financeSourcesOf
	IsNothingImported      = isNothingImported
	OutcomeReason          = outcomeReason
	ImportOutcome          = importOutcome
	ProposeSpendingRules   = proposeSpendingRules
	PlaceSpendingRules     = placeSpendingRules
)

const (
	MaximumCategorizedTransactionCount = maximumCategorizedTransactionCount
	MaximumSpendingRuleProposalCount   = maximumSpendingRuleProposalCount
)
