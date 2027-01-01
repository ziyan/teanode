package graphtest

import (
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// AnAgentWithASource is a person, their agent, and one archive of records
// they have pointed it at.
func AnAgentWithASource(test *testing.T, tx db.Transaction, username, name string) (*models.User, *models.Agent, *models.AgentKnowledgeSource) {
	test.Helper()
	person, err := tx.CreateUser(&models.User{Username: username, Name: name})
	if err != nil {
		test.Fatalf("CreateUser: %s", err)
	}
	theirAgent, err := tx.CreateAgent(&models.Agent{UserID: person.ID, Enabled: true, Name: "Bertie"})
	if err != nil {
		test.Fatalf("CreateAgent: %s", err)
	}
	source, err := tx.PutAgentSource(&models.AgentKnowledgeSource{
		AgentID: theirAgent.ID, Kind: models.SourceArchive, Name: "chat records", Enabled: true,
		Specification: models.AgentKnowledgeSpecification{
			Computer: "laptop", Path: "records", Format: models.FormatRecords,
		},
	})
	if err != nil {
		test.Fatalf("PutAgentSource: %s", err)
	}
	return person, theirAgent, source
}

// AnAttachment is one picture or file a record came with, filed the way
// the scan files one: its bytes under a key, its name as its title, and
// what is known about it on its metadata.
func AnAttachment(test *testing.T, tx db.Transaction, owner *models.Agent, source *models.AgentKnowledgeSource,
	name, storageKey string, metadata map[string]any) *models.AgentDocument {
	test.Helper()
	document, err := tx.PutAgentDocument(&models.AgentDocument{
		AgentID: owner.ID, SourceID: source.ID, ExternalID: "files/" + name,
		Kind: models.DocumentAttachment, Title: name, Hash: storageKey, StorageKey: storageKey,
		Bytes: 2048, Metadata: metadata,
	})
	if err != nil {
		test.Fatalf("PutAgentDocument(%s): %s", name, err)
	}
	return document
}

// AsAgentPerson is the signed-in caller a resolver sees: the person, and
// the one permission everything on the graph asks for.
func AsAgentPerson(person *models.User) *api.Principal {
	return &api.Principal{
		User: person,
		Permissions: models.NewEffectivePermissions([]models.Grant{
			{Permission: models.PermissionAgentUse},
		}),
	}
}
