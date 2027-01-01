package graphtest

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// NewListener sets up a person with an active agent.
func NewListener(t *testing.T) (db.Database, config.Store, *api.Principal, *models.Agent) {
	t.Helper()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	var person *models.User
	var created *models.Agent
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if person, err = tx.CreateUser(&models.User{Username: "listener", Name: "Robin Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if created, err = tx.CreateAgent(&models.Agent{UserID: person.ID, Enabled: true}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
	})
	configuration := config.Default()
	configuration.Agent.Enabled = true
	store := config.NewMemoryStore(configuration)
	principal := &api.Principal{User: person, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
	return database, store, principal, created
}

func AsListener(principal *api.Principal, tx db.Transaction) context.Context {
	return api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx)
}
