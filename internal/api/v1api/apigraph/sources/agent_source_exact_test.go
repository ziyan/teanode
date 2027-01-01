package sources_test

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestKnowledgeSyncFromGraphQLRequestsAnExactPass(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	var owner *models.User
	var source *models.AgentKnowledgeSource
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		owner, err = transaction.CreateUser(&models.User{Username: "scan-owner"})
		if err != nil {
			test.Fatal(err)
		}
		person, err := transaction.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		source, err = transaction.PutAgentSource(&models.AgentKnowledgeSource{AgentID: person.ID, Kind: models.SourceComputer, Name: "fixture", Enabled: true, Specification: models.AgentKnowledgeSpecification{Computer: "fixture-device", Path: "/fixture", Format: models.FormatFiles}})
		if err != nil {
			test.Fatal(err)
		}
	})
	principal := &api.Principal{User: owner, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
	resolver := newEndpoint(test, database)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), transaction)
		if done, err := resolver.SyncAgentKnowledgeSource(ctx, apigraph.DeleteAgentKnowledgeSourceArguments{SourceID: source.ID}); err != nil || !done {
			test.Fatalf("sync: %v, %v", done, err)
		}
		current, err := transaction.GetAgentSource(source.AgentID, source.ID)
		if err != nil || current == nil || current.Cursor["exactScanRequested"] != true {
			test.Fatalf("sync did not request an exact pass: %+v, %v", current, err)
		}
	})
}
