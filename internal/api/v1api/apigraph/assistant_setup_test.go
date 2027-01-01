package apigraph

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// Each service starts on a model worth talking to, never on the first of a
// long list, and on an embedding model where it has one.
func TestAnAssistantStartsOnAModelWorthTalkingTo(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		kind        string
		isOwnServer bool
		names       []string
		want        assistantModels
	}{
		{"openai", config.AgentProviderKindOpenAI, false,
			[]string{"babbage-002", "gpt-5-mini", "gpt-5.6-luna", "gpt-5.6-sol", "gpt-6-luna", "gpt-6-sol", "gpt-6.1-sol", "text-embedding-3-large", "text-embedding-3-small"},
			assistantModels{defaultModel: "gpt-6.1-sol", fastModel: "gpt-6-luna", embeddingModel: "text-embedding-3-small"}},
		{"openai without sol", config.AgentProviderKindOpenAI, false,
			[]string{"babbage-002", "gpt-4o-mini", "gpt-4o-mini-tts", "gpt-5-mini", "gpt-5-mini-2025-08-07", "text-embedding-3-small"},
			assistantModels{defaultModel: "gpt-5-mini", embeddingModel: "text-embedding-3-small"}},
		{"openai with luna and no sol", config.AgentProviderKindOpenAI, false,
			[]string{"gpt-5-mini", "gpt-6-luna"}, assistantModels{defaultModel: "gpt-5-mini"}},
		{"openai without the first preferences", config.AgentProviderKindOpenAI, false,
			[]string{"gpt-4.1-mini", "gpt-4o-mini"}, assistantModels{defaultModel: "gpt-4.1-mini"}},
		{"openai with none of them", config.AgentProviderKindOpenAI, false,
			[]string{"babbage-002", "gpt-4o-mini-tts", "some-chat-model"}, assistantModels{defaultModel: "some-chat-model"}},
		{"anthropic", config.AgentProviderKindAnthropic, false,
			[]string{"claude-haiku-4-5-20251001", "claude-sonnet-4-20250514", "claude-sonnet-4-5-20250929"},
			assistantModels{defaultModel: "claude-sonnet-4-5-20250929"}},
		{"gemini", config.AgentProviderKindGemini, false,
			[]string{"gemini-2.0-flash", "gemini-2.5-flash", "gemini-2.5-flash-preview-05-20", "gemini-2.5-pro", "gemini-embedding-001"},
			assistantModels{defaultModel: "gemini-2.5-flash", embeddingModel: "gemini-embedding-001"}},
		{"a server of one's own", config.AgentProviderKindOpenAI, true,
			[]string{"nomic-embed-text", "llama3.2", "qwen2.5"}, assistantModels{defaultModel: "llama3.2", embeddingModel: "nomic-embed-text"}},
	}
	for _, each := range cases {
		if chosen := chooseAssistantModels(each.kind, each.isOwnServer, each.names); chosen != each.want {
			t.Errorf("%s: chose %+v, want %+v", each.name, chosen, each.want)
		}
	}
}

// One call sets up a model server of one's own: the provider, the default
// and embedding models, agents offered, setup finished, and the caller's
// own agent on. A key the server refuses changes nothing.
func TestTheAssistantIsSetUpInOneStep(t *testing.T) {
	t.Parallel()
	modelServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/models" {
			http.NotFound(writer, request)
			return
		}
		if request.Header.Get("Authorization") == "Bearer refused" {
			http.Error(writer, `{"error":{"message":"Incorrect API key provided"}}`, http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"object": "list", "data": []map[string]any{
			{"id": "nomic-embed-text", "object": "model"}, {"id": "llama3.2", "object": "model"}, {"id": "qwen2.5", "object": "model"},
		}})
	}))
	defer modelServer.Close()

	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	userId := dbtest.CreateUser(t, database, "first-owner")
	configuration := config.Default()
	configuration.Server.Name = "assistant.example.com"
	configuration.Listen.HTTPS = ""
	configuration.TLS.ACME.Enabled = false
	configuration.Services = config.AssistantServices()
	store := config.NewMemoryStore(configuration)
	defer func() { _ = store.Close() }()
	resolver := &graph{database: database, config: store}
	resolver.initializeAssistant()
	resolver.initializeSources()

	address := modelServer.URL + "/v1"
	refused := "refused"
	dbtest.RunTransactionOn(t, database, func(transaction db.Transaction) {
		user, err := transaction.GetUser(userId)
		if err != nil {
			t.Fatal(err)
		}
		principal := &api.Principal{User: user, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionServerManage}, {Permission: models.PermissionAgentUse}})}
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(t.Context(), principal), transaction)

		// Only somebody who may run the server sets it up.
		visitor := &api.Principal{User: user, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
		if _, err := resolver.SetUpAssistant(api.ContextWithTransaction(api.ContextWithPrincipal(t.Context(), visitor), transaction), SetUpAssistantArguments{Kind: config.AgentProviderKindOpenAI, BaseURL: &address}); err == nil {
			t.Fatal("somebody without server:manage set up the assistant")
		}

		if _, err := resolver.SetUpAssistant(ctx, SetUpAssistantArguments{Kind: config.AgentProviderKindOpenAI, BaseURL: &address, APIKey: &refused}); err == nil || !strings.Contains(err.Error(), AssistantKeyRefused) {
			t.Fatalf("a refused key was not reported as refused: %v", err)
		}
		if current := store.Current().Agent; current.Enabled || len(current.Providers) != 0 {
			t.Fatalf("a refused key changed the configuration: %+v", current)
		}

		setup, err := resolver.SetUpAssistant(ctx, SetUpAssistantArguments{Kind: config.AgentProviderKindOpenAI, BaseURL: &address})
		if err != nil {
			t.Fatal(err)
		}
		if setup.Provider != "local" || setup.DefaultModel != "local:llama3.2" || setup.EmbeddingModel != "local:nomic-embed-text" || !setup.IsAgentOn || !setup.NeedsRestart {
			t.Errorf("the setup is %+v", setup)
		}
		current := store.Current()
		if !current.Agent.Enabled || len(current.Agent.Providers) != 1 || current.Agent.Providers[0].BaseURL != address || current.Agent.Models.Default != "local:llama3.2" {
			t.Errorf("the configuration is %+v", current.Agent)
		}
		if !current.Services.HasCompletedSetup {
			t.Error("setting up the assistant did not finish setup")
		}
		agent, err := transaction.GetAgentByUser(user.ID)
		if err != nil || agent == nil || !agent.Enabled {
			t.Errorf("the caller's own agent is not on: %+v %v", agent, err)
		}

		// Again, with a model named: the same provider, not a second one.
		chosen := "qwen2.5"
		if _, err := resolver.SetUpAssistant(ctx, SetUpAssistantArguments{Kind: config.AgentProviderKindOpenAI, BaseURL: &address, Model: &chosen}); err != nil {
			t.Fatal(err)
		}
		if current := store.Current().Agent; len(current.Providers) != 1 || current.Models.Default != "local:qwen2.5" {
			t.Errorf("setting up again gave %+v", current)
		}

		// A model the server does not offer is refused, not saved.
		misspelled := "qwen9"
		if _, err := resolver.SetUpAssistant(ctx, SetUpAssistantArguments{Kind: config.AgentProviderKindOpenAI, BaseURL: &address, Model: &misspelled}); err == nil {
			t.Error("a model the server does not offer was accepted")
		}

		// A saved provider that was switched off, with its model switched off
		// too, is switched back on and the model offered again; its prices
		// stay.
		// Agents and its models were switched off with it, as the
		// configuration requires.
		if err := store.Update(func(configuration *config.Configuration) error {
			saved := &configuration.Agent.Providers[0]
			saved.Enabled = new(false)
			for index := range saved.ModelEntries {
				// Every entry off, the chosen default included.
				saved.ModelEntries[index].Enabled = new(false)
			}
			saved.Pricing.Input = 1
			configuration.Agent.Enabled = false
			configuration.Agent.Models = config.AgentModels{}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := resolver.SetUpAssistant(ctx, SetUpAssistantArguments{Kind: config.AgentProviderKindOpenAI, BaseURL: &address}); err != nil {
			t.Fatal(err)
		}
		saved := store.Current().Agent.Providers[0]
		if !saved.IsEnabled() || !saved.Offers("llama3.2") || saved.Pricing.Input != 1 {
			t.Errorf("the saved provider became %+v", saved)
		}
	})
}
