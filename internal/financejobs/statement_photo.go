package financejobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// recordedPurchaseOf is the receipt the agent holds already of the same
// purchase as this one, or nil: a receipt read from a photo is recorded
// only when it is not.
func (self *Service) recordedPurchaseOf(ctx context.Context, agentId string, receipt *models.FinanceReceipt) (*models.FinanceReceipt, error) {
	if receipt.PurchasedOn == "" {
		return nil, nil
	}
	var page *db.FinanceReceiptPage
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		page, err = tx.ListFinanceReceipts(agentId, &db.FinanceReceiptFilter{From: receipt.PurchasedOn, To: receipt.PurchasedOn, Limit: db.FinanceReceiptLimitMost})
		return err
	}); err != nil {
		return nil, err
	}
	for _, recorded := range page.FinanceReceipts {
		if finance.IsSamePurchase(recorded, receipt) {
			return recorded, nil
		}
	}
	return nil, nil
}

// statementPhotoAnswer is what the model is asked for: whether the picture
// is one account's transactions, and the rows ImportTransactionRows takes.
type statementPhotoAnswer struct {
	IsStatement            bool                      `json:"isStatement"`
	FinanceAccountID       string                    `json:"financeAccountId"`
	SyncedFinanceAccountID string                    `json:"syncedFinanceAccountId"`
	InstitutionName        string                    `json:"institutionName"`
	AccountName            string                    `json:"accountName"`
	AccountNumber          string                    `json:"accountNumber"`
	IsAccountNumberPartial bool                      `json:"isAccountNumberPartial"`
	StatementAccountKind   string                    `json:"statementAccountKind"`
	CurrencyCode           string                    `json:"currencyCode"`
	LedgerBalanceAmount    receiptAmountText         `json:"ledgerBalanceAmount"`
	LedgerBalanceOn        string                    `json:"ledgerBalanceOn"`
	TransactionRows        []statementPhotoAnswerRow `json:"transactionRows"`
	MonthlyTotals          []statementPhotoTotal     `json:"monthlyTotals"`
}

// statementPhotoAnswerRow is one transaction of the model's answer.
type statementPhotoAnswerRow struct {
	PostedOn             string            `json:"postedOn"`
	Description          string            `json:"description"`
	Amount               receiptAmountText `json:"amount"`
	TransactionKind      string            `json:"transactionKind"`
	RunningBalanceAmount receiptAmountText `json:"runningBalanceAmount"`
	TotalMonth           string            `json:"totalMonth"`
}

// statementPhotoTotal is one month's total of the model's answer.
type statementPhotoTotal struct {
	TotalMonth  string            `json:"totalMonth"`
	TotalAmount receiptAmountText `json:"totalAmount"`
}

// accountOf is the account of the list an id names, or nil: an id the
// reading gave that is none of them is not taken.
func accountOf(accounts []finance.ExistingStatementAccount, financeAccountId string) *finance.ExistingStatementAccount {
	financeAccountId = strings.TrimSpace(financeAccountId)
	for index := range accounts {
		if financeAccountId != "" && accounts[index].FinanceAccountID == financeAccountId {
			return &accounts[index]
		}
	}
	return nil
}

// transactionRowsInput is the answer as the rows an import checks.
func (self *statementPhotoAnswer) transactionRowsInput() *finance.TransactionRowsInput {
	input := &finance.TransactionRowsInput{
		InstitutionName: self.InstitutionName, AccountName: self.AccountName, AccountNumber: strings.TrimSpace(self.AccountNumber),
		AreEdgeMonthsPartial: true, IsAccountNumberPartial: self.IsAccountNumberPartial, StatementAccountKind: finance.StatementAccountKind(strings.ToLower(strings.TrimSpace(self.StatementAccountKind))),
		CurrencyCode: strings.ToUpper(strings.TrimSpace(self.CurrencyCode)), LedgerBalanceAmount: string(self.LedgerBalanceAmount), LedgerBalanceOn: strings.TrimSpace(self.LedgerBalanceOn),
	}
	for _, row := range self.TransactionRows {
		input.TransactionRows = append(input.TransactionRows, finance.TransactionRow{
			PostedOn: strings.TrimSpace(row.PostedOn), Description: row.Description, Amount: string(row.Amount),
			TransactionKind: strings.ToLower(strings.TrimSpace(row.TransactionKind)), RunningBalanceAmount: string(row.RunningBalanceAmount),
			TotalMonth: strings.TrimSpace(row.TotalMonth),
		})
	}
	for _, total := range self.MonthlyTotals {
		input.MonthlyTotals = append(input.MonthlyTotals, finance.MonthlyTotal{TotalMonth: strings.TrimSpace(total.TotalMonth), TotalAmount: string(total.TotalAmount)})
	}
	return input
}

func financeRowRefusalReason(err error) string {
	text := errorprefix.ForPerson(err)
	return strings.TrimPrefix(text, errorprefix.ForPerson(finance.ErrTransactionRowsRefused)+": ")
}

// RunReadStatementPhoto is the handler for a statement job: the rows of a
// picture or a PDF are read and imported into the account of imported
// statements they are of.
//
// A copy of a backed-up photo was read because its description said it is
// a statement, and nobody is there to say which account it shows: rows the
// server cannot place in an account the person imported before are not
// imported, and the run says why. A file the person handed in to be
// imported (QueueStatementReading) is theirs to import: rows of an account
// not imported before start one, and what came of it is posted to their
// feed, since they are waiting to hear.
func (self *Service) RunReadStatementPhoto(ctx context.Context, run *Run) error {
	if unreadableWhy := run.Model.ReceiptModelReady(self.configuration()); unreadableWhy != "" {
		return noteReceiptRun(ctx, run, "the statement", unreadableWhy)
	}
	source, err := run.Documents.ReadDocumentSource(ctx, run.Job.SubjectID, everyPdfPage)
	if err != nil {
		return err
	}
	if source == nil {
		return nil // the copy is gone
	}
	attachment := source.Attachment
	isHandedIn := attachment.PhotoID == ""
	if source.UnreadableWhy != "" {
		if isHandedIn {
			return self.postStatementReading(ctx, run, attachment, nil, source.UnreadableWhy)
		}
		return noteReceiptRun(ctx, run, attachment.Name, source.UnreadableWhy)
	}
	// The person's accounts are shown to the reading, so a statement that
	// names its bank in another language or shows no number is still known
	// for the account it is, and one of an account the bank syncs is never
	// imported beside it.
	statementAccounts, providerAccounts, err := self.rowAccounts(ctx, run.Agent.ID)
	if err != nil {
		return err
	}
	accountLines := func(accounts []finance.ExistingStatementAccount) string {
		lines := make([]string, 0, len(accounts))
		for index := range accounts {
			lines = append(lines, "- "+finance.AccountLine(&accounts[index]))
		}
		return strings.Join(lines, "\n")
	}
	prompt, err := run.Render("read_statement_photo.txt", map[string]any{
		"PersonName":        run.PersonName,
		"TransactionKinds":  strings.Join(finance.TransactionKinds(), ", "),
		"IsPicture":         len(source.Pictures) > 0,
		"Document":          run.Fenced(source.DocumentText),
		"StatementAccounts": accountLines(statementAccounts),
		"SyncedAccounts":    accountLines(providerAccounts),
	})
	if err != nil {
		return err
	}
	thinking, err := run.Model.Ask(ctx, "Reading the statement "+attachment.Name, prompt, source.Pictures,
		models.AgentJobStatementPhoto, config.AgentWorkResearch, "")
	if err != nil {
		return err
	}
	// whyNothing is said when nothing was imported: in the run's title, and
	// to the person when they handed the file in, in words for them
	// (personWhy) where the run's are the server's.
	whyNothingFor := func(why, personWhy string) error {
		run.Model.Retitle(ctx, thinking.Conversation, fmt.Sprintf("Read %s, and imported nothing: %s", attachment.Name, why))
		if isHandedIn {
			return self.postStatementReading(ctx, run, attachment, nil, personWhy)
		}
		return nil
	}
	whyNothing := func(why string) error { return whyNothingFor(why, why) }
	answer := llm.ReadModelAnswer[statementPhotoAnswer](thinking.Text, "isStatement")
	today := time.Now().In(self.jobs.Location(run.Owner)).Format(time.DateOnly)
	// A reading whose rows do not add up (to a month's total, to the
	// running balances) is shown why and read once more: a model often
	// copies the total of a month the picture cuts off, or puts a row under
	// the wrong month, and sees it when told. Statements are read by the
	// research model, not the fast one: a row misread is a wrong record in
	// the person's finances.
	if answer.IsValid && answer.Value.IsStatement && len(answer.Value.TransactionRows) > 0 {
		// Only the rows are checked here: the account is chosen after, and an
		// account named stands in so a screenshot showing no number is not
		// refused for it.
		rowsOnly := answer.Value.transactionRowsInput()
		rowsOnly.FinanceAccountID, rowsOnly.AccountNumber, rowsOnly.IsNewAccount = "the account chosen after", "", false
		if _, checkErr := finance.CheckTransactionRows(rowsOnly, today); errors.Is(checkErr, finance.ErrTransactionRowsRefused) {
			why := financeRowRefusalReason(checkErr)
			again := prompt + "\n\nYou read it once already, and answered:\n" + thinking.Text + "\n\nThat reading does not add up: " + why +
				". Look at the statement again, and read that month's rows, their days and their amounts again: each row under the month it is listed in. " +
				"Answer with the whole JSON object again."
			second, err := run.Model.Ask(ctx, "Reading the statement "+attachment.Name+" again", again, source.Pictures,
				models.AgentJobStatementPhoto, config.AgentWorkResearch, "")
			if err != nil {
				return err
			}
			if secondAnswer := llm.ReadModelAnswer[statementPhotoAnswer](second.Text, "isStatement"); secondAnswer.IsValid {
				thinking, answer = second, secondAnswer
			}
		}
	}
	if !answer.IsValid {
		return whyNothing("the reading could not be understood: " + answer.Problem)
	}
	if !answer.Value.IsStatement || len(answer.Value.TransactionRows) == 0 {
		return whyNothing("it shows no transactions of one account")
	}
	input := answer.Value.transactionRowsInput()
	// A balance shown with no day: a screenshot of an app shows the balance
	// as it is now, so a picture handed in has it as of the day it arrived;
	// anything else leaves it out rather than guess, and the rows still go
	// in.
	if strings.TrimSpace(input.LedgerBalanceAmount) != "" && input.LedgerBalanceOn == "" {
		if isHandedIn && len(source.Pictures) > 0 && source.DocumentText == "" && source.IsImage {
			input.LedgerBalanceOn = attachment.CreatedAt.In(self.jobs.Location(run.Owner)).Format(time.DateOnly)
		} else {
			input.LedgerBalanceAmount = ""
		}
	}
	if synced := accountOf(providerAccounts, answer.Value.SyncedFinanceAccountID); synced != nil {
		return whyNothing(syncedAccountWhy([]*finance.ExistingStatementAccount{synced}))
	}
	if chosen := accountOf(statementAccounts, answer.Value.FinanceAccountID); chosen != nil {
		input.FinanceAccountID = chosen.FinanceAccountID
	}
	if isHandedIn && input.FinanceAccountID == "" && strings.IndexFunc(input.AccountNumber, unicode.IsDigit) < 0 {
		input.AccountNumber = ""
		personWhy, err := self.chooseHandedInAccount(ctx, run.Agent.ID, input)
		if err != nil {
			return err
		}
		if personWhy != "" {
			return whyNothing(personWhy)
		}
	}
	check, err := finance.CheckTransactionRows(input, today)
	if err == nil {
		var plan *finance.TransactionRowsPlan
		if plan, err = self.PreviewTransactionRows(ctx, run.Agent, run.Owner, check); err == nil && plan.FinanceAccountID == "" {
			switch {
			case !isHandedIn:
				err = fmt.Errorf("%w: they are of an account not imported before; send the picture to your assistant to start one", finance.ErrTransactionRowsRefused)
			default:
				err = self.refuseRowsOfASyncedAccount(ctx, run.Agent.ID, check)
			}
		}
	}
	var imported *models.FinanceStatementImport
	if err == nil {
		imported, err = self.ImportTransactionRows(ctx, run.Agent, run.Owner, check, run.Job.ID)
	}
	if errors.Is(err, finance.ErrTransactionRowsRefused) {
		// Reading the file again would read the same. A refusal is written
		// for the agent, which can ask the person; the person is told what
		// it means for them, except of a synced account, which says so.
		why := financeRowRefusalReason(err)
		personWhy := "it is not clear which of your accounts it shows, or what was read from it does not add up; Finance, Imports says what the reading found"
		if strings.Contains(why, "already synced from the bank") {
			personWhy = why
		}
		return whyNothingFor(why, personWhy)
	}
	if err != nil {
		return err
	}
	if imported.ImportErrorMessage != "" && len(imported.FinanceAccountIDs) == 0 {
		return whyNothing(imported.ImportErrorMessage)
	}
	if imported.AddedTransactionCount == 0 {
		run.Model.Retitle(ctx, thinking.Conversation, fmt.Sprintf("Read %s: nothing new; %s has every transaction already", attachment.Name, strings.Join(imported.FinanceAccountNames, ", ")))
	} else {
		run.Model.Retitle(ctx, thinking.Conversation, fmt.Sprintf("Read %s: %s added to %s", attachment.Name,
			countOf(imported.AddedTransactionCount, "transaction", "transactions"), strings.Join(imported.FinanceAccountNames, ", ")))
	}
	if isHandedIn {
		return self.postStatementReading(ctx, run, attachment, imported, "")
	}
	return nil
}
