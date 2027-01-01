package apigraph

import (
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/language/parser"
	"github.com/graphql-go/graphql/language/source"

	"github.com/ziyan/teanode/internal/api"
	systemapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/system"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

// The settings list each provider's models with what uses them, and the old
// allow, deny and modelPricing fields answer empty.
func TestSettingsListModelEntriesWithTheirRoles(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	userId := dbtest.CreateUser(test, database, "model-reader")
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		world := graphtest.NewModelEntryWorld(test, transaction, userId, func(store config.Store) (any, any) {
			resolver := &graph{config: store}
			resolver.initializeAssistant()
			resolver.initializeSystem()
			var query Query = resolver
			var mutation Mutation = resolver
			return &query, &mutation
		})
		settings := systemapi.DescribeAgentSettings(world.Store.Current())
		alpha := settings.Providers[0]
		if len(alpha.Models) != 3 || alpha.Models[0].Model != "alpha-large" || alpha.Models[0].Name != "Large" {
			test.Fatalf("the models are %+v", alpha.Models)
		}
		if got := strings.Join(alpha.Models[1].UsedFor, ","); got != "fast,quick" {
			test.Fatalf("what uses the small model: %q", got)
		}
		if got := strings.Join(settings.Providers[1].Models[0].UsedFor, ","); got != "decide" {
			test.Fatalf("what uses the judge: %q", got)
		}
		if len(alpha.Allow) != 0 || len(alpha.Deny) != 0 || len(alpha.ModelPricing) != 0 || alpha.Allow == nil || alpha.ModelPricing == nil {
			test.Fatalf("the deprecated fields answer empty, not null: %+v", alpha)
		}
		// Through the schema, with the fields the clients ask for.
		data, message := world.Run(test, transaction, world.Manager, `{ __type(name: "AgentModelEntryInput") { inputFields { name } } }`, nil)
		if message != "" {
			test.Fatal(message)
		}
		fields := map[string]bool{}
		for _, field := range data["__type"].(map[string]any)["inputFields"].([]any) {
			fields[field.(map[string]any)["name"].(string)] = true
		}
		for _, want := range []string{"model", "name", "contextWindow", "pricing", "isEnabled"} {
			if !fields[want] {
				test.Errorf("AgentModelEntryInput has no %s: %v", want, fields)
			}
		}
		if fields["usedFor"] || fields["reportedContextWindow"] {
			test.Errorf("the read-only fields are in the input: %v", fields)
		}
	})
}

// Every document the command line sends for a provider's models, and the
// settings document that reads them, is valid against the schema the server
// builds.
func TestModelEntryClientDocumentsMatchTheSchema(test *testing.T) {
	test.Parallel()

	component, err := New(nil, nil, nil, nil, nil, nil, nil, nil, nil, &api.Settings{})
	if err != nil {
		test.Fatalf("the schema does not build: %s", err)
	}
	schema := component.(*graph).schema
	for name, document := range map[string]string{
		"GetSettings":           client.DocumentGetSettings,
		"AgentProviderModels":   client.DocumentAgentProviderModels,
		"SaveAgentModelEntry":   client.DocumentSaveAgentModelEntry,
		"DeleteAgentModelEntry": client.DocumentDeleteAgentModelEntry,
	} {
		parsed, err := parser.Parse(parser.ParseParams{Source: source.NewSource(&source.Source{Body: []byte(document), Name: name})})
		if err != nil {
			test.Errorf("%s does not parse: %s", name, err)
			continue
		}
		for _, failure := range graphql.ValidateDocument(&schema, parsed, nil).Errors {
			test.Errorf("%s is not valid against the schema: %s", name, failure.Message)
		}
	}
}
