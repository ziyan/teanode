package financejobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The receipt job: a message sorting called a receipt, or a photo or text
// file the person uploaded to a finance transaction, is read by a model
// into the shape RecordReceipt takes and recorded through the same agent
// operation the finance tool uses, so the same check and the same matching
// apply. A message that turns out not to be a purchase records nothing,
// and reading the same source again replaces its receipt.

// QueueReceiptReading queues the receipt job for a source: a stored
// message in a mailbox (mailboxId given), or an uploaded file, which
// remembers the finance transaction it was uploaded to when one is given.
// The job's subject is the source alone: a job's subject has room for one
// id.
func (self *Service) QueueReceiptReading(tx db.Transaction, agentId, mailboxId, sourceId, financeTransactionId string) (*models.AgentJob, error) {
	if financeTransactionId != "" {
		if mailboxId != "" {
			return nil, fmt.Errorf("%w: only an uploaded receipt is read for a finance transaction", db.ErrInvalidArguments)
		}
		if err := tx.SetAgentAttachmentFinanceTransaction(agentId, sourceId, financeTransactionId); err != nil {
			return nil, err
		}
	}
	return self.jobs.Enqueue(tx, models.AgentJobReadReceipt, agentId, mailboxId, sourceId)
}

// receiptAmountText is an amount in the model's answer, as the decimal it
// wrote: a string, or a JSON number taken as written rather than through a
// float, which would turn 0.1 into 0.1000000000000000055511151231257827.
type receiptAmountText string

// UnmarshalJSON takes a string or a number as its text.
func (self *receiptAmountText) UnmarshalJSON(encoded []byte) error {
	trimmed := strings.TrimSpace(string(encoded))
	if trimmed == "null" {
		*self = ""
		return nil
	}
	var text string
	if err := json.Unmarshal(encoded, &text); err == nil {
		*self = receiptAmountText(strings.TrimSpace(text))
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(encoded, &number); err != nil {
		if runes := []rune(trimmed); len(runes) > 40 {
			trimmed = string(runes[:40])
		}
		return errorprefix.Errorf("financejobs: an amount is a decimal, not %s", trimmed)
	}
	*self = receiptAmountText(number.String())
	return nil
}

// receiptAnswer is what the model is asked for: whether it is a purchase
// at all, and the receipt in the shape RecordReceipt takes.
type receiptAnswer struct {
	IsPurchase            bool                `json:"isPurchase"`
	MerchantName          string              `json:"merchantName"`
	MerchantReceiptNumber string              `json:"merchantReceiptNumber"`
	PurchasedOn           string              `json:"purchasedOn"`
	PurchasedAt           string              `json:"purchasedAt"`
	CurrencyCode          string              `json:"currencyCode"`
	SubtotalAmount        receiptAmountText   `json:"subtotalAmount"`
	TotalAmount           receiptAmountText   `json:"totalAmount"`
	PaymentAccountMask    receiptAmountText   `json:"paymentAccountMask"`
	ReceiptLines          []receiptAnswerLine `json:"receiptLines"`
}

// receiptAnswerLine is one line of the model's answer.
type receiptAnswerLine struct {
	LineNumber           int               `json:"lineNumber"`
	ReceiptLineKind      string            `json:"receiptLineKind"`
	Description          string            `json:"description"`
	Quantity             receiptAmountText `json:"quantity"`
	QuantityUnit         string            `json:"quantityUnit"`
	UnitPriceAmount      receiptAmountText `json:"unitPriceAmount"`
	LineAmount           receiptAmountText `json:"lineAmount"`
	TaxClassCode         string            `json:"taxClassCode"`
	DiscountedLineNumber int               `json:"discountedLineNumber"`
}

// receipt is the answer as a receipt to record.
func (self *receiptAnswer) receipt() *models.FinanceReceipt {
	receipt := &models.FinanceReceipt{
		MerchantName: self.MerchantName, MerchantReceiptNumber: self.MerchantReceiptNumber, PurchasedOn: strings.TrimSpace(self.PurchasedOn),
		CurrencyCode: self.CurrencyCode, SubtotalAmount: string(self.SubtotalAmount), TotalAmount: string(self.TotalAmount),
		PaymentAccountMask: strings.TrimSpace(string(self.PaymentAccountMask)),
	}
	if _, err := time.Parse(time.DateOnly, receipt.PurchasedOn); err != nil {
		receipt.PurchasedOn = ""
	}
	if purchasedAt, err := time.Parse(time.RFC3339, strings.TrimSpace(self.PurchasedAt)); err == nil {
		receipt.PurchasedAt = &purchasedAt
	}
	for index, line := range self.ReceiptLines {
		lineNumber := line.LineNumber
		if lineNumber <= 0 {
			lineNumber = index + 1
		}
		receipt.ReceiptLines = append(receipt.ReceiptLines, &models.FinanceReceiptLine{
			LineNumber: lineNumber, ReceiptLineKind: models.ReceiptLineKind(strings.ToLower(strings.TrimSpace(line.ReceiptLineKind))),
			Description: line.Description, Quantity: string(line.Quantity), QuantityUnit: line.QuantityUnit,
			UnitPriceAmount: string(line.UnitPriceAmount), LineAmount: string(line.LineAmount), TaxClassCode: line.TaxClassCode,
			DiscountedLineNumber: line.DiscountedLineNumber,
		})
	}
	return receipt
}

// Documents reads sources with the running agent's grants and reports the outcome.
type Documents interface {
	ReadReceiptSource(context.Context, string) (*ReceiptSource, error)
	ReadDocumentSource(context.Context, string, int) (*DocumentSource, error)
	Post(context.Context, *models.AgentFeedItem) error
	Note(context.Context, string) error
}

// ReceiptSource is what a receipt job reads: the receipt's source fields,
// what to call it in the run's title, and the text or the picture to show
// the model. A source with nothing to read gives the reason instead.
type ReceiptSource struct {
	Receipt              *models.FinanceReceipt
	FinanceTransactionID string
	SourceName           string
	ReceiptText          string
	Pictures             []llm.ContentPart
	UnreadableWhy        string

	// PhotoID is the photo of the library the upload was copied from, when
	// it was read because it was new; its receipt is recorded only when the
	// purchase is not recorded already.
	PhotoID string
}

// RunReadReceipt is the handler for a receipt job.
func (self *Service) RunReadReceipt(ctx context.Context, run *Run) error {
	// Whether any model can read it is asked first, before anything is
	// fetched out of the store.
	if unreadableWhy := run.Model.ReceiptModelReady(self.configuration()); unreadableWhy != "" {
		return noteReceiptRun(ctx, run, "the receipt", unreadableWhy)
	}
	source, err := run.Documents.ReadReceiptSource(ctx, run.Job.SubjectID)
	if err != nil {
		return err
	}
	if source == nil {
		return nil // the message or the upload is gone
	}
	if source.UnreadableWhy != "" {
		return noteReceiptRun(ctx, run, source.SourceName, source.UnreadableWhy)
	}
	prompt, err := run.Render("read_receipt.txt", map[string]any{
		"PersonName": run.PersonName,
		"IsPicture":  len(source.Pictures) > 0,
		"Receipt":    run.Fenced(source.ReceiptText),
	})
	if err != nil {
		return err
	}
	thinking, err := run.Model.Ask(ctx, "Reading the receipt "+source.SourceName, prompt, source.Pictures,
		models.AgentJobReadReceipt, config.AgentWorkScan, "")
	if err != nil {
		return err
	}
	answer := llm.ReadModelAnswer[receiptAnswer](thinking.Text, "isPurchase")
	if !answer.IsValid {
		run.Model.Retitle(ctx, thinking.Conversation, fmt.Sprintf("Read %s, and could not tell what the answer said: %s", source.SourceName, answer.Problem))
		return nil
	}
	if !answer.Value.IsPurchase {
		run.Model.Retitle(ctx, thinking.Conversation, fmt.Sprintf("Read %s: not a purchase, so nothing was recorded", source.SourceName))
		return nil
	}
	receipt := answer.Value.receipt()
	receipt.ReceiptSourceKind, receipt.MailID, receipt.AgentAttachmentID = source.Receipt.ReceiptSourceKind, source.Receipt.MailID, source.Receipt.AgentAttachmentID
	if source.PhotoID != "" {
		// A photo of a paper receipt is often of a purchase recorded already,
		// from its mail or from the same picture sent in a conversation.
		recorded, err := self.recordedPurchaseOf(ctx, run.Agent.ID, receipt)
		if err != nil {
			return err
		}
		if recorded != nil && recorded.AgentAttachmentID != receipt.AgentAttachmentID {
			run.Model.Retitle(ctx, thinking.Conversation, fmt.Sprintf("Read %s: the receipt from %s for %s %s is recorded already, so nothing was recorded",
				source.SourceName, recorded.MerchantName, finance.FormatReceiptAmount(recorded.TotalAmount, recorded.CurrencyCode), recorded.CurrencyCode))
			return nil
		}
	}
	// Nobody is here to ask whether a receipt that does not add up should
	// be kept, so it is kept, marked unbalanced for the person to see; nor
	// whether one that cannot be matched to the charge it was uploaded to
	// should be, so it is kept unmatched, the run saying why. A refusal
	// ends the job without a retry, since reading again would read the
	// same, so refusing either would lose the reading for good.
	recorded, err := self.RecordReceipt(ctx, run.Agent, receipt, ReceiptRecording{
		IsUnbalancedAccepted: true, FinanceTransactionID: source.FinanceTransactionID, IsRecordedWhenHandMatchRefused: true,
		AgentJobID: run.Job.ID,
	})
	if errors.Is(err, finance.ErrReceiptRefused) || errors.Is(err, db.ErrInvalidArguments) || errors.Is(err, db.ErrNotFound) {
		// What the model read cannot be a receipt; reading it again would
		// read the same, so the job ends here and says why.
		run.Model.Retitle(ctx, thinking.Conversation, fmt.Sprintf("Read %s, and recorded nothing: %s", source.SourceName, errorprefix.ForPerson(err)))
		return nil
	}
	if err != nil {
		return err
	}
	title := receiptRunTitle(recorded)
	if len(recorded.DroppedReceiptMatchReasons) > 0 {
		title += "; " + strings.Join(recorded.DroppedReceiptMatchReasons, "; ")
	}
	run.Model.Retitle(ctx, thinking.Conversation, title)
	return nil
}

// noteReceiptRun records a receipt job that read nothing, saying why.
func noteReceiptRun(ctx context.Context, run *Run, sourceName, unreadableWhy string) error {
	if sourceName == "" {
		sourceName = "the receipt"
	}
	return run.Documents.Note(ctx, fmt.Sprintf("Did not read %s: %s", sourceName, unreadableWhy))
}

// receiptRunTitle says in a line what a receipt job read and what it
// matched.
func receiptRunTitle(recorded *RecordedReceipt) string {
	stored := recorded.FinanceReceipt
	title := fmt.Sprintf("Read a receipt from %s for %s %s", stored.MerchantName,
		finance.FormatReceiptAmount(stored.TotalAmount, stored.CurrencyCode), stored.CurrencyCode)
	if stored.ReceiptCheckState == models.ReceiptCheckStateUnbalanced {
		title += " (" + finance.ReceiptCheckDifferenceWords(finance.FormatReceiptAmount(stored.CheckDifferenceAmount, stored.CurrencyCode), stored.CurrencyCode) + ")"
	}
	if recorded.HandMatchRefusalReason != "" && len(stored.ReceiptMatches) == 0 {
		title += ": not matched to the charge it was uploaded to, since " + strings.TrimSuffix(recorded.HandMatchRefusalReason, ".")
		if candidateCount := len(recorded.ReceiptMatchCandidates); candidateCount > 0 {
			title += fmt.Sprintf("; %s it could explain", countOf(candidateCount, "charge", "charges"))
		}
		return title
	}
	switch {
	case len(stored.ReceiptMatches) == 1:
		title += ": matched to the charge of " + finance.FormatReceiptAmount(stored.ReceiptMatches[0].MatchedAmount, stored.CurrencyCode)
	case len(stored.ReceiptMatches) > 1:
		title += fmt.Sprintf(": matched to %d charges", len(stored.ReceiptMatches))
	case len(recorded.ReceiptMatchCandidates) > 0:
		title += fmt.Sprintf(": not matched, %s it could explain", countOf(len(recorded.ReceiptMatchCandidates), "charge", "charges"))
	default:
		title += ": no charge it could explain was found"
	}
	return title
}
