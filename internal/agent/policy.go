package agent

import (
	"errors"
	"fmt"
	"github.com/ziyan/teanode/internal/agent/tools"
	"math"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// ErrUnavailable says the agent cannot do this here: agents are off, the
// feature is off for the deployment, or there is no model to ask.
var ErrUnavailable = errors.New("agent: unavailable")

// errTurnRunning says a turn that yields to others was not started,
// because another is running in its conversation.
var errTurnRunning = errors.New("agent: a turn is running in the conversation")

// ErrNotGranted says the person has not let their agent do this with this
// source.
var ErrNotGranted = errors.New("agent: not granted for this mailbox")

// Every "may it?" question in one place, so that the answer is the same
// wherever it is asked: the worker before a run, the API before a request,
// the page before it offers a switch.

// FeatureAllowed says whether the deployment offers a feature at all.
var FeatureAllowed = tools.FeatureAllowed

// SourceActive says whether a mailbox is a source anything happens for:
// granted, of an agent that is on and not switched off by an operator.
func SourceActive(agent *models.Agent, mailbox *models.Mailbox) bool {
	return agent.Active() && mailbox != nil && mailbox.Agent != nil && mailbox.Agent.Granted
}

// Language is what the agent talks to a person in, in a conversation: the
// agent's own setting, else the account's chosen locale, else the one the
// dashboard said, else empty for the model's default. Only conversations
// use it; work the agent does on its own uses KnowledgeLanguage.
func Language(agent *models.Agent, user *models.User) string {
	if agent != nil && agent.Language != "" {
		return agent.Language
	}
	if user != nil {
		if user.Locale != "" {
			return user.Locale
		}
		return user.LocaleSeen
	}
	return ""
}

// KnowledgeLanguage is what the agent writes in when nobody is talking to
// it: its notes, and the triage, summaries, research, drafts and briefs it
// makes on its own. The agent's own setting for it, else the language the
// agent or the account was set to, never the one the dashboard happens to
// be shown in, so that switching the dashboard's language does not switch
// what the agent keeps; else empty for the model's default.
func KnowledgeLanguage(agent *models.Agent, user *models.User) string {
	if agent != nil && agent.KnowledgeLanguage != "" {
		return agent.KnowledgeLanguage
	}
	if agent != nil && agent.Language != "" {
		return agent.Language
	}
	if user != nil {
		return user.Locale
	}
	return ""
}

// Budget is what a person may still spend today, and when the day turns.
// A budget can be said in tokens, in money, or in both; where both are
// set, whichever runs out first stops the day.
type Budget struct {
	Used     int64
	Limit    int64 // 0 = unlimited
	ResetsAt time.Time

	// ServerUsed and ServerLimit are the monthly cap for the whole server.
	ServerUsed  int64
	ServerLimit int64

	// Cost and CostLimit are the same day said in money, at the prices
	// the providers are configured with; ServerCost and ServerCostLimit
	// the same for the month and the whole server. Currency is what the
	// operator says those prices are in, for whoever shows them.
	Cost            float64
	CostLimit       float64
	ServerCost      float64
	ServerCostLimit float64
	Currency        string
}

// Exhausted says whether the next call should wait.
func (self *Budget) Exhausted() bool {
	return self.exhaustedBy() != ""
}

// exhaustedBy names what ran out, as the reason a run is deferred says
// it, or "" while there is room. The person's own budget is looked at
// before the server's: it is the one they can see on their page.
// budgetUsedUpWords ends every reason exhaustedBy gives, which is how a
// goal's note written from one is known again.
const budgetUsedUpWords = " is used up"

func (self *Budget) exhaustedBy() string {
	if self.Limit > 0 && self.Used >= self.Limit {
		return fmt.Sprintf("the daily budget of %d tokens", self.Limit) + budgetUsedUpWords
	}
	if self.CostLimit > 0 && self.Cost >= self.CostLimit {
		return fmt.Sprintf("the daily budget of %s", Money(self.CostLimit, self.Currency)) + budgetUsedUpWords
	}
	if self.ServerLimit > 0 && self.ServerUsed >= self.ServerLimit {
		return fmt.Sprintf("the server's monthly budget of %d tokens", self.ServerLimit) + budgetUsedUpWords
	}
	if self.ServerCostLimit > 0 && self.ServerCost >= self.ServerCostLimit {
		return fmt.Sprintf("the server's monthly budget of %s", Money(self.ServerCostLimit, self.Currency)) + budgetUsedUpWords
	}
	return ""
}

// serverExhausted says whether what ran out was the server's, which
// resets with the month rather than the day.
func (self *Budget) serverExhausted() bool {
	if self.ServerLimit > 0 && self.ServerUsed >= self.ServerLimit {
		return true
	}
	return self.ServerCostLimit > 0 && self.ServerCost >= self.ServerCostLimit
}

// Money is an amount as it is written for a person to read: the amount,
// and the currency the operator says the prices are in.
func Money(amount float64, currency string) string {
	if currency == "" {
		currency = config.DefaultCurrency
	}
	return fmt.Sprintf("%.2f %s", amount, currency)
}

// NearlySpent is a line about the budget for the model, once four
// fifths of whichever cap binds first is gone, and "" while there is
// room. Money and tokens are said the way they are counted.
func (self *Budget) NearlySpent() string {
	if self.Limit > 0 && self.Used*5 >= self.Limit*4 {
		return fmt.Sprintf("%d tokens remain of today's %d.", max(self.Limit-self.Used, 0), self.Limit)
	}
	if self.CostLimit > 0 && self.Cost*5 >= self.CostLimit*4 {
		return fmt.Sprintf("%s remains of today's %s.", Money(math.Max(self.CostLimit-self.Cost, 0), self.Currency), Money(self.CostLimit, self.Currency))
	}
	if self.ServerLimit > 0 && self.ServerUsed*5 >= self.ServerLimit*4 {
		return fmt.Sprintf("%d tokens remain of this server's month.", max(self.ServerLimit-self.ServerUsed, 0))
	}
	if self.ServerCostLimit > 0 && self.ServerCost*5 >= self.ServerCostLimit*4 {
		return fmt.Sprintf("%s remains of this server's month.", Money(math.Max(self.ServerCostLimit-self.ServerCost, 0), self.Currency))
	}
	return ""
}

// CheckBudget reads today's spend for a person against their limit, and the
// month's against the server's. "Today" is midnight to midnight in the
// person's own zone, which is when the panel says it resets.
func CheckBudget(tx db.Transaction, configuration *config.Configuration, agent *models.Agent, owner *models.User, now time.Time) (*Budget, error) {
	location := Location(owner)
	local := now.In(location)
	dayStart := DayStart(owner, now)
	budget := &Budget{
		Limit:           configuration.Agent.Limits.DailyTokensPerAgent,
		ResetsAt:        dayStart.Add(24 * time.Hour),
		ServerLimit:     configuration.Agent.Limits.MonthlyTokensPerServer,
		CostLimit:       configuration.Agent.Limits.DailyCostPerAgent,
		ServerCostLimit: configuration.Agent.Limits.MonthlyCostPerServer,
		Currency:        configuration.Agent.CurrencyOf(),
	}
	if agent.DailyTokens > 0 {
		budget.Limit = agent.DailyTokens
	}
	if agent.DailyCost > 0 {
		budget.CostLimit = agent.DailyCost
	}
	var err error
	if budget.Used, budget.Cost, err = SumSpend(tx, configuration, agent.ID, dayStart); err != nil {
		return nil, err
	}
	// The month is read only where something caps it: every run would
	// otherwise price the whole server's day before every call.
	if budget.ServerLimit > 0 || budget.ServerCostLimit > 0 {
		monthStart := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, location)
		if budget.ServerUsed, budget.ServerCost, err = serverSpend(tx, configuration, monthStart); err != nil {
			return nil, err
		}
		if budget.ServerLimit > 0 && budget.ServerUsed*5 >= budget.ServerLimit*4 {
			log.Warningf("the server has used %d of its %d monthly tokens", budget.ServerUsed, budget.ServerLimit)
		}
		if budget.ServerCostLimit > 0 && budget.ServerCost*5 >= budget.ServerCostLimit*4 {
			log.Warningf("the server has used %s of its %s this month", Money(budget.ServerCost, budget.Currency), Money(budget.ServerCostLimit, budget.Currency))
		}
	}
	return budget, nil
}

// serverMonth is the whole server's month as it was last added up, and
// when. Every agent's rows for a month is the one expensive query in a
// budget check, and the check runs before every round of every turn; a
// month does not move quickly enough to be worth that. The cap can
// therefore be passed by at most a minute's spending, which is the
// price of not scanning the table sixty times a minute.
var serverMonth struct {
	sync.Mutex
	at     time.Time
	from   time.Time
	tokens int64
	cost   float64
}

// serverMonthFor is how long a server total is reused.
const serverMonthFor = time.Minute

func serverSpend(tx db.Transaction, configuration *config.Configuration, monthStart time.Time) (int64, float64, error) {
	serverMonth.Lock()
	defer serverMonth.Unlock()
	if serverMonth.from.Equal(monthStart) && time.Since(serverMonth.at) < serverMonthFor {
		return serverMonth.tokens, serverMonth.cost, nil
	}
	tokens, cost, err := SumSpend(tx, configuration, "", monthStart)
	if err != nil {
		return 0, 0, err
	}
	serverMonth.at, serverMonth.from, serverMonth.tokens, serverMonth.cost = time.Now(), monthStart, tokens, cost
	return tokens, cost, nil
}

// DayStart is midnight in the person's own zone, which is when the panel
// says their budget resets and so when every share of a day turns over.
func DayStart(owner *models.User, now time.Time) time.Time {
	location := Location(owner)
	local := now.In(location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
}

// SumSpendOfKind is what one kind of run has spent since a time, in
// tokens.
//
// SumSpend prices everything an agent did, by model, because a budget
// has to say what it cost. This answers the narrower question a run asks
// about its own share -- how much of today has already gone on this kind
// of work -- and the usage rows carry the kind, so it is the same one
// grouped query with a different key.
func SumSpendOfKind(tx db.Transaction, agentId, kind string, since time.Time) (int64, error) {
	rows, err := tx.QueryAgentUsage(agentId, since, time.Time{}, "kind")
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		if row.Key == kind {
			return row.Totals.Total(), nil
		}
	}
	return 0, nil
}

// SumSpend is what a period came to, in tokens and in money. Usage is
// kept per model, and each model is priced by its own provider, so a
// deployment with two providers adds up properly — and grouping by model
// gives both numbers from the one query, which is why the budget check
// does not read the same rows twice. An agent id of "" is the whole
// server.
func SumSpend(tx db.Transaction, configuration *config.Configuration, agentId string, since time.Time) (int64, float64, error) {
	rows, err := tx.QueryAgentUsage(agentId, since, time.Time{}, "model")
	if err != nil {
		return 0, 0, err
	}
	tokens, cost := int64(0), 0.0
	for _, row := range rows {
		tokens += row.Totals.Total()
		cost += configuration.Agent.CostOf(row.Key, int(row.Totals.PromptTokens), int(row.Totals.AudioInputTokens), int(row.Totals.CompletionTokens), int(row.Totals.CacheReadTokens), int(row.Totals.CacheWriteTokens))
	}
	return tokens, cost, nil
}

// RequireBudget is what a run calls before its first model call: it returns
// a Deferral to the next reset when nothing is left. It also refuses, with
// ErrAIConsentRequired, a person who has not agreed to the AI provider: the
// paths that call a model without going through Ask or the worker (a drafted
// reply, the voice sockets, a spoken answer) all pass here first.
func RequireBudget(tx db.Transaction, configuration *config.Configuration, agent *models.Agent, owner *models.User, now time.Time) error {
	if !HasAIConsent(owner, &configuration.Agent) {
		return ErrAIConsentRequired
	}
	budget, err := CheckBudget(tx, configuration, agent, owner, now)
	if err != nil {
		return err
	}
	if !budget.Exhausted() {
		return nil
	}
	until := budget.ResetsAt
	if budget.serverExhausted() {
		// The server's budget turns with the month, not the day.
		local := now.In(Location(owner))
		until = time.Date(local.Year(), local.Month()+1, 1, 0, 0, 0, 0, local.Location())
	}
	return &Deferral{Until: until, Reason: budget.exhaustedBy()}
}
