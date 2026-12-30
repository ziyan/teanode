package agent

import (
	"context"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/memoryjobs"
	"github.com/ziyan/teanode/internal/models"
)

func spentDreamBudget() *dreamBudget {
	return newDreamBudget(config.Default(), &models.Agent{DailyTokens: 1}, 1)
}

func dreamDigestCompletion(record *models.AgentDream, budget *dreamBudget, mutex *sync.Mutex) memoryjobs.DigestCompletion {
	return memoryjobs.DreamDigestCompletion(record, budget, mutex)
}

func (self *Agent) digestBatch(ctx context.Context, run *Run, documents []*models.AgentDocument, budget *dreamBudget, coarse bool, complete memoryjobs.DigestCompletion) (int, bool) {
	return self.memory.DigestBatch(ctx, self.dreamRun(run), documents, budget, coarse, complete)
}

func (self *Agent) dreamDigest(ctx context.Context, run *Run, record *models.AgentDream, budget *dreamBudget) {
	self.memory.DreamDigest(ctx, self.dreamRun(run), record, budget)
}

func (self *Agent) dreamQuietHalf(ctx context.Context, run *Run, record *models.AgentDream, now time.Time) {
	self.memory.DreamQuietHalf(ctx, self.dreamRun(run), record, now)
}

func (self *Agent) dreamForgetSaidTwice(ctx context.Context, run *Run, record *models.AgentDream) {
	self.memory.DreamForgetSaidTwice(ctx, self.dreamRun(run), record)
}

func (self *Agent) dreamRecordLinks(ctx context.Context, run *Run) memoryjobs.RecordLinkCount {
	return self.memory.DreamRecordLinks(ctx, self.dreamRun(run))
}

func (self *Agent) canAnswerFromMemory(ctx context.Context, run *Run, budget *dreamBudget, question string) memoryjobs.RehearsalOutcome {
	return self.newMemoryJobs().CanAnswerFromMemory(ctx, self.dreamRun(run), budget, question)
}

func (self *Agent) givingUpOn(ctx context.Context, run *Run, documents []*models.AgentDocument) bool {
	return self.memory.GivingUpOn(ctx, self.dreamRun(run), documents)
}

func markRead(ctx context.Context, run *Run, documents []*models.AgentDocument) {
	memoryjobs.MarkRead(ctx, &memoryjobs.DreamRun{Database: run.Database, CompletionTimeout: jobCompletionTimeout}, documents)
}

func completeDigestWithoutFacts(ctx context.Context, run *Run, documents []*models.AgentDocument, complete memoryjobs.DigestCompletion) bool {
	return memoryjobs.CompleteDigestWithoutFacts(ctx, &memoryjobs.DreamRun{Database: run.Database, CompletionTimeout: jobCompletionTimeout}, documents, complete)
}

const splitAbove = memoryjobs.SplitAbove
const declinedByDefault = memoryjobs.DeclinedByDefault

func (self *Agent) dreamAttachments(ctx context.Context, run *Run, budget *dreamBudget) {
	self.memory.DreamAttachments(ctx, self.dreamRun(run), budget)
}

func (self *Agent) dreamConsolidate(ctx context.Context, run *Run, record *models.AgentDream, budget *dreamBudget) {
	self.memory.DreamConsolidate(ctx, self.dreamRun(run), record, budget)
}

func (self *Agent) consolidatePage(ctx context.Context, run *Run, record *models.AgentDream, page *models.AgentNode, budget *dreamBudget) bool {
	return self.memory.ConsolidatePage(ctx, self.dreamRun(run), record, page, budget)
}

func (self *Agent) dreamSplit(ctx context.Context, run *Run, record *models.AgentDream, budget *dreamBudget) {
	self.memory.DreamSplit(ctx, self.dreamRun(run), record, budget)
}

func (self *Agent) splitPage(ctx context.Context, run *Run, budget *dreamBudget, page *models.AgentNode) (int, error) {
	return self.memory.SplitPage(ctx, self.dreamRun(run), budget, page)
}

func declineAttachments(ctx context.Context, run *Run, documentIds []string, reason string) {
	memoryjobs.DeclineAttachments(ctx, &memoryjobs.DreamRun{Database: run.Database, CompletionTimeout: jobCompletionTimeout}, documentIds, reason)
}

type whatWasFiled = memoryjobs.Filing

func (self *Agent) fileWhatWasLearned(ctx context.Context, run *Run, answer *RememberAnswer, theirWords map[string]bool, evidenceKind models.EvidenceKind, shown map[string]string, finish func(tx db.Transaction, filed whatWasFiled) error) (whatWasFiled, error) {
	return self.memory.File(ctx, self.memoryRun(run), answer, theirWords, evidenceKind, shown, nil, finish)
}

func newDreamBudget(configuration *config.Configuration, agent *models.Agent, spentToday int64) *dreamBudget {
	return memoryjobs.NewDreamBudget(configuration, agent, spentToday)
}
