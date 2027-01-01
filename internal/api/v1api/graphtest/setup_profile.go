package graphtest

import (
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

type SetupProfile struct {
	Database      db.Database
	Configuration *config.Configuration
	Owner         *api.Principal
	MailboxID     string
}

func NewSetupProfile(test *testing.T) *SetupProfile {
	test.Helper()
	database, release := dbtest.AcquireDatabase(test)
	test.Cleanup(release)
	ownerId := dbtest.CreateUser(test, database, "profile-owner")
	fixture := &SetupProfile{
		Database: database,
		Owner:    &api.Principal{User: &models.User{ID: ownerId}, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailboxManage}})},
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		mailbox, err := transaction.CreateMailbox(&models.Mailbox{UserID: ownerId, Name: "Profile fixture"})
		if err != nil {
			test.Fatal(err)
		}
		fixture.MailboxID = mailbox.ID
		domain, err := transaction.CreateDomain(&models.Domain{Domain: "example.com"})
		if err != nil {
			test.Fatal(err)
		}
		if _, err := transaction.CreateAlias(&models.Alias{DomainID: domain.ID, Pattern: "^owner$", Kind: models.AliasKindMailbox, MailboxID: mailbox.ID}); err != nil {
			test.Fatal(err)
		}
	})
	fixture.Configuration = config.Example()
	fixture.Configuration.Listen.IMAPS = ":993"
	return fixture
}
