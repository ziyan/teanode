package agent

import (
	"context"
	"errors"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/financejobs"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/security"
)

type financeBridge struct{ agent *Agent }

func (self *Agent) financeJobs() *financejobs.Service {
	bridge := financeBridge{agent: self}
	return financejobs.New(self.settings.Database, self.settings.Storage, self, bridge, bridge, self.settings.Configuration)
}

func (self *Agent) financeRun(run *Run) *financejobs.Run {
	return &financejobs.Run{
		Agent: run.Agent, Owner: run.Owner, Job: run.Job,
		Model: financeModel{agent: self, run: run}, Documents: financeDocuments{agent: self, run: run},
		PersonName: personName(run.Owner), Render: render, Fenced: fenced,
	}
}

func (self financeBridge) Location(owner *models.User) *time.Location { return Location(owner) }
func (self financeBridge) AttachmentContentType(declared string, content []byte) string {
	return AttachmentContentType(declared, content)
}
func (self financeBridge) IsImageAttachment(contentType string) bool {
	return IsImageAttachment(contentType)
}
func (self financeBridge) Enqueue(tx db.Transaction, kind models.AgentJobKind, agentId, mailboxId, subjectId string) (*models.AgentJob, error) {
	return self.agent.Enqueue(tx, kind, agentId, mailboxId, subjectId)
}
func (self financeBridge) QueueShoppingReceiptMatch(tx db.Transaction, agentRow *models.Agent, receipt *models.FinanceReceipt) error {
	return self.agent.QueueShoppingReceiptMatch(tx, agentRow, receipt)
}

type ReceiptRecording = financejobs.ReceiptRecording
type RecordedReceipt = financejobs.RecordedReceipt
type ReceiptPreview = financejobs.ReceiptPreview
type StatementFile = financejobs.StatementFile

const StatementAddressDetailPrefix = financejobs.StatementAddressDetailPrefix
const TaxDocumentAddressDetailPrefix = financejobs.TaxDocumentAddressDetailPrefix

var ErrPaystubUnbalanced = financejobs.ErrPaystubUnbalanced
var ErrAnnotationIsThePersons = financejobs.ErrAnnotationIsThePersons
var ErrReceiptUnbalanced = financejobs.ErrReceiptUnbalanced
var ErrNotStatementAccount = financejobs.ErrNotStatementAccount

func IsStatementSource(source *models.AgentKnowledgeSource) bool {
	return financejobs.IsStatementSource(source)
}

func (self *Agent) EnsureStatementSource(ctx context.Context, agentRow *models.Agent) (*models.AgentKnowledgeSource, error) {
	return self.financeJobs().EnsureStatementSource(ctx, agentRow)
}

func (self *Agent) StatementImportAddress(tx db.Transaction, owner *models.User, source *models.AgentKnowledgeSource) (string, error) {
	return self.financeJobs().StatementImportAddress(tx, owner, source)
}

func (self *Agent) RenameStatementAccount(ctx context.Context, agentRow *models.Agent, financeAccountId string, rename db.FinanceAccountRename) (*models.FinanceAccount, error) {
	return self.financeJobs().RenameStatementAccount(ctx, agentRow, financeAccountId, rename)
}

func (self *Agent) DeleteStatementAccount(ctx context.Context, agentRow *models.Agent, financeAccountId string) (*db.FinanceAccountDeleted, error) {
	return self.financeJobs().DeleteStatementAccount(ctx, agentRow, financeAccountId)
}

func (self *Agent) RegenerateStatementImportToken(ctx context.Context, agentRow *models.Agent) (*models.AgentKnowledgeSource, error) {
	return self.financeJobs().RegenerateStatementImportToken(ctx, agentRow)
}

func (self *Agent) IsStatementImportToken(tx db.Transaction, mailbox *models.Mailbox, token string) bool {
	return self.financeJobs().IsStatementImportToken(tx, mailbox, token)
}

func (self *Agent) OnStatementDelivery(tx db.Transaction, mailbox *models.Mailbox, item *models.MailboxItem, mail *models.Mail) {
	self.financeJobs().OnStatementDelivery(tx, mailbox, item, mail)
}

func StatementFilesOf(headers []string, body []byte) []*StatementFile {
	return financejobs.StatementFilesOf(headers, body)
}

func (self *Agent) ImportStatementFiles(ctx context.Context, agentRow *models.Agent, owner *models.User, files []*StatementFile, origin models.StatementImportOrigin, mailId, agentJobId string) (*models.FinanceStatementImport, error) {
	return self.financeJobs().ImportStatementFiles(ctx, agentRow, owner, files, origin, mailId, agentJobId)
}

func (self *Agent) ImportTransactionRows(ctx context.Context, agentRow *models.Agent, owner *models.User, check *finance.TransactionRowsCheck, agentJobId string) (*models.FinanceStatementImport, error) {
	return self.financeJobs().ImportTransactionRows(ctx, agentRow, owner, check, agentJobId)
}

func (self *Agent) PreviewTransactionRows(ctx context.Context, agentRow *models.Agent, owner *models.User, check *finance.TransactionRowsCheck) (*finance.TransactionRowsPlan, error) {
	return self.financeJobs().PreviewTransactionRows(ctx, agentRow, owner, check)
}

func LastStatementImport(source *models.AgentKnowledgeSource) *models.FinanceStatementImport {
	return financejobs.LastStatementImport(source)
}

func StatementImportSummary(result *models.FinanceStatementImport) string {
	return financejobs.StatementImportSummary(result)
}

func (self *Agent) AnnotateTransaction(ctx context.Context, agentRow *models.Agent, financeTransactionId, annotation string, annotatedBy models.AnnotatedBy, canReplacePersonAnnotation bool) (*models.FinanceTransaction, error) {
	return self.financeJobs().AnnotateTransaction(ctx, agentRow, financeTransactionId, annotation, annotatedBy, canReplacePersonAnnotation)
}

func (self *Agent) PreviewReceipt(ctx context.Context, agentRow *models.Agent, receipt *models.FinanceReceipt) (*ReceiptPreview, error) {
	return self.financeJobs().PreviewReceipt(ctx, agentRow, receipt)
}

func (self *Agent) RecordReceipt(ctx context.Context, agentRow *models.Agent, receipt *models.FinanceReceipt, recording ReceiptRecording) (*RecordedReceipt, error) {
	return self.financeJobs().RecordReceipt(ctx, agentRow, receipt, recording)
}

func (self *Agent) ProposeReceiptMatches(ctx context.Context, agentRow *models.Agent, receiptId string) ([]finance.ReceiptMatchCandidate, error) {
	return self.financeJobs().ProposeReceiptMatches(ctx, agentRow, receiptId)
}

func (self *Agent) MatchReceipt(ctx context.Context, agentRow *models.Agent, receiptId, financeTransactionId, matchedAmount string) (*models.FinanceReceipt, error) {
	return self.financeJobs().MatchReceipt(ctx, agentRow, receiptId, financeTransactionId, matchedAmount)
}

func (self *Agent) UnmatchReceipt(ctx context.Context, agentRow *models.Agent, receiptId, financeTransactionId string) (*models.FinanceReceipt, error) {
	return self.financeJobs().UnmatchReceipt(ctx, agentRow, receiptId, financeTransactionId)
}

func (self *Agent) DeleteReceipt(ctx context.Context, agentRow *models.Agent, receiptId string) (*models.FinanceReceipt, error) {
	return self.financeJobs().DeleteReceipt(ctx, agentRow, receiptId)
}

func (self *Agent) RecordPaystub(ctx context.Context, agentRow *models.Agent, paystub *models.FinancePaystub, isUnbalancedAccepted bool) (*models.FinancePaystub, error) {
	return self.financeJobs().RecordPaystub(ctx, agentRow, paystub, isUnbalancedAccepted)
}

func (self *Agent) RecordTaxForm(ctx context.Context, agentRow *models.Agent, taxForm *models.FinanceTaxForm) (*models.FinanceTaxForm, error) {
	return self.financeJobs().RecordTaxForm(ctx, agentRow, taxForm)
}

func (self *Agent) DeletePaystub(ctx context.Context, agentRow *models.Agent, paystubId string) error {
	return self.financeJobs().DeletePaystub(ctx, agentRow, paystubId)
}

func (self *Agent) DeleteTaxForm(ctx context.Context, agentRow *models.Agent, taxFormId string) error {
	return self.financeJobs().DeleteTaxForm(ctx, agentRow, taxFormId)
}

func (self *Agent) QueueTaxDocumentReading(tx db.Transaction, agentId, attachmentId string) (*models.AgentJob, error) {
	return self.financeJobs().QueueTaxDocumentReading(tx, agentId, attachmentId)
}

func (self *Agent) CopyMailTaxDocuments(ctx context.Context, agentRow *models.Agent, mailId string) ([]*models.AgentAttachment, error) {
	return self.financeJobs().CopyMailTaxDocuments(ctx, agentRow, mailId)
}

func (self *Agent) TaxYear(ctx context.Context, agentRow *models.Agent, taxYear int, filingStatus finance.TaxFilingStatus) (*finance.TaxYearSummary, error) {
	return self.financeJobs().TaxYear(ctx, agentRow, taxYear, filingStatus)
}

func (self *Agent) TaxDocumentAddress(ctx context.Context, agentRow *models.Agent, owner *models.User, isRenewed bool) (string, error) {
	return self.financeJobs().TaxDocumentAddress(ctx, agentRow, owner, isRenewed)
}

func (self *Agent) IsTaxDocumentToken(tx db.Transaction, mailbox *models.Mailbox, token string) bool {
	return self.financeJobs().IsTaxDocumentToken(tx, mailbox, token)
}

func (self *Agent) OnTaxDocumentDelivery(tx db.Transaction, mailbox *models.Mailbox, item *models.MailboxItem, mail *models.Mail) {
	self.financeJobs().OnTaxDocumentDelivery(tx, mailbox, item, mail)
}

func TaxMailSummary(copied []*models.AgentAttachment, canReadPdfs bool) string {
	return financejobs.TaxMailSummary(copied, canReadPdfs, IsPDFAttachment)
}

func (self *Agent) BeforeDeletingSource(ctx context.Context, tx db.Transaction, source *models.AgentKnowledgeSource, closedOn string) error {
	return self.financeJobs().BeforeDeletingSource(ctx, tx, source, closedOn)
}

func (self *Agent) BeforeDeletingAgent(ctx context.Context, tx db.Transaction, agentId string) error {
	return self.financeJobs().BeforeDeletingAgent(ctx, tx, agentId)
}

const statementNoticeRetry = time.Minute

// runStatementImport is the job a message at the import address queues:
// read its OFX files, import them, and tell the person what came of it.
func (self *Agent) runStatementImport(ctx context.Context, run *Run) error {
	result, err := self.financeJobs().ImportStatementMail(ctx, self.financeRun(run))
	if err != nil || result == nil {
		return err
	}
	err = self.tellStatementImport(ctx, run, result)
	if errors.Is(err, errTurnRunning) {
		return &Deferral{Until: time.Now().Add(statementNoticeRetry), Reason: "a turn is running in the conversation the statement's notice goes to"}
	}
	return err
}

// tellStatementImport says what a mailed statement's import did, in the
// person's main conversation, the way an alert is said: a line marking it
// as the agent's own and the sentence after it, written while no turn
// runs, then heard by the drawer as a turn's events would be. Not through
// the alert decision, which may stay quiet: the person sent the statement
// and is waiting to hear whether it arrived.
func (self *Agent) tellStatementImport(ctx context.Context, run *Run, result *models.FinanceStatementImport) error {
	checkIn := models.AlertMarker + " A statement arrived at " + personName(run.Owner) + "'s statement import address and was read; you told them what came of it. This is not the person speaking. What you said follows."
	return self.tellMailImport(ctx, run, checkIn, StatementImportSummary(result))
}

// tellMailImport says what came of files mailed to one of the person's
// import addresses, as tellStatementImport says it: checkIn marks it as
// the agent's own, and summary is what the person reads.
func (self *Agent) tellMailImport(ctx context.Context, run *Run, checkIn, summary string) error {
	return self.tellAgent(ctx, run.Database(), run.Agent.ID, checkIn, summary)
}

// tellAgent appends a pair of messages to the main conversation of an agent
// and publishes them: checkIn, an alert-marked user line saying why the
// agent is speaking, and summary, what the agent says. It is written while
// no turn runs, errTurnRunning when one does.
func (self *Agent) tellAgent(ctx context.Context, database db.Database, agentId, checkIn, summary string) error {
	var conversation *models.AgentConversation
	if err := database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		conversation, err = personsConversation(tx, agentId, "")
		return err
	}); err != nil {
		return err
	}
	isWritten, err := self.whileNoTurnRuns(conversation.ID, func() error {
		return database.TransactionContext(ctx, func(tx db.Transaction) error {
			if _, err := tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: "user", Content: checkIn}); err != nil {
				return err
			}
			_, err := tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: "assistant", Content: summary})
			return err
		})
	})
	if err != nil {
		return err
	}
	if !isWritten {
		return errTurnRunning
	}
	runId := security.NewULID()
	at := time.Now()
	for sequence, event := range []Event{
		{Kind: EventAsked, Text: checkIn, Note: alertSurface},
		{Kind: EventMessage, Text: summary},
		{Kind: EventDone},
	} {
		event.RunID, event.ConversationID, event.Sequence, event.At = runId, conversation.ID, sequence, at
		self.publish(event, true)
	}
	return nil
}

const taxMailNoticeRetry = time.Minute

// runTaxMail is the job a message at the tax document address queues: copy
// its PDFs and pictures into tax document uploads, queue the reading of
// each, and tell the person what arrived. A retry copies nothing twice,
// since a file already copied is found again by its name and bytes.
func (self *Agent) runTaxMail(ctx context.Context, run *Run) error {
	copied, hasMail, err := self.financeJobs().ImportTaxMail(ctx, self.financeRun(run))
	if err != nil || !hasMail {
		return err
	}
	checkIn := models.AlertMarker + " A message arrived at " + personName(run.Owner) + "'s tax document address; you told them what came in. This is not the person speaking. What you said follows."
	err = self.tellMailImport(ctx, run, checkIn, TaxMailSummary(copied, CanReadPDFs()))
	if errors.Is(err, errTurnRunning) {
		return &Deferral{Until: time.Now().Add(taxMailNoticeRetry), Reason: "a turn is running in the conversation the tax documents' notice goes to"}
	}
	return err
}
