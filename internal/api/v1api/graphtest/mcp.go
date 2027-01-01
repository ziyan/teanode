package graphtest

import (
	"testing"
	"time"

	agentpackage "github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// NewMCPEndpoint is a server with two people on it, each with an agent, and
// the settings for the handler under test. One of them may only talk to their agent; the
// other may read their mail as well, which is what shows that the catalog
// a harness gets is the person's and not a fixed list.
func NewMCPEndpoint(test *testing.T) (db.Database, config.Store, *api.Settings, *models.User, *models.User) {
	test.Helper()
	database, release := dbtest.AcquireDatabase(test)
	test.Cleanup(release)

	var person, reader *models.User
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		var err error
		if person, err = tx.CreateUser(&models.User{Username: "harness", Name: "Robin Example"}); err != nil {
			test.Fatalf("CreateUser: %s", err)
		}
		GrantAgentUse(test, tx, person)
		if _, err = tx.CreateAgent(&models.Agent{UserID: person.ID, Enabled: true, Name: "Bertie"}); err != nil {
			test.Fatalf("CreateAgent: %s", err)
		}
		if reader, err = tx.CreateUser(&models.User{Username: "reader", Name: "Sam Example"}); err != nil {
			test.Fatalf("CreateUser: %s", err)
		}
		GrantPermissions(test, tx, reader, models.PermissionAgentUse, models.PermissionMailRead)
		if _, err = tx.CreateAgent(&models.Agent{UserID: reader.ID, Enabled: true, Name: "Robin"}); err != nil {
			test.Fatalf("CreateAgent: %s", err)
		}
	})

	configuration := config.Default()
	worker := agentpackage.New(&agentpackage.Settings{
		Database:      database,
		Configuration: func() *config.Configuration { return configuration },
		Instance:      "test", Tick: time.Hour,
	})
	return database, config.NewMemoryStore(configuration), &api.Settings{Agent: worker}, person, reader
}
