package sources_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestDocumentSearchSelectsAnExactSourceOrID(test *testing.T) {
	database, release := dbtest.AcquireDatabase(test)
	defer release()
	var owner *models.User
	var first, second *models.AgentKnowledgeSource
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		owner, err = transaction.CreateUser(&models.User{Username: "source-search-owner"})
		if err != nil {
			test.Fatal(err)
		}
		agent, err := transaction.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Fixture Agent"})
		if err != nil {
			test.Fatal(err)
		}
		for index, name := range []string{"Atlas", "Other"} {
			source, err := transaction.PutAgentSource(&models.AgentKnowledgeSource{
				AgentID: agent.ID, Kind: models.SourceArchive, Name: name, Enabled: true,
				Specification: models.AgentKnowledgeSpecification{
					Computer: "fixture-computer", Path: "~/fixture-records", Format: models.FormatRecords,
				},
			})
			if err != nil {
				test.Fatal(err)
			}
			if index == 0 {
				first = source
			} else {
				second = source
			}
			document, err := transaction.PutAgentDocument(&models.AgentDocument{
				AgentID: agent.ID, SourceID: source.ID, ExternalID: "fixture-" + name,
				Kind: models.DocumentFile, Title: "Fixture " + name,
			})
			if err != nil {
				test.Fatal(err)
			}
			if err := transaction.ReplaceAgentChunks(document, []*models.AgentChunk{{Text: "lantern " + name, Segmented: true}}); err != nil {
				test.Fatal(err)
			}
		}
	})
	dbtest.Exec(test, database, `UPDATE "agent_source" SET "name" = 'atlas' WHERE "name" = 'Other'`)
	principal := &api.Principal{User: owner, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
	resolver := newEndpoint(test, database)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), transaction)
		for _, selection := range []struct {
			name string
			id   string
		}{{"Atlas", first.ID}, {"atlas", second.ID}, {second.ID, second.ID}} {
			found, err := resolver.SearchAgentDocuments(ctx, apigraph.SearchAgentDocumentsArguments{Query: "lantern", SourceID: selection.name})
			if err != nil || found == nil || len(found.Passages) != 1 || found.Passages[0].SourceID != selection.id {
				test.Errorf("search within %q returned %v, error %v; want only %s", selection.name, found, err, selection.id)
			}
		}
		if _, err := resolver.SearchAgentDocuments(ctx, apigraph.SearchAgentDocumentsArguments{Query: "lantern", SourceID: "ATLAS"}); err == nil || !strings.Contains(err.Error(), first.ID) || !strings.Contains(err.Error(), second.ID) {
			test.Errorf("ambiguous source search returned %v; want both identifiers", err)
		}
	})
}
