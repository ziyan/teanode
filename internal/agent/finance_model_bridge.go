package agent

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/decide"
	"github.com/ziyan/teanode/internal/financejobs"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

const (
	categorizeLongest  = 10 * time.Minute
	categorizeAgain    = time.Minute
	categorizeQuestion = "spending_category"
)

type financeModel struct {
	agent *Agent
	run   *Run
}

func (self financeModel) Ask(ctx context.Context, title, prompt string, pictures []llm.ContentPart, kind models.AgentJobKind, work config.AgentWork, modelName string) (*financejobs.Thought, error) {
	thinking, err := self.agent.thinkingOn(ctx, self.run, title, prompt, pictures, noTools, 1, kind, work, modelName, true, nil)
	if err != nil {
		return nil, err
	}
	return &financejobs.Thought{Conversation: thinking.Conversation, Text: thinking.Text}, nil
}

func (self financeModel) Retitle(ctx context.Context, conversation *models.AgentConversation, title string) {
	self.agent.retitle(ctx, self.run, conversation, title)
}

func (self financeModel) ReceiptModelReady(configuration *config.Configuration) string {
	return self.agent.receiptModelReady(configuration)
}

func (self *Agent) runCategorize(ctx context.Context, run *Run) error {
	err := self.financeJobs().RunCategorize(ctx, self.financeRun(run))
	if errors.Is(err, financejobs.ErrMoreTransactions) {
		return &Deferral{Until: time.Now().Add(categorizeAgain), Reason: "more finance transactions wait to be categorized"}
	}
	return err
}

func readableAmount(amount string) string {
	return financejobs.ReadableAmount(amount)
}

// categorizeModels is what the categorize model resolves to: a decider
// when it names a decision model, and the chat model to ask about what is
// left, when there is one. A variable so a test can hand in a decider that
// answers to order.
var categorizeModels = func(self *Agent, configuration *config.Configuration) (llm.Decider, string) {
	registry := self.settings.Registry
	if registry == nil {
		return nil, ""
	}
	modelSettings := &configuration.Agent.Models
	name := modelSettings.CategorizeModel()
	if name == "" {
		return nil, ""
	}
	if decider, _, err := registry.DecidingFor(name); err == nil {
		// The decider takes the answer where it is sure; for the rest, the
		// chat model the bulk work runs on.
		chatName := modelSettings.ForWork(config.AgentWorkScan)
		if _, _, err := registry.ForModel(chatName); err != nil {
			chatName = ""
		}
		return decider, chatName
	}
	if _, _, err := registry.ForModel(name); err != nil {
		log.Warningf("the categorize model %q is neither a decision model nor a chat model: %s", name, err)
		return nil, ""
	}
	return nil, name
}

func (self financeModel) Categorize(ctx context.Context, configuration *config.Configuration, lines []string, instructions string, choices map[string]string) ([]financejobs.CategoryDecision, string, error) {
	decider, chatModelName := categorizeModels(self.agent, configuration)
	if chatModelName != "" && !self.agent.canThink(configuration) {
		chatModelName = ""
	}
	if decider == nil {
		return nil, chatModelName, nil
	}
	// The decision service reports no token usage. Check the budget before
	// the batch, as the chat path does before each turn.
	if err := self.run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		return RequireBudget(tx, configuration, self.run.Agent, self.run.Owner, time.Now())
	}); err != nil {
		return nil, "", err
	}
	decisions := make([]financejobs.CategoryDecision, len(lines))
	gate := make(chan struct{}, decidersAtOnce)
	var waiting sync.WaitGroup
	for index, line := range lines {
		waiting.Add(1)
		go func() {
			defer deferutil.Recover()
			defer waiting.Done()
			gate <- struct{}{}
			defer func() { <-gate }()
			if ctx.Err() != nil {
				return
			}
			answers, err := decider.Decide(ctx, line, map[string]decide.Question{
				categorizeQuestion: {Instructions: instructions, Choices: choices},
			})
			if err != nil {
				decisions[index].Err = err
				return
			}
			answer := answers[categorizeQuestion]
			decisions[index].Answer = &answer
		}()
	}
	waiting.Wait()
	return decisions, chatModelName, nil
}
