package apigraph

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/mailer"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/util/mailparse"
	"github.com/ziyan/teanode/internal/util/security"
)

type submissionApiMailer struct {
	mailer.Mailer
	acceptCount int
	domainId    string
}

func (self *submissionApiMailer) Send(context.Context, *mailparse.Envelope, *mailer.Message) error {
	return errorprefix.New("apigraph: legacy Send must not be used")
}

func (self *submissionApiMailer) AcceptSubmission(_ context.Context, transaction db.Transaction, envelope *mailparse.Envelope, message *mailer.Message) (*models.Mail, error) {
	self.acceptCount++
	mail, err := transaction.CreateMail(&models.Mail{DomainID: self.domainId, Subject: message.Subject, MessageID: "<" + security.NewULID() + "@example.com>"}, nil)
	if err != nil {
		return nil, err
	}
	sent, err := transaction.GetFolderByKind(envelope.MailboxID, models.MailboxFolderKindSent)
	if err != nil {
		return nil, err
	}
	if _, err := transaction.AddItem(sent.ID, mail.ID, "", models.MailboxItemFlags{}); err != nil {
		return nil, err
	}
	return mail, nil
}

func submissionApiFixture(test *testing.T) (db.Database, *graph, *api.Principal, SendMailboxMessageArguments, *submissionApiMailer) {
	test.Helper()
	fixture := graphtest.NewSubmission(test)
	database, principal := fixture.Database, fixture.Principal
	sender := &submissionApiMailer{domainId: fixture.DomainID}
	arguments := SendMailboxMessageArguments{SubmissionID: "fixture-send", Message: MailboxMessageParameters{From: "sender@example.com", To: []string{"recipient@example.net"}, Subject: "Fixture", TextContent: "Fixture content"}}
	arguments.MailboxID = fixture.MailboxID
	arguments.Message.DraftItemID = fixture.DraftItemID
	resolver := &graph{database: database, config: config.NewMemoryStore(config.Default()), mailer: sender}
	resolver.initializeMailbox()
	return database, resolver, principal, arguments, sender
}

func TestMailboxSendSchemaAcceptsLegacyAndIdentifiedRequests(test *testing.T) {
	test.Parallel()
	resolver := &graph{schema: buildSchemaForValidation(test)}
	for _, document := range []string{
		`mutation ($mailboxId: String!, $submissionId: String!) { CancelMailboxSubmission(mailboxId: $mailboxId, submissionId: $submissionId) { submissionId mailId sentItemId acceptedAt isReconciled } }`,
		`query ($mailboxId: String!, $submissionId: String!) { GetMailboxSubmission(mailboxId: $mailboxId, submissionId: $submissionId) { submissionId mailId sentItemId acceptedAt isReconciled } }`,
		`mutation ($mailboxId: String!, $message: MailboxMessageParametersInput!) { SendMailboxMessage(mailboxId: $mailboxId, message: $message) { mail { id } item { id } } }`,
		`mutation ($mailboxId: String!, $message: MailboxMessageParametersInput!, $submissionId: String) { SendMailboxMessage(mailboxId: $mailboxId, message: $message, submissionId: $submissionId) { mail { id } item { id } } }`,
	} {
		if _, rejected := resolver.prepareGraphRequest(&graphRequest{Query: document}); rejected != nil {
			test.Fatalf("send schema rejected document: %v", rejected.Errors)
		}
	}
}

func TestDraftSubmissionLookupSurvivesRemovalAndChecksOwner(test *testing.T) {
	test.Parallel()
	database, resolver, principal, arguments, _ := submissionApiFixture(test)
	lookup := GetMailboxDraftSubmissionArguments{MailboxID: arguments.MailboxID, DraftItemID: arguments.Message.DraftItemID}
	var mailId string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(test.Context(), principal), transaction)
		accepted, err := resolver.SendMailboxMessage(ctx, arguments)
		if err != nil {
			test.Fatal(err)
		}
		mailId = accepted.Mail.ID
	})
	if err := mailer.NewSubmissionReconciler(database).RunOnce(test.Context()); err != nil {
		test.Fatal(err)
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		draft, err := transaction.GetItem(lookup.DraftItemID)
		if err != nil || draft != nil {
			test.Fatalf("draft=%+v, %v", draft, err)
		}
		if err := transaction.DeleteMail(mailId, nil); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(test.Context(), principal), transaction)
		accepted, err := resolver.GetMailboxDraftSubmission(ctx, lookup)
		if err != nil || accepted == nil || accepted.MailID != mailId {
			test.Fatalf("receipt=%+v, %v", accepted, err)
		}
		other := &api.Principal{User: &models.User{ID: "another-owner"}, Permissions: principal.Permissions}
		if accepted, err := resolver.GetMailboxDraftSubmission(api.ContextWithPrincipal(ctx, other), lookup); err == nil || accepted != nil {
			test.Fatal("another account read acceptance")
		}
		denied := &api.Principal{User: principal.User, Permissions: models.NewEffectivePermissions(nil)}
		if accepted, err := resolver.GetMailboxDraftSubmission(api.ContextWithPrincipal(ctx, denied), lookup); err == nil || accepted != nil {
			test.Fatal("revoked sender read acceptance")
		}
	})
	schema := &graph{schema: buildSchemaForValidation(test)}
	if _, rejected := schema.prepareGraphRequest(&graphRequest{Query: `query ($mailboxId: String!, $draftItemId: String!) { GetMailboxDraftSubmission(mailboxId: $mailboxId, draftItemId: $draftItemId) { mailId } }`}); rejected != nil {
		test.Fatal(rejected.Errors)
	}
}
