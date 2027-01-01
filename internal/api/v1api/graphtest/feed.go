package graphtest

import (
	"context"
	"testing"
	"time"

	agentpackage "github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

type FeedWorld struct {
	Database db.Database
	Config   config.Store
	Settings *api.Settings
	Person   *models.User
	Stranger *models.User
	AgentID  string
	Within   func(user *models.User, function func(ctx context.Context))
}

func NewFeedWorld(t *testing.T) *FeedWorld {
	t.Helper()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	world := &FeedWorld{}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if world.Person, err = tx.CreateUser(&models.User{Username: "reader", Name: "Example Reader"}); err != nil {
			t.Fatal(err)
		}
		created, err := tx.CreateAgent(&models.Agent{UserID: world.Person.ID, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		world.AgentID = created.ID
		if world.Stranger, err = tx.CreateUser(&models.User{Username: "stranger", Name: "Example Stranger"}); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.CreateAgent(&models.Agent{UserID: world.Stranger.ID, Enabled: true}); err != nil {
			t.Fatal(err)
		}
	})
	configuration := config.Default()
	configuration.Agent.Enabled = true
	worker := agentpackage.New(&agentpackage.Settings{Database: database, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	world.Database = database
	world.Config = config.NewMemoryStore(configuration)
	world.Settings = &api.Settings{Agent: worker}
	world.Within = func(user *models.User, function func(ctx context.Context)) {
		principal := &api.Principal{User: user, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			function(api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx))
		})
	}
	return world
}
