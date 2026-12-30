package agent

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/budget"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance/rates"
	"github.com/ziyan/teanode/internal/models"
)

// exchangeRateFetcher is the fetcher budgets convert with.
func (self *Agent) exchangeRateFetcher() *rates.Fetcher {
	if self.exchangeRates != nil {
		return self.exchangeRates
	}
	return rates.Shared(self.settings.Database)
}

// noteBudgetCandidates writes the budget alert candidates a sync gave rise
// to: for each spending category of this month that crossed eighty percent
// of its budget, became at_risk or went over, and for each savings target
// that fell behind. Each crossing is written once, and a less severe one
// after a more severe one of the same month not at all; a muted spending
// category, or budget alerts muted altogether, writes nothing.
func (self *Agent) noteBudgetCandidates(ctx context.Context, run *Run, now time.Time) error {
	if !run.Agent.Active() || !run.Agent.IsAlertsEnabled {
		return nil
	}
	local := now.In(Location(run.Owner))
	today := local.Format(time.DateOnly)
	agentId := run.Agent.ID
	// The rates are brought up to date before the transaction opens, and
	// the computation inside it converts with what is stored: an ECB that
	// does not answer must not hold the transaction open while it waits.
	ensureRatesOutsideTransaction(ctx, run.Database(), self.exchangeRateFetcher(), agentId, today)
	return run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		mutes, err := tx.ListAgentAlertMutes(agentId)
		if err != nil {
			return err
		}
		if mutedBy(mutes, &alertFacts{kinds: []string{models.AlertKindBudget}}) != nil {
			return nil
		}

		isWritten, err := budget.NoteCandidates(ctx, tx, agentId, local, func(spendingCategoryId string) bool {
			return mutedBy(mutes, &alertFacts{spendingCategoryId: spendingCategoryId}) != nil
		})
		if err != nil {
			return err
		}
		if !isWritten {
			return nil
		}
		return queueAlert(tx, agentId, false, now)
	})
}

// ensureRatesOutsideTransaction brings the stored exchange rates up to
// today, outside any transaction, when the agent's finance accounts,
// budgets and savings targets are in more than one currency; an agent
// whose money is all in one never fetches. A fetch that fails is logged,
// and the computation that follows converts with what is stored, leaving
// what it cannot convert reported as unconverted.
func ensureRatesOutsideTransaction(ctx context.Context, database db.Database, fetcher *rates.Fetcher, agentId, today string) {
	if fetcher == nil {
		return
	}
	isCurrencyCode := map[string]bool{}
	if err := database.TransactionContext(ctx, func(tx db.Transaction) error {
		financeAccounts, err := tx.ListFinanceAccounts(agentId, "")
		if err != nil {
			return err
		}
		for _, financeAccount := range financeAccounts {
			isCurrencyCode[financeAccount.CurrencyCode] = true
		}
		budgets, err := tx.ListBudgets(agentId)
		if err != nil {
			return err
		}
		for _, budget := range budgets {
			isCurrencyCode[budget.CurrencyCode] = true
		}
		savingsTargets, err := tx.ListSavingsTargets(agentId)
		if err != nil {
			return err
		}
		for _, savingsTarget := range savingsTargets {
			isCurrencyCode[savingsTarget.CurrencyCode] = true
		}
		return nil
	}); err != nil {
		log.Warningf("cannot tell which currencies agent %q uses to bring the exchange rates up to date: %s", agentId, err)
		return
	}
	if len(isCurrencyCode) < 2 {
		return
	}
	if err := fetcher.EnsureRates(ctx, today); err != nil {
		log.Warningf("cannot bring the exchange rates up to %s, converting with what is stored: %s", today, err)
	}
}
