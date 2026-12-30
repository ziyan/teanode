package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/financejobs"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func (self *Agent) QueueReceiptReading(tx db.Transaction, agentId, mailboxId, sourceId, financeTransactionId string) (*models.AgentJob, error) {
	return self.financeJobs().QueueReceiptReading(tx, agentId, mailboxId, sourceId, financeTransactionId)
}

func (self *Agent) QueueStatementReading(tx db.Transaction, agentId, attachmentId string) (*models.AgentJob, error) {
	return self.financeJobs().QueueStatementReading(tx, agentId, attachmentId)
}

func (self *Agent) runReadReceipt(ctx context.Context, run *Run) error {
	return self.financeJobs().RunReadReceipt(ctx, self.financeRun(run))
}

func (self *Agent) runReadTaxDocument(ctx context.Context, run *Run) error {
	return self.financeJobs().RunReadTaxDocument(ctx, self.financeRun(run))
}

func (self *Agent) runReadStatementPhoto(ctx context.Context, run *Run) error {
	return self.financeJobs().RunReadStatementPhoto(ctx, self.financeRun(run))
}

// queueReceiptReading queues the receipt job for a message sorting just
// called a receipt: only on a server that offers finance, for a person
// with a finance account to match it to, and never for one the filter put
// in Junk or the person in the Trash.
func (self *Agent) queueReceiptReading(tx db.Transaction, run *Run, mail *models.Mail, insight *models.MailInsight) error {
	if insight.Category != "receipt" || run.Mailbox == nil || !financejobs.IsFinanceOffered(run.Configuration()) {
		return nil
	}
	financeAccounts, err := tx.ListFinanceAccounts(run.Agent.ID, "")
	if err != nil || len(financeAccounts) == 0 {
		return err
	}
	isFiled, err := self.filedAway(tx, run.Mailbox.ID, mail.ID)
	if err != nil || isFiled {
		return err
	}
	_, err = self.QueueReceiptReading(tx, run.Agent.ID, run.Mailbox.ID, mail.ID, "")
	return err
}

// receiptModelReady says why no model can read the receipt, or "" when one
// can: the one the bulk work runs on, which is also the one the night shows
// pictures to.
func (self *Agent) receiptModelReady(configuration *config.Configuration) string {
	if !self.canThink(configuration) || self.settings.Registry == nil {
		return "no model is configured to read it"
	}
	if _, _, err := self.settings.Registry.ForModel(configuration.Agent.Models.ForWork(config.AgentWorkScan)); err != nil {
		return "no model is configured to read it"
	}
	return ""
}

type financeDocuments struct {
	agent *Agent
	run   *Run
}

func (self financeDocuments) Post(ctx context.Context, card *models.AgentFeedItem) error {
	_, _, err := self.agent.PostFeedItem(ctx, &FeedPost{AgentID: self.run.Agent.ID, Item: card})
	return err
}

func (self financeDocuments) Note(ctx context.Context, title string) error {
	return self.run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		_, err := noteRun(tx, self.run, title)
		return err
	})
}

// ReadReceiptSource reads a receipt job's source: the stored message of a
// mailbox the person still grants, or an upload of the person's. Nil when
// it is gone.
func (self financeDocuments) ReadReceiptSource(ctx context.Context, sourceId string) (*financejobs.ReceiptSource, error) {
	run := self.run
	if run.Job.MailboxID != "" {
		if run.Mailbox == nil || run.Source == nil || !run.Source.Granted {
			return &financejobs.ReceiptSource{UnreadableWhy: "the mailbox is no longer granted to the agent"}, nil
		}
		var mail *models.Mail
		if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
			mail, err = tx.GetMail(sourceId, nil)
			return err
		}); err != nil {
			return nil, err
		}
		if mail == nil {
			return nil, nil
		}
		messageContext, err := BuildMessageContext(ctx, run.Storage(), mail, messageBodyCharactersMost, false)
		if err != nil {
			// The message is stored just after the delivery commits; a job
			// that runs first tries again on the ladder.
			return nil, errorprefix.Errorf("agent: the message with the receipt cannot be read yet: %w", err)
		}
		return &financejobs.ReceiptSource{
			Receipt:     &models.FinanceReceipt{ReceiptSourceKind: models.ReceiptSourceKindMail, MailID: mail.ID},
			SourceName:  fmt.Sprintf("%q", mail.Subject),
			ReceiptText: messageContext.Render(),
		}, nil
	}
	var attachment *models.AgentAttachment
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		attachment, err = tx.GetAgentAttachment(sourceId)
		return err
	}); err != nil {
		return nil, err
	}
	if attachment == nil || attachment.AgentID != run.Agent.ID {
		return nil, nil
	}
	source := &financejobs.ReceiptSource{
		Receipt:              &models.FinanceReceipt{ReceiptSourceKind: models.ReceiptSourceKindAttachment, AgentAttachmentID: attachment.ID},
		FinanceTransactionID: attachment.FinanceTransactionID, SourceName: attachment.Name, PhotoID: attachment.PhotoID,
	}
	if attachment.IsTaxDocument {
		// A paystub's or a tax form's file holds the person's taxpayer
		// number, and is read only by its own job, which masks it.
		source.UnreadableWhy = "it was handed in as a paystub or a W-2, not a receipt"
		return source, nil
	}
	switch {
	case IsImageAttachment(attachment.ContentType):
		if attachment.Size > attachmentImageBytes {
			source.UnreadableWhy = fmt.Sprintf("the picture is %s, larger than a model takes", formatBytes(attachment.Size))
			return source, nil
		}
		if run.Storage() == nil {
			return nil, errorprefix.Errorf("agent: there is no storage to read the picture of the receipt from")
		}
		content, err := run.Storage().GetFile(ctx, attachment.ID)
		if err != nil {
			return nil, errorprefix.Errorf("agent: the picture of the receipt cannot be read yet: %w", err)
		}
		source.Pictures = []llm.ContentPart{{Type: "image", MediaType: attachment.ContentType, Data: content}}
	case strings.TrimSpace(attachment.Text) != "":
		source.ReceiptText = attachment.Text
	case IsPDFAttachment(attachment):
		return source, readReceiptPdf(ctx, run, attachment, source)
	default:
		source.UnreadableWhy = "no text could be read out of it here; upload a photo, a screenshot or a PDF of it"
	}
	return source, nil
}

// receiptPdfPageCount is the most pages of a scanned PDF receipt shown to
// the model: a receipt is a page or two, and every page is a picture's
// worth of tokens.
const receiptPdfPageCount = 3

// readReceiptPdf reads a PDF receipt with no text kept on its row: its
// text when it has a text layer (an upload from before the server could
// read one), else its first pages as pictures, as a scan is.
func readReceiptPdf(ctx context.Context, run *Run, attachment *models.AgentAttachment, source *financejobs.ReceiptSource) error {
	if run.Storage() == nil {
		return errorprefix.Errorf("agent: there is no storage to read the PDF of the receipt from")
	}
	content, err := run.Storage().GetFile(ctx, attachment.ID)
	if err != nil {
		return errorprefix.Errorf("agent: the PDF of the receipt cannot be read yet: %w", err)
	}
	if !isPdfContent(content) {
		source.UnreadableWhy = "it is named a PDF but is not one"
		return nil
	}
	text, err := readPdfText(ctx, content)
	if errors.Is(err, ErrPDFReaderMissing) {
		source.UnreadableWhy = "this server cannot read PDFs, so upload a photo or a screenshot of it"
		return nil
	}
	if err != nil {
		source.UnreadableWhy = "the PDF could not be read: " + errorprefix.ForPerson(err)
		return nil
	}
	if text != "" {
		source.ReceiptText = finance.MaskTaxpayerNumbersInFile(text)
		return nil
	}
	pages, err := renderPdfPages(ctx, content, receiptPdfPageCount)
	if errors.Is(err, ErrPDFReaderMissing) {
		source.UnreadableWhy = "the PDF has no text and this server cannot render PDFs, so upload a photo or a screenshot of it"
		return nil
	}
	if err != nil {
		source.UnreadableWhy = "the PDF has no text and could not be rendered: " + errorprefix.ForPerson(err)
		return nil
	}
	for _, page := range pages {
		if len(page) > attachmentImageBytes {
			continue
		}
		source.Pictures = append(source.Pictures, llm.ContentPart{Type: "image", MediaType: "image/png", Data: page})
	}
	if len(source.Pictures) == 0 {
		source.UnreadableWhy = "the PDF has no text, and no page of it renders to a picture small enough for a model"
	}
	return nil
}

// ReadDocumentSource reads a job's upload out of storage: a picture as it
// is, a PDF's text (its first pdfPageCount pages as pictures when it has
// none), a text file's text. Nil when the upload is gone or not the
// agent's.
func (self financeDocuments) ReadDocumentSource(ctx context.Context, attachmentId string, pdfPageCount int) (*financejobs.DocumentSource, error) {
	run := self.run
	var attachment *models.AgentAttachment
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		attachment, err = tx.GetAgentAttachment(attachmentId)
		return err
	}); err != nil {
		return nil, err
	}
	if attachment == nil || attachment.AgentID != run.Agent.ID {
		return nil, nil
	}
	source := &financejobs.DocumentSource{Attachment: attachment}
	if run.Storage() == nil {
		return nil, errorprefix.Errorf("agent: there is no storage to read the document from")
	}
	content, err := run.Storage().GetFile(ctx, attachment.ID)
	if err != nil {
		return nil, errorprefix.Errorf("agent: the document cannot be read yet: %w", err)
	}
	switch {
	case IsImageAttachment(attachment.ContentType):
		source.IsImage = true
		if len(content) > attachmentImageBytes {
			source.UnreadableWhy = fmt.Sprintf("the picture is %s, larger than a model takes", formatBytes(int64(len(content))))
			return source, nil
		}
		source.Pictures = []llm.ContentPart{{Type: "image", MediaType: attachment.ContentType, Data: content}}
	case isPdfContent(content):
		text, err := readPdfText(ctx, content)
		if errors.Is(err, ErrPDFReaderMissing) {
			source.UnreadableWhy = "this server cannot read PDFs, so upload a photo or a screenshot of it"
			return source, nil
		}
		if err != nil {
			source.UnreadableWhy = "the PDF could not be read: " + errorprefix.ForPerson(err)
			return source, nil
		}
		if strings.TrimSpace(text) != "" {
			source.DocumentText = text
			return source, nil
		}
		pages, err := renderPdfPages(ctx, content, pdfPageCount)
		if err != nil {
			source.UnreadableWhy = "the PDF has no text and could not be rendered: " + errorprefix.ForPerson(err)
			return source, nil
		}
		for _, page := range pages {
			if len(page) <= attachmentImageBytes {
				source.Pictures = append(source.Pictures, llm.ContentPart{Type: "image", MediaType: "image/png", Data: page})
			}
		}
		if len(source.Pictures) == 0 {
			source.UnreadableWhy = "the PDF has no text, and no page of it renders to a picture small enough for a model"
		}
	case utf8.Valid(content) && IsTextAttachment(attachment.Name, attachment.ContentType):
		source.DocumentText = string(content)
	default:
		source.UnreadableWhy = "it is not a PDF, a picture or a text file"
	}
	return source, nil
}
