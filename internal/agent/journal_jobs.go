package agent

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/journal"
	"github.com/ziyan/teanode/internal/journaljobs"
	"github.com/ziyan/teanode/internal/models"
)

func journalPrompts() journaljobs.Prompts {
	return journaljobs.Prompts{
		PersonName: personName,
		Language: func(agent *models.Agent, owner *models.User) string {
			return languageName(KnowledgeLanguage(agent, owner))
		},
		Fence:  fenced,
		Render: render,
	}
}

func (self *Agent) newJournalJobs(weather journal.WeatherFetcher) *journaljobs.Worker {
	return journaljobs.New(self.settings.Database, &self.waitGroup, journaljobs.Jobs{
		BudgetSpent:  errNothingLeftToSpend,
		OwnerOf:      self.ownerOf,
		Enqueue:      self.Enqueue,
		TakeSweep:    takeSweep,
		SweepRetry:   sweepRetry,
		Weather:      weather,
		PhoneSender:  self.phoneSender,
		NotifyPhones: self.notifyPhones,
		CanWrite: func() bool {
			configuration := self.settings.Configuration()
			return self.settings.Registry != nil && configuration.Agent.Models.ForWork(config.AgentWorkSynthesize) != ""
		},
		ChatNamesOf: chatNamesOf,
	}, journalPrompts())
}

func (self *Agent) journalRun(run *Run) *journaljobs.Run {
	return &journaljobs.Run{Agent: run.Agent, Owner: run.Owner, Database: run.Database,
		Ask: func(ctx context.Context, title, prompt string, work config.AgentWork) (string, error) {
			if err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) error {
				return RequireBudget(transaction, self.settings.Configuration(), run.Agent, run.Owner, time.Now())
			}); err != nil {
				return "", err
			}
			thinking, err := self.oneShot(ctx, run, title, prompt, models.AgentJobJournal, work)
			if err != nil {
				return "", err
			}
			return thinking.Text, nil
		},
	}
}

func (self *Agent) runJournal(ctx context.Context, run *Run) error {
	return self.journals.WriteRequested(ctx, self.journalRun(run))
}

func (self *Agent) dreamJournal(ctx context.Context, run *Run, record *models.AgentDream, budget *dreamBudget) {
	ask := func(ctx context.Context, title, prompt string) (string, error) {
		return self.dreamThinkFor(ctx, run, budget, title, prompt, false, config.AgentWorkSynthesize)
	}
	self.journals.Dream(ctx, self.journalRun(run), record, budget, ask)
}
