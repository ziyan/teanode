package identity_test

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// The screen names the services the server uses: each once, by the company's
// name, with what this server uses it for and the privacy page configured on
// it, a model on the operator's own network as self-hosted, another
// company's service that speaks the same API by its address, and nothing
// that is switched off or that no model uses.
func TestTheAIProvidersAreNamedOnceEachWithTheirUsesAndPrivacyPages(t *testing.T) {
	t.Parallel()
	off := false
	configuration := &config.Agent{
		Providers: []config.AgentProvider{
			{Name: "main", Kind: config.AgentProviderKindOpenAI, PrivacyURL: "https://openai.example.com/privacy"},
			{Name: "second", Kind: config.AgentProviderKindOpenAI, BaseURL: "https://api.openai.com/v1"},
			{Name: "local", Kind: config.AgentProviderKindOpenAI, BaseURL: "http://models.lan:8000/v1"},
			{Name: "hosted", Kind: config.AgentProviderKindOpenAI, BaseURL: "https://api.example-models.test/v1"},
			{Name: "claude", Kind: config.AgentProviderKindAnthropic, PrivacyURL: "https://anthropic.example.com/privacy"},
			{Name: "idle", Kind: config.AgentProviderKindGemini},
			{Name: "stopped", Kind: config.AgentProviderKindGemini, Enabled: &off},
		},
		Models: config.AgentModels{
			Default:       "main:model-a",
			Fast:          "second:model-b",
			Ask:           "claude:model-c",
			Embedding:     "local:model-d",
			Decide:        "hosted:model-f",
			Transcription: "stopped:model-e",
		},
	}
	got := []string{}
	for _, provider := range configuration.ConsentProviders() {
		line := provider.Name
		if provider.IsSelfHosted {
			line += " (self-hosted)"
		}
		got = append(got, line+" "+strings.Join(provider.UsedFor, "+")+" "+provider.PrivacyURL)
	}
	want := []string{
		"OpenAI conversation+background https://openai.example.com/privacy",
		"local (self-hosted) embeddings ",
		"api.example-models.test decisions ",
		"Anthropic conversation https://anthropic.example.com/privacy",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("named\n%s\nexpected\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if providers := (&config.Agent{}).ConsentProviders(); len(providers) != 0 {
		t.Errorf("a server with no model named %v", providers)
	}
}

// The apps ask as soon as they open, so only somebody with an assistant is
// asked: a person who may use it is, one who may not (they only read mail or
// chat) is not, one whose own assistant is off is not, and nobody is while
// the assistant is switched off on the server. Each service comes with the
// keys an app remembers.
func TestOnlySomebodyWithAnAssistantIsAskedToAgree(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	var person *models.User
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if person, err = tx.CreateUser(&models.User{Username: "consent-person"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
	})
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "main", Kind: config.AgentProviderKindOpenAI}}
	configuration.Agent.Models.Default = "main:model-a"
	component, err := apigraph.New(database, config.NewMemoryStore(configuration), nil, nil, nil, nil, nil, nil, nil, &api.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	resolver := component.(apigraph.Query)
	read := func(permissions ...models.Permission) bool {
		t.Helper()
		grants := []models.Grant{}
		for _, permission := range permissions {
			grants = append(grants, models.Grant{Permission: permission})
		}
		principal := &api.Principal{User: person, Permissions: models.NewEffectivePermissions(grants)}
		var isConsentNeeded bool
		var providerKeys []string
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			view, err := resolver.ReadAIConsent(graphtest.AsListener(principal, tx))
			if err != nil {
				t.Fatalf("ReadAIConsent: %s", err)
			}
			isConsentNeeded = view.IsConsentNeeded
			for _, provider := range view.Providers {
				providerKeys = append(providerKeys, provider.ProviderKeys...)
			}
		})
		if len(providerKeys) != 1 || providerKeys[0] != "openai" {
			t.Errorf("the keys an app remembers were %v", providerKeys)
		}
		return isConsentNeeded
	}

	if !read(models.PermissionAgentUse) {
		t.Error("a person with an assistant was not asked")
	}
	if read(models.PermissionCircleUse) {
		t.Error("a person without an assistant was asked")
	}
	// A person whose assistant is off is not asked until they turn it on.
	var agentId string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		created, err := tx.CreateAgent(&models.Agent{UserID: person.ID, Enabled: false})
		if err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		agentId = created.ID
	})
	if read(models.PermissionAgentUse) {
		t.Error("a person whose assistant is off was asked")
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if _, err := tx.UpdateAgent(agentId, func(agent *models.Agent) error {
			agent.Enabled = true
			return nil
		}); err != nil {
			t.Fatalf("UpdateAgent: %s", err)
		}
	})
	if !read(models.PermissionAgentUse) {
		t.Error("turning the assistant on again did not ask")
	}
	// The store holds this configuration, so switching it here switches it
	// for the server.
	configuration.Agent.Enabled = false
	if read(models.PermissionAgentUse) {
		t.Error("a person was asked while the assistant is switched off")
	}
}
