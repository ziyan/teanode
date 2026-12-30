package financejobs

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/ziyan/teanode/internal/budget"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The categorize job: spending categories for the finance transactions
// that the person, their spending rules and the provider category mapping
// left uncategorized, from the categorize model. A decision model (Jev)
// scores the person's spending categories for one finance transaction at
// a time and is taken where it is sure; what it is unsure of, or all of
// it when the categorize model is a chat model, goes to a chat model in
// batches with a structured answer.
//
// What either is sent is the merchant, the description, the amount and
// currency, the account kind and the provider category: never an account
// number, a mask or provider metadata.

const (
	// categorizeFloor is how sure the decision model must be before its
	// answer is written. The same place worthOpeningFloor starts, to be
	// tuned from what the plan's Surprises & Discoveries measure.
	categorizeFloor = 0.6

	// categorizeTransactionsPerRun bounds one job; more waiting brings the
	// job back straight after.
	categorizeTransactionsPerRun = 200

	// categorizeBatchSize is how many finance transactions one chat call
	// is asked about: enough that the spending categories and the
	// instructions are paid for once per many, few enough that a small
	// model keeps track of the ids.
	categorizeBatchSize = 50
)

var ErrMoreTransactions = errorprefix.New("financejobs: more finance transactions wait to be categorized")

// categorizeItem is one finance transaction as the categorize model sees
// it.
type categorizeItem struct {
	financeTransactionId string
	transactionLine      string
}

// RunCategorize is the handler for a categorize job; its subject is the
// agent.
func (self *Service) RunCategorize(ctx context.Context, run *Run) error {
	configuration := self.configuration()
	agentId := run.Agent.ID
	var spendingCategories []*models.SpendingCategory
	var financeTransactions []*models.FinanceTransaction
	accountKindById := map[string]models.FinanceAccountKind{}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if spendingCategories, err = tx.ListSpendingCategories(agentId); err != nil {
			return err
		}
		if financeTransactions, err = tx.ListUncategorizedFinanceTransactions(agentId, categorizeTransactionsPerRun+1); err != nil {
			return err
		}
		financeAccounts, err := tx.ListFinanceAccounts(agentId, "")
		if err != nil {
			return err
		}
		for _, financeAccount := range financeAccounts {
			accountKindById[financeAccount.ID] = financeAccount.AccountKind
		}
		return nil
	}); err != nil {
		return err
	}
	choices := spendingCategoryChoices(spendingCategories)
	if len(choices) == 0 || len(financeTransactions) == 0 {
		return nil
	}
	isMoreWaiting := len(financeTransactions) > categorizeTransactionsPerRun
	if isMoreWaiting {
		financeTransactions = financeTransactions[:categorizeTransactionsPerRun]
	}
	items := make([]categorizeItem, 0, len(financeTransactions))
	for _, financeTransaction := range financeTransactions {
		items = append(items, categorizeItem{
			financeTransactionId: financeTransaction.ID,
			transactionLine:      financeTransactionLine(financeTransaction, accountKindById[financeTransaction.FinanceAccountID]),
		})
	}

	instructions := "Which of the person's spending categories does this finance transaction belong to?"
	for _, name := range choices {
		if strings.HasSuffix(name, otherChoiceSuffix) {
			instructions += " One that fits none of the others belongs in the one marked for that."
			break
		}
	}
	lines := make([]string, len(items))
	for index, item := range items {
		lines[index] = item.transactionLine
	}
	decisions, chatModelName, err := run.Model.Categorize(ctx, configuration, lines, instructions, choices)
	if err != nil {
		return err
	}
	if decisions == nil && chatModelName == "" {
		// No model at all: they stay uncategorized, for the person, a
		// spending rule, or a model configured later.
		return nil
	}
	isChatAsked := chatModelName != ""
	categorizedCount := 0
	// What a model answered and did not place, which is not asked about
	// again until it changes. A call that failed is not an answer: what it
	// was about is asked again next time.
	unplacedIds := []string{}
	unsure := items
	// A model that is out of allowance until a time: what was placed before
	// it said so is kept, and the job waits for the reset instead of ending
	// with the rest uncategorized.
	var limitError error
	if decisions != nil {
		var decided []categorizeAnswer
		var unanswered map[string]bool
		var decidedLimit *llm.LimitError
		decided, unsure, unanswered, decidedLimit = decideSpendingCategories(decisions, items, choices)
		if decidedLimit != nil {
			limitError = decidedLimit
		}
		writtenIds, err := self.writeCategorizations(ctx, run, decided)
		if err != nil {
			return err
		}
		categorizedCount += len(writtenIds)
		if !isChatAsked {
			for _, item := range unsure {
				if !unanswered[item.financeTransactionId] {
					unplacedIds = append(unplacedIds, item.financeTransactionId)
				}
			}
		}
	}
	if len(unsure) > 0 && isChatAsked && limitError == nil {
		for start := 0; start < len(unsure); start += categorizeBatchSize {
			if ctx.Err() != nil {
				break
			}
			batch := unsure[start:min(start+categorizeBatchSize, len(unsure))]
			answers, err := self.askSpendingCategories(ctx, run, chatModelName, batch, spendingCategories)
			if _, isLimit := llm.LimitOf(err); isLimit {
				limitError = err
				break
			}
			if err != nil {
				log.Warningf("the categorize model could not categorize %d finance transaction(s) of agent %q: %s", len(batch), agentId, err)
				continue
			}
			writtenIds, err := self.writeCategorizations(ctx, run, answers)
			if err != nil {
				return err
			}
			categorizedCount += len(writtenIds)
			isWritten := map[string]bool{}
			for _, writtenId := range writtenIds {
				isWritten[writtenId] = true
			}
			for _, item := range batch {
				if !isWritten[item.financeTransactionId] {
					unplacedIds = append(unplacedIds, item.financeTransactionId)
				}
			}
		}
	}
	markedCount := 0
	if len(unplacedIds) > 0 {
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
			markedCount, err = tx.MarkCategorizeAttempted(agentId, unplacedIds)
			return err
		}); err != nil {
			return err
		}
	}
	if limitError != nil {
		return limitError
	}
	// Only when this run got somewhere, placing some or marking what it
	// could not place so the next run reaches further back: a run that
	// did neither would ask the same again, forever, by a job that brought
	// itself back.
	if isMoreWaiting && categorizedCount+markedCount > 0 {
		return ErrMoreTransactions
	}
	return nil
}

// categorizeAnswer is a spending category for a finance transaction, and
// the decision model's confidence when it gave it.
type categorizeAnswer struct {
	financeTransactionId     string
	spendingCategoryId       string
	categorizationConfidence *float64
}

// otherChoiceSuffix follows the other category's name among the
// categorize model's choices, so the model knows it is the answer for what
// fits nothing else, whatever the person named it.
const otherChoiceSuffix = " (for what fits none of the others)"

// spendingCategoryChoices is the answers the categorize model chooses
// among: each spending category the person has not hidden, by id, named
// with its parent when it has one. The transfer category is not one: a
// transfer is for the person, a spending rule, the provider category
// mapping or pairing to say, and a guess there would hide spending. The
// other category is, marked as what fits nothing else: a transaction the
// model can read but cannot place goes there, rather than staying
// uncategorized, which means not decided yet.
func spendingCategoryChoices(spendingCategories []*models.SpendingCategory) map[string]string {
	nameById := map[string]string{}
	for _, spendingCategory := range spendingCategories {
		nameById[spendingCategory.ID] = spendingCategory.SpendingCategoryName
	}
	choices := map[string]string{}
	for _, spendingCategory := range spendingCategories {
		if spendingCategory.IsHidden || spendingCategory.IsTransfer {
			continue
		}
		name := spendingCategory.SpendingCategoryName
		if parentName := nameById[spendingCategory.ParentSpendingCategoryID]; parentName != "" {
			name = parentName + " / " + name
		}
		if spendingCategory.IsIncome {
			name += " (income)"
		}
		if spendingCategory.IsOther {
			name += otherChoiceSuffix
		}
		choices[spendingCategory.ID] = name
	}
	return choices
}

// financeTransactionLine is a finance transaction in one line, as the
// categorize model is shown it.
func financeTransactionLine(financeTransaction *models.FinanceTransaction, accountKind models.FinanceAccountKind) string {
	parts := []string{}
	if merchant := strings.TrimSpace(financeTransaction.MerchantName); merchant != "" {
		parts = append(parts, "merchant: "+merchant)
	}
	if description := strings.TrimSpace(financeTransaction.Description); description != "" {
		parts = append(parts, "description: "+description)
	}
	parts = append(parts, "amount: "+ReadableAmount(financeTransaction.Amount)+" "+financeTransaction.CurrencyCode)
	if accountKind != "" {
		parts = append(parts, "account kind: "+string(accountKind))
	}
	providerCategory := strings.TrimSpace(financeTransaction.ProviderCategoryDetailed)
	if providerCategory == "" {
		providerCategory = strings.TrimSpace(financeTransaction.ProviderCategoryPrimary)
	}
	if providerCategory != "" {
		parts = append(parts, "provider category: "+providerCategory)
	}
	return strings.Join(parts, "; ")
}

// ReadableAmount is a stored amount with two places, "-42.17" for
// "-42.1700": the places the columns keep are not a fact about the charge.
func ReadableAmount(amount string) string {
	amountValue, err := finance.ParseAmount(amount)
	if err != nil {
		return amount
	}
	return budget.DisplayAmount(amountValue)
}

// A failed call leaves the transaction for another run. An uncertain
// answer can still go to the chat model.
func decideSpendingCategories(decisions []CategoryDecision, items []categorizeItem, choices map[string]string) ([]categorizeAnswer, []categorizeItem, map[string]bool, *llm.LimitError) {
	var decided []categorizeAnswer
	var unsure []categorizeItem
	unanswered := map[string]bool{}
	var limit *llm.LimitError
	for index, decision := range decisions {
		item := items[index]
		if decision.Err != nil {
			if refusal, isLimit := llm.LimitOf(decision.Err); isLimit {
				limit = refusal
			}
			log.Debugf("the decision model could not categorize finance transaction %q: %s", item.financeTransactionId, decision.Err)
		}
		if decision.Answer == nil {
			unanswered[item.financeTransactionId] = true
			unsure = append(unsure, item)
			continue
		}
		answer := decision.Answer
		if _, isChoice := choices[answer.Choice]; !isChoice || answer.Confidence < categorizeFloor {
			unsure = append(unsure, item)
			continue
		}
		decided = append(decided, categorizeAnswer{financeTransactionId: item.financeTransactionId, spendingCategoryId: answer.Choice, categorizationConfidence: &answer.Confidence})
	}
	return decided, unsure, unanswered, limit
}

// categorizeChatAnswer is the structured answer the chat model is asked
// for.
type categorizeChatAnswer struct {
	Categorizations []struct {
		TransactionID      string `json:"transactionId"`
		SpendingCategoryID string `json:"spendingCategoryId"`
	} `json:"categorizations"`
}

// askSpendingCategories asks a chat model about one batch and returns the
// pairs it may write: those whose finance transaction was in the batch and
// whose spending category is one of the person's. Anything else in the
// answer -- an id invented, another agent's -- is dropped here, before it
// can reach the database.
func (self *Service) askSpendingCategories(ctx context.Context, run *Run, modelName string, batch []categorizeItem, spendingCategories []*models.SpendingCategory) ([]categorizeAnswer, error) {
	choices := spendingCategoryChoices(spendingCategories)
	// Short labels rather than the stored ids, which a model copies back
	// wrong more often than "t12".
	labelToTransactionId := map[string]string{}
	var lines []string
	for index, item := range batch {
		label := "t" + strconv.Itoa(index+1)
		labelToTransactionId[label] = item.financeTransactionId
		lines = append(lines, label+": "+item.transactionLine)
	}
	var choiceLines []string
	isOtherOffered := false
	for _, spendingCategory := range spendingCategories {
		if name, isChoice := choices[spendingCategory.ID]; isChoice {
			choiceLines = append(choiceLines, spendingCategory.ID+": "+name)
			isOtherOffered = isOtherOffered || spendingCategory.IsOther
		}
	}
	prompt, err := run.Render("categorize.txt", map[string]any{
		"PersonName":         run.PersonName,
		"SpendingCategories": choiceLines,
		"IsOtherOffered":     isOtherOffered,
		"Transactions":       run.Fenced(strings.Join(lines, "\n")),
	})
	if err != nil {
		return nil, err
	}
	thinking, err := run.Model.Ask(ctx, fmt.Sprintf("Categorizing %d finance transaction(s)", len(batch)), prompt, nil, models.AgentJobCategorize, "", modelName)
	if err != nil {
		return nil, err
	}
	answer := llm.ReadModelAnswer[categorizeChatAnswer](thinking.Text, "categorizations")
	if !answer.IsValid {
		return nil, errorprefix.Errorf("financejobs: the answer could not be read: %s", answer.Problem)
	}
	var answers []categorizeAnswer
	isAnswered := map[string]bool{}
	for _, pair := range answer.Value.Categorizations {
		financeTransactionId := labelToTransactionId[strings.TrimSpace(pair.TransactionID)]
		spendingCategoryId := strings.TrimSpace(pair.SpendingCategoryID)
		if _, isChoice := choices[spendingCategoryId]; financeTransactionId == "" || !isChoice || isAnswered[financeTransactionId] {
			continue
		}
		isAnswered[financeTransactionId] = true
		answers = append(answers, categorizeAnswer{financeTransactionId: financeTransactionId, spendingCategoryId: spendingCategoryId})
	}
	run.Model.Retitle(ctx, thinking.Conversation, fmt.Sprintf("Categorized %d of %d finance transaction(s)", len(answers), len(batch)))
	return answers, nil
}

// writeCategorizations writes the answers as the categorize model's, and
// says which finance transactions were written. One the person or a
// spending rule got to first is left as it is.
func (self *Service) writeCategorizations(ctx context.Context, run *Run, answers []categorizeAnswer) ([]string, error) {
	if len(answers) == 0 {
		return nil, nil
	}
	var writtenIds []string
	err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		writtenIds = nil
		for _, answer := range answers {
			current, err := tx.GetFinanceTransaction(run.Agent.ID, answer.financeTransactionId)
			if err != nil {
				return err
			}
			if current == nil || current.SpendingCategoryID != "" {
				continue
			}
			var categorizationConfidence *string
			if answer.categorizationConfidence != nil {
				confidenceText := new(big.Rat).SetFloat64(*answer.categorizationConfidence).FloatString(4)
				categorizationConfidence = &confidenceText
			}
			isApplied, err := tx.SetTransactionCategorization(run.Agent.ID, answer.financeTransactionId, answer.spendingCategoryId, models.CategorizedByCategorizeModel, categorizationConfidence)
			if err != nil {
				return err
			}
			if isApplied {
				writtenIds = append(writtenIds, answer.financeTransactionId)
			}
		}
		return nil
	})
	return writtenIds, err
}
