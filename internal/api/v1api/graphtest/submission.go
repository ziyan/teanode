package graphtest

import (
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

type Submission struct {
	Database                         db.Database
	Principal                        *api.Principal
	MailboxID, DomainID, DraftItemID string
}

func NewSubmission(test *testing.T) *Submission {
	test.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	test.Cleanup(closeDatabase)
	userId := dbtest.CreateUser(test, database, "submission-owner")
	principal := &api.Principal{User: &models.User{ID: userId}, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailSend}})}
	fixture := &Submission{Database: database, Principal: principal}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		mailbox, err := transaction.CreateMailbox(&models.Mailbox{UserID: userId, Name: "Send fixture"})
		if err != nil {
			test.Fatal(err)
		}
		fixture.MailboxID = mailbox.ID
		domain, err := transaction.CreateDomain(&models.Domain{Domain: "example.com"})
		if err != nil {
			test.Fatal(err)
		}
		fixture.DomainID = domain.ID
		if _, err := transaction.CreateAlias(&models.Alias{DomainID: domain.ID, Pattern: "^sender$", Kind: models.AliasKindMailbox, MailboxID: mailbox.ID}); err != nil {
			test.Fatal(err)
		}
		drafts, err := transaction.GetFolderByKind(mailbox.ID, models.MailboxFolderKindDrafts)
		if err != nil {
			test.Fatal(err)
		}
		mail, err := transaction.CreateMail(&models.Mail{Kind: models.MailKindDraft}, nil)
		if err != nil {
			test.Fatal(err)
		}
		draft, err := transaction.AddItem(drafts.ID, mail.ID, "", models.MailboxItemFlags{Draft: new(true)})
		if err != nil {
			test.Fatal(err)
		}
		fixture.DraftItemID = draft.ID
	})

	return fixture
}
