package agent

import (
	"context"
	"errors"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/financejobs"
	"github.com/ziyan/teanode/internal/models"
)

var newFinanceProvider = financejobs.NewProvider

func (self financeBridge) Provider(configuration *config.Configuration, providerKind string, location *time.Location) (finance.Provider, error) {
	return newFinanceProvider(configuration, providerKind, location)
}

func (self financeBridge) NextRunOf(source *models.AgentKnowledgeSource, owner *models.User) time.Time {
	return self.agent.nextRunOf(source, owner)
}

func (self financeBridge) MarkSource(ctx context.Context, source *models.AgentKnowledgeSource, cursor map[string]any, failure string, nextRun time.Time) error {
	return self.agent.markSource(ctx, source, cursor, db.SourceCounts{}, false, failure, nextRun)
}

func (self financeBridge) CheckSourceRead(ctx context.Context, source *models.AgentKnowledgeSource) error {
	return self.agent.checkSourceRead(ctx, source)
}

func (self financeBridge) LockSource(tx db.Transaction, source *models.AgentKnowledgeSource) error {
	return lockIngestSource(tx, source)
}

func (self financeBridge) IsSourceChanged(err error) bool {
	return errors.Is(err, errIngestSourceChanged)
}

func (self financeBridge) MatchFollowUpPayments(tx db.Transaction, agentId string, today time.Time) (int, error) {
	return matchFollowUpPayments(tx, agentId, today)
}

func (self financeBridge) NoteBudgetCandidates(ctx context.Context, agentRow *models.Agent, owner *models.User, now time.Time) error {
	return self.agent.noteBudgetCandidates(ctx, &Run{Agent: agentRow, Owner: owner, settings: self.agent.settings}, now)
}

func (self *Agent) runFinanceSync(ctx context.Context, run *Run, source *models.AgentKnowledgeSource) error {
	return self.financeJobs().Sync(ctx, self.financeRun(run), source)
}

func (self *Agent) RepairFinanceLinkToken(ctx context.Context, tx db.Transaction, source *models.AgentKnowledgeSource, newLinker func() (financejobs.Linker, error)) (string, error) {
	return self.financeJobs().RepairLinkToken(ctx, tx, source, newLinker)
}
