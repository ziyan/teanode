package assistant_test

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

func newModelEntryWorld(test *testing.T, transaction db.Transaction, userId string) *graphtest.ModelEntryWorld {
	test.Helper()
	return graphtest.NewModelEntryWorld(test, transaction, userId, func(store config.Store) (any, any) {
		component, err := apigraph.New(nil, store, nil, nil, nil, nil, nil, nil, nil, &api.Settings{})
		if err != nil {
			test.Fatal(err)
		}
		query := component.(apigraph.Query)
		mutation := component.(apigraph.Mutation)
		return &query, &mutation
	})
}

const saveModelEntryDocument = `mutation ($providerName: String!, $entry: AgentModelEntryInput!) {
  SaveAgentModelEntry(providerName: $providerName, entry: $entry) { model name contextWindow reportedContextWindow isEnabled usedFor pricing { input output cacheRead cacheWrite audioInput } }
}`

const deleteModelEntryDocument = `mutation ($providerName: String!, $model: String!) { DeleteAgentModelEntry(providerName: $providerName, model: $model) }`

func TestSavingAndDeletingModelEntries(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	userId := dbtest.CreateUser(test, database, "model-manager")
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		world := newModelEntryWorld(test, transaction, userId)

		// Adding a model: the answer is the saved entry, with its prices
		// as an object and what uses it.
		data, message := world.Run(test, transaction, world.Manager, saveModelEntryDocument, map[string]any{
			"providerName": "alpha",
			"entry": map[string]any{
				"model": "alpha-medium", "name": "Medium", "contextWindow": 64000,
				"pricing": map[string]any{"input": 1.5, "output": 6, "audioInput": 3},
			},
		})
		if message != "" {
			test.Fatalf("saving a model: %s", message)
		}
		saved, _ := data["SaveAgentModelEntry"].(map[string]any)
		pricing, _ := saved["pricing"].(map[string]any)
		if saved["model"] != "alpha-medium" || saved["name"] != "Medium" || saved["contextWindow"] != float64(64000) || saved["isEnabled"] != true ||
			pricing["input"] != 1.5 || pricing["output"] != float64(6) || pricing["audioInput"] != float64(3) || pricing["cacheRead"] != float64(0) {
			test.Fatalf("the saved entry reads back as %+v", saved)
		}
		if usedFor, _ := saved["usedFor"].([]any); len(usedFor) != 0 {
			test.Fatalf("nothing uses a new model: %+v", saved)
		}
		entries := world.Store.Current().Agent.Provider("alpha").ModelEntries
		if len(entries) != 4 || entries[3].Model != "alpha-medium" || entries[3].Pricing.Input != 1.5 || !entries[3].IsEnabled() {
			test.Fatalf("the configuration holds %+v", entries)
		}

		// The same id changes the entry rather than adding another, and an
		// entry sent without isEnabled is on.
		_, message = world.Run(test, transaction, world.Manager, saveModelEntryDocument, map[string]any{
			"providerName": "alpha", "entry": map[string]any{"model": "alpha-medium", "name": "Middle"},
		})
		if message != "" {
			test.Fatalf("changing a model: %s", message)
		}
		entries = world.Store.Current().Agent.Provider("alpha").ModelEntries
		if len(entries) != 4 || entries[3].Name != "Middle" || entries[3].Pricing != nil {
			test.Fatalf("changing replaced nothing or added a second: %+v", entries)
		}

		// Only somebody who may run the server changes them.
		if _, message = world.Run(test, transaction, world.Visitor, saveModelEntryDocument, map[string]any{
			"providerName": "alpha", "entry": map[string]any{"model": "alpha-x"},
		}); message == "" {
			test.Fatal("somebody without server:manage saved a model")
		}
		if _, message = world.Run(test, transaction, world.Visitor, deleteModelEntryDocument, map[string]any{"providerName": "alpha", "model": "alpha-medium"}); message == "" {
			test.Fatal("somebody without server:manage deleted a model")
		}

		// Refused: a window under a thousand tokens, a negative price, an
		// unknown provider, an empty id. Nothing is stored for any of them.
		for name, entry := range map[string]map[string]any{
			"window": {"model": "alpha-bad", "contextWindow": 500},
			"price":  {"model": "alpha-bad", "pricing": map[string]any{"output": -1}},
			"id":     {"model": "  "},
		} {
			if _, message = world.Run(test, transaction, world.Manager, saveModelEntryDocument, map[string]any{"providerName": "alpha", "entry": entry}); message == "" {
				test.Errorf("a bad %s was saved", name)
			}
		}
		if _, message = world.Run(test, transaction, world.Manager, saveModelEntryDocument, map[string]any{"providerName": "nowhere", "entry": map[string]any{"model": "x"}}); !strings.Contains(message, "nowhere") {
			test.Errorf("an unknown provider is named: %q", message)
		}
		if count := len(world.Store.Current().Agent.Provider("alpha").ModelEntries); count != 4 {
			test.Fatalf("a refused save changed the entries: %d", count)
		}

		// Switching off a model a role uses is refused, naming the role.
		_, message = world.Run(test, transaction, world.Manager, saveModelEntryDocument, map[string]any{
			"providerName": "alpha", "entry": map[string]any{"model": "alpha-large", "isEnabled": false},
		})
		if !strings.Contains(message, "agent.models.default") || !strings.Contains(message, "switched off") {
			test.Fatalf("switching off the default model: %q", message)
		}

		// A delete is refused while a role uses the model, and the refusal
		// names every role.
		_, message = world.Run(test, transaction, world.Manager, deleteModelEntryDocument, map[string]any{"providerName": "alpha", "model": "alpha-small"})
		if !strings.Contains(message, "quick") || !strings.Contains(message, "fast") || !strings.Contains(message, "alpha:alpha-small") {
			test.Fatalf("the refusal names the roles and the model: %q", message)
		}
		if !world.Store.Current().Agent.Provider("alpha").Offers("alpha-small") {
			test.Fatal("a refused delete removed the model")
		}

		// Unused, it goes; twice is not found.
		data, message = world.Run(test, transaction, world.Manager, deleteModelEntryDocument, map[string]any{"providerName": "alpha", "model": "alpha-medium"})
		if message != "" || data["DeleteAgentModelEntry"] != true {
			test.Fatalf("deleting an unused model: %v %q", data, message)
		}
		if world.Store.Current().Agent.Provider("alpha").ModelEntryFor("alpha-medium") != nil {
			test.Fatal("the model is still there")
		}
		if _, message = world.Run(test, transaction, world.Manager, deleteModelEntryDocument, map[string]any{"providerName": "alpha", "model": "alpha-medium"}); message == "" {
			test.Fatal("deleting a model twice was not refused")
		}
	})
}

// An id saved with an "@" and digits is its own entry, a price of zero is the
// model's own and a null price is the provider's, and the model the voice
// settings use cannot be deleted.
func TestModelEntryIdentityPricingAndImplicitRoles(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	userId := dbtest.CreateUser(test, database, "model-manager")
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		world := newModelEntryWorld(test, transaction, userId)

		save := func(entry map[string]any) map[string]any {
			test.Helper()
			data, message := world.Run(test, transaction, world.Manager, saveModelEntryDocument, map[string]any{"providerName": "alpha", "entry": entry})
			if message != "" {
				test.Fatalf("saving %v: %s", entry, message)
			}
			saved, _ := data["SaveAgentModelEntry"].(map[string]any)
			return saved
		}
		save(map[string]any{"model": "foo"})
		save(map[string]any{"model": "foo@512", "name": "Narrow"})
		save(map[string]any{"model": "foo@512", "name": "Narrower"})
		alpha := world.Store.Current().Agent.Provider("alpha")
		if entry := alpha.ModelEntryFor("foo@512"); entry == nil || entry.Name != "Narrower" {
			test.Fatalf("foo@512 is found as its own entry: %+v", alpha.ModelEntries)
		}
		if entry := alpha.ModelEntryFor("foo"); entry == nil || entry.Name != "" {
			test.Fatalf("saving foo@512 left foo alone: %+v", alpha.ModelEntries)
		}

		saved := save(map[string]any{"model": "alpha-free", "pricing": map[string]any{"input": 0, "output": 0}})
		if pricing, isSet := saved["pricing"].(map[string]any); !isSet || pricing["input"] != float64(0) {
			test.Fatalf("a zero price reads back as a price: %+v", saved)
		}
		if entry := world.Store.Current().Agent.Provider("alpha").ModelEntryFor("alpha-free"); entry == nil || entry.Pricing == nil {
			test.Fatal("the zero price is stored as set")
		}
		saved = save(map[string]any{"model": "alpha-free", "pricing": nil})
		if saved["pricing"] != nil {
			test.Fatalf("a null price reads back as null: %+v", saved)
		}
		if entry := world.Store.Current().Agent.Provider("alpha").ModelEntryFor("alpha-free"); entry == nil || entry.Pricing != nil {
			test.Fatal("a null price is stored as unset")
		}

		voiceModel := world.Store.Current().Agent.Voice.EffectiveTranscriptionModel()
		saved = save(map[string]any{"model": voiceModel})
		if usedFor, _ := saved["usedFor"].([]any); len(usedFor) != 1 || usedFor[0] != "voice.transcriptionModel" {
			test.Fatalf("the voice model is used: %+v", saved)
		}
		if _, message := world.Run(test, transaction, world.Manager, deleteModelEntryDocument, map[string]any{"providerName": "alpha", "model": voiceModel}); !strings.Contains(message, "voice.transcriptionModel") {
			test.Fatalf("deleting it is refused and names the role: %q", message)
		}
		if _, message := world.Run(test, transaction, world.Manager, saveModelEntryDocument, map[string]any{
			"providerName": "alpha", "entry": map[string]any{"model": voiceModel, "isEnabled": false},
		}); message == "" {
			test.Fatal("switching the voice model off was accepted")
		}
	})
}
