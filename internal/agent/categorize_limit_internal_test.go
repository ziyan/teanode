package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/decide"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// limitedCategorizer answers for one merchant and is out of allowance for the
// rest.
type limitedCategorizer struct {
	answeredMerchant string
	answer           decide.Answer
	until            time.Time
}

func (self *limitedCategorizer) Decide(_ context.Context, state string, questions map[string]decide.Question) (decide.Answers, error) {
	if strings.Contains(state, "merchant: "+self.answeredMerchant) {
		return decide.Answers{categorizeQuestion: self.answer}, nil
	}
	return nil, &llm.LimitError{Provider: "p", Until: self.until, Err: errorprefix.New("agent: rate limit reached")}
}

// A decision model that is out of allowance ends the run with the LimitError,
// so that the job waits for the reset and categorizes the rest then, rather
// than finishing with them uncategorized. What the model placed before it
// refused is kept, and the chat model is not asked in its place.
func TestCategorizeWaitsForTheResetWhenTheModelIsOutOfAllowance(t *testing.T) {
	model := &alertModel{}
	server := model.serve(t)
	fixture := newFinanceFixture(t, server.URL)
	groceriesId := fixture.spendingCategoryIdNamed(t, fixture.agent.ID, finance.SpendingCategoryGroceries)
	fixture.applySync(t, &finance.SyncResult{
		Accounts: []finance.Account{inventedAccount()},
		Added: []finance.Transaction{
			inventedTransaction("transaction-1", "2026-09-21", "-42.17", "CORNER GROCER 0412", "Corner Grocer", ""),
			inventedTransaction("transaction-2", "2026-09-20", "-38.00", "NIGHT OWL DINER", "Night Owl Diner", ""),
		},
	})
	until := time.Now().Add(time.Hour)
	original := categorizeModels
	categorizeModels = func(*Agent, *config.Configuration) (llm.Decider, string) {
		return &limitedCategorizer{answeredMerchant: "Corner Grocer", answer: decide.Answer{Choice: groceriesId, Confidence: 0.9}, until: until}, "p:thinker"
	}
	t.Cleanup(func() { categorizeModels = original })

	err := fixture.worker.runCategorize(t.Context(), fixture.run())
	limit, isLimit := llm.LimitOf(err)
	if !isLimit || !limit.Until.Equal(until) {
		t.Fatalf("the run should end with the LimitError: %v", err)
	}
	written := fixture.transactions(t)
	if written["CORNER GROCER 0412"].SpendingCategoryID != groceriesId {
		t.Fatalf("what the model placed before it refused is kept: %+v", written["CORNER GROCER 0412"])
	}
	if written["NIGHT OWL DINER"].SpendingCategoryID != "" {
		t.Fatalf("the refused one waits: %+v", written["NIGHT OWL DINER"])
	}
	if model.callCount() != 0 {
		t.Fatalf("the chat model is not asked in the place of one out of allowance: %d calls", model.callCount())
	}
}
