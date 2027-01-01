package finance_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	financeapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/finance"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A screenshot handed in is queued to be read as a statement, and the list
// of imports shows it waiting, by its name; an OFX file is refused, since
// it needs no reading, and somebody else's upload is not found.
func TestReadStatementQueuesAScreenshotThatTheImportsList(test *testing.T) {
	fixture, _, _ := newStatementFixture(test)
	upload := func(name, contentType string) *models.AgentAttachment {
		var attachment *models.AgentAttachment
		dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
			var err error
			if attachment, err = tx.CreateAgentAttachment(&models.AgentAttachment{AgentID: fixture.ownerAgent.ID, Name: name, ContentType: contentType, Size: 10}); err != nil {
				test.Fatal(err)
			}
		})
		return attachment
	}
	screenshot := upload("picture-1.jpg", "image/jpeg")
	statement := upload("Invented Card Transactions.ofx", "application/octet-stream")
	var reading *financeapi.StatementReadingView
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		var err error
		if reading, err = fixture.resolver.ReadStatement(ctx, financeapi.ReadStatementArguments{AgentAttachmentID: screenshot.ID}); err != nil {
			test.Fatalf("ReadStatement: %s", err)
		}
		if _, err := fixture.resolver.ReadStatement(ctx, financeapi.ReadStatementArguments{AgentAttachmentID: statement.ID}); !errors.Is(err, api.ErrInvalidArguments) {
			test.Errorf("an OFX file answered %v", err)
		}
	})
	if reading.AgentAttachmentID != screenshot.ID || reading.AgentJobID == "" {
		test.Fatalf("reading %+v", reading)
	}
	fixture.as(test, fixture.stranger, func(ctx context.Context, tx db.Transaction) {
		if _, err := fixture.resolver.ReadStatement(ctx, financeapi.ReadStatementArguments{AgentAttachmentID: screenshot.ID}); !errors.Is(err, api.ErrNotFound) {
			test.Errorf("somebody else's upload answered %v", err)
		}
	})
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		page, err := fixture.resolver.FinanceImports(ctx, financeapi.FinanceImportsArguments{})
		if err != nil {
			test.Fatalf("FinanceImports: %s", err)
		}
		if page.TotalCount != 1 || len(page.FinanceImports) != 1 || page.HasMore {
			test.Fatalf("page %+v", page)
		}
		listed := page.FinanceImports[0]
		if listed.AgentJobID != reading.AgentJobID || listed.FinanceImportKind != financeapi.FinanceImportStatement || listed.FinanceImportSource != financeapi.FinanceImportSourceUpload ||
			listed.AgentJobStatus != models.AgentJobQueued || listed.FileName != "picture-1.jpg" || listed.OutcomeText != "" ||
			listed.AgentAttachmentID != screenshot.ID || listed.AttachmentContentType != "image/jpeg" || listed.MailboxItemID != "" {
			test.Errorf("listed %+v", listed)
		}
	})
	fixture.as(test, fixture.stranger, func(ctx context.Context, tx db.Transaction) {
		page, err := fixture.resolver.FinanceImports(ctx, financeapi.FinanceImportsArguments{})
		if err != nil || page.TotalCount != 0 {
			test.Errorf("somebody else sees %+v %v", page, err)
		}
	})
}

// What came of an import is the reading's own words without the file's
// name in front, which the list shows beside them.
func TestImportOutcomeTakesTheFileNameOff(test *testing.T) {
	test.Parallel()
	for title, wanted := range map[string]string{
		"Read picture-1.jpg: 2 transactions added to Example Bank ··4821":                   "2 transactions added to Example Bank ··4821",
		"Read picture-1.jpg, and imported nothing: it shows no transactions of one account": "Imported nothing: it shows no transactions of one account",
		"Did not read picture-1.jpg: it is not a PDF, a picture or a text file":             "Not read: it is not a PDF, a picture or a text file",
		"Reading the statement picture-1.jpg":                                               "Reading the statement picture-1.jpg",
	} {
		if have := financeapi.ImportOutcome(title, "picture-1.jpg"); have != wanted {
			test.Errorf("%q: %q, not %q", title, have, wanted)
		}
	}
}

// A message's subject is quoted in a run's title, and is cut off the front
// of the outcome as an unquoted file name is.
func TestImportOutcomeTakesAQuotedNameOff(test *testing.T) {
	test.Parallel()
	for title, wanted := range map[string]string{
		`Read "Your invented order": not a purchase, so nothing was recorded`:    "Not a purchase, so nothing was recorded",
		`Read "Your invented order", and recorded nothing: the total is missing`: "Recorded nothing: the total is missing",
		`Did not read "Your invented order": no model is configured to read it`:  "Not read: no model is configured to read it",
	} {
		if have := financeapi.ImportOutcome(title, "Your invented order"); have != wanted {
			test.Errorf("%q: %q, not %q", title, have, wanted)
		}
	}
}

// Every outcome that imported nothing says so the same way, and why.
func TestOutcomeReasonAndNothingImported(test *testing.T) {
	test.Parallel()
	for _, example := range []struct {
		status       models.AgentJobStatus
		count        int
		outcome      string
		isNothing    bool
		wantedReason string
	}{
		{models.AgentJobDone, 0, "Imported nothing: it shows no transactions of one account", true, "It shows no transactions of one account"},
		{models.AgentJobDone, 0, "Not read: it is not a PDF", true, "It is not a PDF"},
		{models.AgentJobDone, 0, "Not a purchase, so nothing was recorded", true, "Not a purchase, so nothing was recorded"},
		{models.AgentJobDone, 0, `Read "Invented order": not a purchase, so nothing was recorded`, true, "Not a purchase, so nothing was recorded"},
		{models.AgentJobDone, 0, `Read "Invented order", and recorded nothing: the total is missing`, true, "The total is missing"},
		{models.AgentJobDone, 0, "Read Invented order, and recorded nothing: the total is missing", true, "The total is missing"},
		{models.AgentJobDone, 0, "Recorded nothing: the total is missing", true, "The total is missing"},
		{models.AgentJobDone, 0, "0 transactions added to Invented Card ··1234", true, "0 transactions added to Invented Card ··1234"},
		{models.AgentJobDone, 0, "2 transactions added to Invented Card ··1234", false, "2 transactions added to Invented Card ··1234"},
		{models.AgentJobDone, 0, `Read "Invented order": a receipt from Example Shop for 5.00 USD`, false, "A receipt from Example Shop for 5.00 USD"},
		{models.AgentJobDone, 1, "Imported nothing: odd words", false, "Imported nothing: odd words"},
		{models.AgentJobQueued, 0, "", false, ""},
		{models.AgentJobDead, 0, "Not read: it failed", false, "Not read: it failed"},
	} {
		isNothing := financeapi.IsNothingImported(example.status, example.count, example.outcome)
		if isNothing != example.isNothing {
			test.Errorf("%q with %d records: isNothingImported %t", example.outcome, example.count, isNothing)
		}
		if reason := financeapi.OutcomeReason(example.outcome, isNothing); reason != example.wantedReason {
			test.Errorf("%q: reason %q, not %q", example.outcome, reason, example.wantedReason)
		}
	}
}

// An import lists what its job created: the receipts and tax forms to open,
// the transactions as a count with their account, and only a finished job
// that created nothing says nothing was imported.
func TestFinanceImportsListWhatTheirJobsCreated(test *testing.T) {
	fixture, _, _ := newStatementFixture(test)
	_, account, transactions := fixture.seedFinanceSource(test)
	var receiptId string
	var jobIds []string
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		for index := range 3 {
			attachment, err := tx.CreateAgentAttachment(&models.AgentAttachment{AgentID: fixture.ownerAgent.ID, Name: "file-" + string(rune('a'+index)) + ".jpg", ContentType: "image/jpeg", Size: 10})
			if err != nil {
				test.Fatal(err)
			}
			job, err := tx.EnqueueAgentJob(&models.AgentJob{AgentID: fixture.ownerAgent.ID, Kind: models.AgentJobReadReceipt, SubjectID: attachment.ID})
			if err != nil {
				test.Fatal(err)
			}
			jobIds = append(jobIds, job.ID)
		}
		receipt, err := tx.PutFinanceReceipt(&models.FinanceReceipt{
			AgentID: fixture.ownerAgent.ID, AgentJobID: jobIds[0], ReceiptSourceKind: models.ReceiptSourceKindGmailMessage, GmailMessageID: "message-invented-1",
			MerchantName: "Corner Grocer", PurchasedOn: "2026-09-10", CurrencyCode: "usd", TotalAmount: "5.00",
			ReceiptCheckState: models.ReceiptCheckStateBalanced, CheckDifferenceAmount: "0",
		})
		if err != nil {
			test.Fatal(err)
		}
		receiptId = receipt.ID
		if err := tx.SetFinanceTransactionsAgentJob(fixture.ownerAgent.ID, []string{transactions[0].ID, transactions[1].ID}, jobIds[1]); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, fixture.database, `UPDATE "agent_job" SET "status" = 'done', "finished_at" = now()`)
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		page, err := fixture.resolver.FinanceImports(ctx, financeapi.FinanceImportsArguments{})
		if err != nil {
			test.Fatalf("FinanceImports: %s", err)
		}
		byJob := map[string]*financeapi.FinanceImport{}
		for _, listed := range page.FinanceImports {
			byJob[listed.AgentJobID] = listed
		}
		receiptImport, statementImport, emptyImport := byJob[jobIds[0]], byJob[jobIds[1]], byJob[jobIds[2]]
		if receiptImport.ImportedRecordCount != 1 || len(receiptImport.FinanceReceiptIDs) != 1 || receiptImport.FinanceReceiptIDs[0] != receiptId || receiptImport.IsNothingImported {
			test.Errorf("receipt import %+v", receiptImport)
		}
		if statementImport.ImportedRecordCount != 2 || len(statementImport.FinanceAccountIDs) != 1 || statementImport.FinanceAccountIDs[0] != account.ID {
			test.Errorf("statement import %+v", statementImport)
		}
		if emptyImport.ImportedRecordCount != 0 || len(emptyImport.FinanceReceiptIDs) != 0 || emptyImport.IsNothingImported {
			// Its outcome says nothing, so the words cannot call it empty.
			test.Errorf("empty import %+v", emptyImport)
		}
	})
}
