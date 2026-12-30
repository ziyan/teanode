package agent

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/decide"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/llm"
)

type countingCategorizer struct {
	callCount atomic.Int32
}

func (self *countingCategorizer) Decide(context.Context, string, map[string]decide.Question) (decide.Answers, error) {
	self.callCount.Add(1)
	return decide.Answers{}, nil
}

func TestCategorizeCallsNeitherModelWhenTheBudgetIsSpent(t *testing.T) {
	for _, path := range []string{"chat", "decision then chat"} {
		t.Run(path, func(t *testing.T) {
			chat := &alertModel{answers: []string{`{"categorizations":[]}`}}
			fixture := newFinanceFixture(t, chat.serve(t).URL)
			fixture.spendingCategoryIdNamed(t, fixture.agent.ID, finance.SpendingCategoryGroceries)
			fixture.applySync(t, &finance.SyncResult{
				Accounts: []finance.Account{inventedAccount()},
				Added:    []finance.Transaction{inventedTransaction("transaction-1", "2030-03-12", "-7.00", "GROCER", "Grocer", "")},
			})
			decider := &countingCategorizer{}
			if path == "decision then chat" {
				original := categorizeModels
				categorizeModels = func(*Agent, *config.Configuration) (llm.Decider, string) {
					return decider, "p:thinker"
				}
				t.Cleanup(func() { categorizeModels = original })
			}

			RecordUsage(fixture.database, fixture.agent.ID, "", "p:thinker", "ask", llm.Usage{PromptTokens: 10})
			fixture.agent.DailyTokens = 10
			_ = fixture.worker.runCategorize(t.Context(), fixture.run())
			if decider.callCount.Load() != 0 || chat.callCount() != 0 {
				t.Fatalf("spent budget allowed %d decisions and %d chat calls", decider.callCount.Load(), chat.callCount())
			}

			fixture.agent.DailyTokens = 100
			if err := fixture.worker.runCategorize(t.Context(), fixture.run()); err != nil {
				t.Fatal(err)
			}
			if chat.callCount() != 1 || (path == "decision then chat" && decider.callCount.Load() != 1) {
				t.Fatalf("with budget available got %d decisions and %d chat calls", decider.callCount.Load(), chat.callCount())
			}
		})
	}
}
