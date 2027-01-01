package finance

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// The finance imports are the files read into finance in the background,
// newest first: a tax document, a statement read from a picture or a PDF,
// an OFX statement mailed in, a receipt. Each is a job of the agent's,
// with the run that read it, so the person sees what is waiting, what is
// being read and what came of each one, without opening the runs.

// FinanceImportKind is what a file was read as.
type FinanceImportKind string

// The kinds of import.
const (
	FinanceImportTaxDocument FinanceImportKind = "tax_document"
	FinanceImportStatement   FinanceImportKind = "statement"
	FinanceImportReceipt     FinanceImportKind = "receipt"
)

// FinanceImportSource is where a file came from: handed in (shared or
// uploaded), a backed-up photo the reading of new photos picked out, or a
// message.
type FinanceImportSource string

// The sources of an import.
const (
	FinanceImportSourceUpload FinanceImportSource = "upload"
	FinanceImportSourcePhoto  FinanceImportSource = "photo"
	FinanceImportSourceMail   FinanceImportSource = "mail"
)

// financeImportJobKinds are the jobs that read a file into finance, and
// what each reads it as.
var financeImportJobKinds = map[models.AgentJobKind]FinanceImportKind{
	models.AgentJobTaxDocument:     FinanceImportTaxDocument,
	models.AgentJobTaxMail:         FinanceImportTaxDocument,
	models.AgentJobStatementPhoto:  FinanceImportStatement,
	models.AgentJobStatementImport: FinanceImportStatement,
	models.AgentJobReadReceipt:     FinanceImportReceipt,
}

// FinanceImportsArguments bound the listing.
type FinanceImportsArguments struct {
	Limit  *int `json:"limit" graphapi:"nullable"`
	Offset *int `json:"offset" graphapi:"nullable"`
}

// FinanceImport is one file read into finance: what it was read as, where
// it came from, how far its job is, and what came of it.
type FinanceImport struct {
	AgentJobID          string                `json:"agentJobId"`
	FinanceImportKind   FinanceImportKind     `json:"financeImportKind"`
	FinanceImportSource FinanceImportSource   `json:"financeImportSource"`
	AgentJobStatus      models.AgentJobStatus `json:"agentJobStatus"`

	// FileName is the file's name, or the subject of the message it came
	// in; empty when the file or the message is gone.
	FileName string `json:"fileName"`

	// AgentAttachmentID is the file read, to show or open it, with its
	// type; empty for a message, or when the file is gone.
	AgentAttachmentID     string `json:"agentAttachmentId"`
	AttachmentContentType string `json:"attachmentContentType"`

	// MailboxItemID is the message the file came in, to open it; empty for
	// an upload, or when the message is gone from the mailbox.
	MailboxItemID string `json:"mailboxItemId"`

	QueuedAt   time.Time  `json:"queuedAt"`
	FinishedAt *time.Time `json:"finishedAt" graphapi:"nullable"`

	// OutcomeText is what its run says: what it is reading while it runs,
	// what came of it once done, or why the job failed; empty while it
	// waits.
	OutcomeText string `json:"outcomeText"`

	// RunConversationID is the run that read it, for its whole transcript;
	// empty until one ran.
	RunConversationID string `json:"runConversationId"`

	// ImportedRecordCount is how many receipts, tax forms and transactions
	// the job created, and the ids after it are what to open: the
	// receipts, the tax forms, and the finance accounts the transactions
	// are on. All zero or empty for an import from before records
	// remembered their job.
	ImportedRecordCount int      `json:"importedRecordCount"`
	FinanceReceiptIDs   []string `json:"financeReceiptIds"`
	FinanceTaxFormIDs   []string `json:"financeTaxFormIds"`
	FinanceAccountIDs   []string `json:"financeAccountIds"`

	// TaxYear is the year of the first tax form it made, to open the taxes
	// of that year; zero when it made none.
	TaxYear int `json:"taxYear"`

	// IsNothingImported says the job finished and made nothing, and
	// OutcomeReason is why when it did, or the outcome without the file's
	// name otherwise.
	IsNothingImported bool   `json:"isNothingImported"`
	OutcomeReason     string `json:"outcomeReason"`
}

// FinanceImportPage is one page of imports and how many there are.
type FinanceImportPage struct {
	FinanceImports []*FinanceImport `json:"financeImports"`
	HasMore        bool             `json:"hasMore"`
	TotalCount     int64            `json:"totalCount"`
}

func (self *FinanceResolver) FinanceImports(ctx context.Context, arguments FinanceImportsArguments) (*FinanceImportPage, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		if errors.Is(err, agent.ErrUnavailable) {
			return &FinanceImportPage{FinanceImports: []*FinanceImport{}}, nil
		}
		return nil, err
	}
	limit, offset := 50, 0
	if arguments.Limit != nil && *arguments.Limit > 0 {
		limit = min(*arguments.Limit, 200)
	}
	if arguments.Offset != nil {
		offset = max(*arguments.Offset, 0)
	}
	kinds := make([]models.AgentJobKind, 0, len(financeImportJobKinds))
	for kind := range financeImportJobKinds {
		kinds = append(kinds, kind)
	}
	filter := &db.AgentJobFilter{AgentID: found.ID, Kinds: kinds}
	tx := api.ContextTransaction(ctx)
	jobs, err := tx.ListAgentJobs(filter, &db.Options{Limit: uint64(limit), Offset: uint64(offset)})
	if err != nil {
		return nil, err
	}
	total, err := tx.CountAgentJobs(filter)
	if err != nil {
		return nil, err
	}
	jobIds := make([]string, 0, len(jobs))
	for _, job := range jobs {
		jobIds = append(jobIds, job.ID)
	}
	records, err := tx.ListFinanceImportRecords(found.ID, jobIds)
	if err != nil {
		return nil, err
	}
	page := &FinanceImportPage{FinanceImports: make([]*FinanceImport, 0, len(jobs)), HasMore: int64(offset+len(jobs)) < total, TotalCount: total}
	for _, job := range jobs {
		financeImport, err := financeImportOf(tx, found.ID, job, records[job.ID])
		if err != nil {
			return nil, err
		}
		page.FinanceImports = append(page.FinanceImports, financeImport)
	}
	return page, nil
}

// financeImportOf is a job as an import: its file, and its last run.
func financeImportOf(tx db.Transaction, agentId string, job *models.AgentJob, records *db.FinanceImportRecords) (*FinanceImport, error) {
	financeImport := &FinanceImport{
		FinanceReceiptIDs: []string{}, FinanceTaxFormIDs: []string{}, FinanceAccountIDs: []string{},
		AgentJobID: job.ID, FinanceImportKind: financeImportJobKinds[job.Kind], FinanceImportSource: FinanceImportSourceUpload,
		AgentJobStatus: job.Status, QueuedAt: job.CreatedAt, FinishedAt: job.FinishedAt,
	}
	// A job of a message names the message; the others an upload, which
	// is a backed-up photo's copy when it carries the photo.
	isOfMail := job.MailboxID != "" || job.Kind == models.AgentJobTaxMail || job.Kind == models.AgentJobStatementImport
	if isOfMail {
		financeImport.FinanceImportSource = FinanceImportSourceMail
		mail, err := tx.GetMail(job.SubjectID, nil)
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			return nil, err
		}
		if mail != nil {
			financeImport.FileName = mail.Subject
			items, err := tx.ListItemsByMail(mail.ID)
			if err != nil {
				return nil, err
			}
			for _, item := range items {
				if !item.Deleted {
					financeImport.MailboxItemID = item.ID
					break
				}
			}
		}
	} else {
		attachment, err := tx.GetAgentAttachment(job.SubjectID)
		if err != nil {
			return nil, err
		}
		if attachment != nil && attachment.AgentID == agentId {
			financeImport.FileName = attachment.Name
			financeImport.AgentAttachmentID, financeImport.AttachmentContentType = attachment.ID, attachment.ContentType
			if attachment.PhotoID != "" {
				financeImport.FinanceImportSource = FinanceImportSourcePhoto
			}
		}
	}
	runs, err := tx.ListAgentRuns(agentId, &db.AgentRunFilter{JobID: job.ID}, &db.Options{Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(runs) > 0 {
		financeImport.RunConversationID = runs[0].ID
		financeImport.OutcomeText = importOutcome(runs[0].Title, financeImport.FileName)
	}
	if job.Status == models.AgentJobDead && job.Error != "" {
		financeImport.OutcomeText = job.Error
	}
	if records != nil {
		financeImport.FinanceReceiptIDs, financeImport.FinanceTaxFormIDs, financeImport.FinanceAccountIDs = records.FinanceReceiptIDs, records.FinanceTaxFormIDs, records.FinanceAccountIDs
		financeImport.TaxYear = records.TaxYear
		financeImport.ImportedRecordCount = len(records.FinanceReceiptIDs) + len(records.FinanceTaxFormIDs) + records.FinanceTransactionCount
	}
	financeImport.IsNothingImported = isNothingImported(job.Status, financeImport.ImportedRecordCount, financeImport.OutcomeText)
	financeImport.OutcomeReason = outcomeReason(financeImport.OutcomeText, financeImport.IsNothingImported)
	return financeImport, nil
}

// isNothingImported says a finished job made nothing. A job that made
// records is not; one that made none is judged by its outcome's words,
// since a job from before records remembered theirs made some all the
// same, and so does one that read a paystub, which is not linked.
func isNothingImported(status models.AgentJobStatus, importedRecordCount int, outcomeText string) bool {
	if status != models.AgentJobDone || importedRecordCount > 0 {
		return false
	}
	return outcomeSaysNothingImported(outcomeText)
}

// outcomeSaysNothingImported reads the words a run's title says when it
// made nothing: the one place those words are listed.
func outcomeSaysNothingImported(outcomeText string) bool {
	lowered := strings.ToLower(strings.TrimSpace(outcomeText))
	for _, prefix := range []string{"imported nothing", "not read", "did not read"} {
		if strings.HasPrefix(lowered, prefix) {
			return true
		}
	}
	for _, phrase := range []string{"recorded nothing", "nothing was recorded", "imported nothing", "could not tell what the answer said"} {
		if strings.Contains(lowered, phrase) {
			return true
		}
	}
	return strings.HasPrefix(lowered, "0 transactions added")
}

// readNamePrefix is what a run's title starts with before the reason or
// the result: "Read <name>: ", "Read "<name>": ", "Read <name>, and
// recorded nothing: " and the like. The name is quoted, or runs to the
// first colon or comma.
var readNamePrefix = regexp.MustCompile(`^(?:Read|Did not read) (?:"(?:[^"\\]|\\.)*"|[^:,]*?)(?:, and [a-z ]+)?: `)

// outcomeReason is an outcome as the reason shown beside it. For an import
// that made nothing, the words after "Imported nothing: ", "Not read: " or
// the reading's "Read <name>: ", which say why; for one that made
// something, only a quoted name's "Read "<name>": " comes off, since what
// it read is part of what came of it.
func outcomeReason(outcomeText string, isNothingImported bool) string {
	reason := strings.TrimSpace(outcomeText)
	if isNothingImported {
		for _, prefix := range []string{"Imported nothing: ", "Recorded nothing: ", "Not read: "} {
			reason = strings.TrimPrefix(reason, prefix)
		}
		reason = readNamePrefix.ReplaceAllString(reason, "")
		reason = strings.TrimPrefix(reason, "Imported nothing: ")
	} else if strings.HasPrefix(reason, `Read "`) {
		reason = readNamePrefix.ReplaceAllString(reason, "")
	}
	if reason == "" {
		return reason
	}
	return upperFirst(reason)
}

// upperFirst is text with its first letter in capitals.
func upperFirst(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}

// importOutcome is a run's title as what came of an import: the reading's
// own words with the file's name taken off their front, since the list
// shows the file beside them ("Read picture-1.jpg: 2 transactions added to
// Example Bank" says "2 transactions added to Example Bank").
func importOutcome(title, fileName string) string {
	title = strings.TrimSpace(title)
	if fileName == "" {
		return title
	}
	// A name is written as it is, or quoted when it came from a message's
	// subject.
	for _, name := range []string{fileName, strconv.Quote(fileName)} {
		for _, prefix := range []string{"Read " + name + ": ", "Read " + name + ", and ", "Did not read " + name + ": "} {
			if rest, isCut := strings.CutPrefix(title, prefix); isCut && rest != "" {
				if strings.HasPrefix(prefix, "Did not read") {
					return "Not read: " + rest
				}
				return upperFirst(rest)
			}
		}
	}
	return title
}
