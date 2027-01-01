package graphtest

import (
	"encoding/json"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/graphapi"
)

type ModelEntryWorld struct {
	Store   config.Store
	Manager *api.Principal
	Visitor *api.Principal
	schema  graphql.Schema
}

func NewModelEntryWorld(test *testing.T, transaction db.Transaction, userId string, roots func(config.Store) (any, any)) *ModelEntryWorld {
	test.Helper()
	configuration := config.Default()
	configuration.Server.Name = "models.example.com"
	configuration.Listen.HTTPS = ""
	configuration.TLS.ACME.Enabled = false
	configuration.Services = config.AssistantServices()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{
		{Name: "alpha", Kind: config.AgentProviderKindOpenAI, APIKey: "key-one", ModelEntries: []config.AgentModelEntry{{Model: "alpha-large", Name: "Large"}, {Model: "alpha-small"}, {Model: "alpha-embed"}}},
		{Name: "judge", Kind: config.AgentProviderKindTypeSafe, APIKey: "key-two", ModelEntries: []config.AgentModelEntry{{Model: "judge-one"}}},
	}
	configuration.Agent.Models = config.AgentModels{Default: "alpha:alpha-large", Quick: "alpha:alpha-small", Fast: "alpha:alpha-small", Embedding: "alpha:alpha-embed", Decide: "judge:judge-one"}
	store := config.NewMemoryStore(configuration)
	test.Cleanup(func() { _ = store.Close() })
	user, err := transaction.GetUser(userId)
	if err != nil {
		test.Fatal(err)
	}
	world := &ModelEntryWorld{
		Store:   store,
		Manager: &api.Principal{User: user, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionServerManage}})},
		Visitor: &api.Principal{User: user, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})},
	}
	graphApi := graphapi.New()
	query, mutation := roots(store)
	if err := graphApi.Register(query, mutation, nil); err != nil {
		test.Fatalf("cannot register the schema: %s", err)
	}
	if world.schema, err = graphApi.Build(); err != nil {
		test.Fatalf("cannot build the schema: %s", err)
	}

	return world
}

// Run executes a document as the principal and returns the data and the
// first error message.
func (self *ModelEntryWorld) Run(test *testing.T, transaction db.Transaction, principal *api.Principal, document string, variables map[string]any) (map[string]any, string) {
	test.Helper()
	ctx := api.ContextWithTransaction(api.ContextWithPrincipal(test.Context(), principal), transaction)
	result := graphql.Do(graphql.Params{Schema: self.schema, RequestString: document, VariableValues: variables, Context: ctx})
	message := ""
	if len(result.Errors) > 0 {
		message = result.Errors[0].Message
	}
	encoded, _ := json.Marshal(result.Data)
	var data map[string]any
	_ = json.Unmarshal(encoded, &data)
	return data, message
}
