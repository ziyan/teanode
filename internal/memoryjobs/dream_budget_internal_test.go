package memoryjobs

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// A night has no share of the day of its own: the daily limit is what
// binds it, less what the day has already spent in conversation and in
// earlier nights.
func TestANightGetsWhatTheDailyLimitHasLeft(t *testing.T) {
	t.Parallel()
	configuration := config.Default()
	configuration.Agent.Limits.DailyTokensPerAgent = 200000
	agent := &models.Agent{}

	first := NewDreamBudget(configuration, agent, 0)
	if first.allowed != 200000 {
		t.Fatalf("the first night of the day has the whole limit: %d", first.allowed)
	}
	second := NewDreamBudget(configuration, agent, 150000)
	if second.allowed != 50000 {
		t.Fatalf("the second has what the day left: %d", second.allowed)
	}
	if !second.Left() {
		t.Fatal("and may still spend it")
	}
	// A day with nothing left has nothing, which is not the same number as
	// a night nothing caps.
	third := NewDreamBudget(configuration, agent, 200000)
	if third.Left() {
		t.Fatal("a night on a day that is spent may not call a model")
	}
	// And a deployment that caps nothing still caps nothing, however much
	// the day has spent.
	free := config.Default()
	free.Agent.Limits.DailyTokensPerAgent = 0
	if uncapped := NewDreamBudget(free, agent, 500000); !uncapped.Left() {
		t.Fatal("no daily limit still means no cap")
	}

	// An agent's own limit is what binds where the operator set one.
	own := NewDreamBudget(configuration, &models.Agent{DailyTokens: 10000}, 1000)
	if own.allowed != 9000 {
		t.Fatalf("the person's own limit binds first: %d", own.allowed)
	}
}

// Three batches reading at once cannot each be told the whole remainder
// is free.
//
// The check and the spending used to be two steps with a model call
// between them, so every batch in flight was answered from the same
// number and the night spent as many times its allowance as it had
// batches running. A call claims an estimate before it is made and
// corrects it with what it really cost when it comes back.
func TestConcurrentCallsCannotEachSpendTheRemainder(t *testing.T) {
	t.Parallel()
	budget := &DreamBudget{allowed: 2 * dreamCallEstimate}

	var granted int
	var mutex sync.Mutex
	var group sync.WaitGroup
	for range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			if !budget.Reserve() {
				return
			}
			func() {
				mutex.Lock()
				defer mutex.Unlock()
				granted++
			}()
		}()
	}
	group.Wait()
	if granted != 2 {
		t.Fatalf("two estimates fit in two estimates' worth of budget, not %d", granted)
	}

	// What they really cost replaces what they were assumed to cost, so
	// a night of cheap calls is not stopped by its own estimates.
	budget.Settle(llm.Usage{PromptTokens: 100, CompletionTokens: 20})
	budget.Settle(llm.Usage{PromptTokens: 100, CompletionTokens: 20})
	if budget.spent != 240 || budget.reserved != 0 {
		t.Fatalf("spent %d with %d still reserved", budget.spent, budget.reserved)
	}
	if !budget.Left() {
		t.Fatal("and the night reads on")
	}
}

// A night whose provider will not bill the account stops, rather than
// asking again for every page, every document and every person left. The
// budget is where it stops, because every stage of the night already asks
// the budget whether to go on.
func TestARefusedAccountEndsTheNight(t *testing.T) {
	t.Parallel()
	budget := &DreamBudget{allowed: 1000000}
	if !budget.Left() {
		t.Fatal("a fresh night has room")
	}
	budget.Refuse()
	if budget.Left() {
		t.Fatal("the night goes on after the provider refused to bill")
	}
	if budget.Reserve() {
		t.Fatal("and it claimed the cost of another call")
	}
}

// Catching up switches itself off when a night finds nothing left to read.
// A night that could not read is not that night, and the difference is the
// whole of what keeps a backlog moving: one that read nothing and reported
// nothing wrong ended catching up with fifty thousand documents waiting,
// because a provider had refused every call and the night said so nowhere.
func TestANightThatCouldNotReadHasNotCaughtUp(t *testing.T) {
	t.Parallel()
	nothingWaiting := &models.AgentDream{Backlog: 40, Digested: 40}
	if !caughtUp(nothingWaiting) {
		t.Error("a night that read everything waiting has caught up")
	}
	nothingToRead := &models.AgentDream{Backlog: 0, Digested: 0}
	if !caughtUp(nothingToRead) {
		t.Error("a night with nothing to read has caught up")
	}
	stillGoing := &models.AgentDream{Backlog: 5000, Digested: 40}
	if caughtUp(stillGoing) {
		t.Error("a night that left a backlog has not caught up")
	}
	couldNotRead := &models.AgentDream{Backlog: 51854, Digested: 0, LastError: "the provider would not bill this account; the reading stops here"}
	if caughtUp(couldNotRead) {
		t.Error("a night that could not read has not caught up, whatever it digested")
	}
}

// And the night says which of the two stopped it, since one is the person's
// own cap and the other is the account behind the provider.
func TestTheBudgetSaysWhichOneStoppedTheReading(t *testing.T) {
	t.Parallel()
	spent := (&DreamBudget{}).whyItStopped()
	if !strings.Contains(spent, "what the day allows") {
		t.Errorf("an allowance that ran out: %q", spent)
	}
	refused := &DreamBudget{}
	refused.Refuse()
	if got := refused.whyItStopped(); !strings.Contains(got, "would not bill") {
		t.Errorf("a provider that refused: %q", got)
	}
}

// A provider out of allowance ends the night the same way an account that
// cannot pay does, and the row says until when.
func TestALimitedProviderEndsTheNightAndTheRowSaysUntilWhen(t *testing.T) {
	t.Parallel()
	budget := &DreamBudget{allowed: 1000000}
	until := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	budget.RefuseForLimit(&llm.LimitError{Provider: "fixture", Until: until, Err: errorprefix.New("memoryjobs: rate limit")})
	if budget.Left() || budget.Reserve() || budget.ReserveBeyondAllowance() {
		t.Fatal("the night went on asking a provider that is out of allowance")
	}
	if limit := budget.limitReached(); limit == nil || !limit.Until.Equal(until) {
		t.Fatalf("the limit the night stopped on was not kept: %v", limit)
	}
	if got := budget.whyItStopped(); got != "the provider was out of allowance until 2030-01-02T03:04:05Z; the reading stops here" {
		t.Fatalf("the row says %q", got)
	}
}
