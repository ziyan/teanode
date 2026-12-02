package apigraph

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// withoutAgreement makes accounts start as every real one does. The test
// database has them agree when they are made (dbtest), so that tests of what
// the assistant does need not ask first.
func withoutAgreement(t *testing.T, world *circleWorld, users ...*models.User) {
	t.Helper()
	for _, user := range users {
		dbtest.Exec(t, world.database, `UPDATE "user" SET "ai_consent_at" = NULL WHERE "id" = '`+user.ID+`'`)
	}
}

const aiConsentFields = `{ isConsentGiven consentedAt providers { providerName isSelfHosted } }`

// Every account starts without having agreed, only the person's own word
// gives the agreement (not the agent's, not a command the agent ran), giving
// it twice keeps the first time, and taking it back turns the agent off and
// cancels what it had queued.
func TestAPersonGivesAndWithdrawsTheirAgreementToTheAIProvider(t *testing.T) {
	world := newCircleWorld(t)
	withoutAgreement(t, world, world.alice)
	read := func() map[string]any {
		t.Helper()
		return world.call(t, world.alice, `query { ReadAIConsent `+aiConsentFields+` }`)["ReadAIConsent"].(map[string]any)
	}

	if view := read(); view["isConsentGiven"] != false || view["consentedAt"] != nil {
		t.Fatalf("a new account has agreed already: %v", view)
	}

	// Not the agent's own operation, which carries no credential, and not a
	// command the agent ran, which says so in a header.
	if _, errors := world.askWith(t, world.alice, "", `mutation { GiveAIConsent { isConsentGiven } }`); len(errors) == 0 {
		t.Error("a request without a credential gave the agreement")
	}
	if _, errors := world.askWithHeaders(t, world.alice, models.CredentialSession, map[string]string{api.AgentCommandHeader: "1"}, `mutation { GiveAIConsent { isConsentGiven } }`); len(errors) == 0 || !strings.Contains(strings.Join(errors, ";"), "your own word") {
		t.Errorf("a command the agent ran gave the agreement: %v", errors)
	}
	if view := read(); view["isConsentGiven"] != false {
		t.Fatalf("a refused agreement was kept: %v", view)
	}
}

func TestGivingTheAgreementKeepsTheFirstTimeAndWithdrawingTurnsTheAgentOff(t *testing.T) {
	world := newCircleWorld(t)
	withoutAgreement(t, world, world.alice, world.bob)
	var agentId string
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		created, err := tx.CreateAgent(&models.Agent{UserID: world.alice.ID, Enabled: true})
		if err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		agentId = created.ID
		if _, err := tx.EnqueueAgentJob(&models.AgentJob{AgentID: agentId, Kind: models.AgentJobTriage}); err != nil {
			t.Fatalf("EnqueueAgentJob: %s", err)
		}
	})

	first := world.call(t, world.alice, `mutation { GiveAIConsent `+aiConsentFields+` }`)["GiveAIConsent"].(map[string]any)
	if first["isConsentGiven"] != true || first["consentedAt"] == nil {
		t.Fatalf("giving did not agree: %v", first)
	}
	second := world.call(t, world.alice, `mutation { GiveAIConsent `+aiConsentFields+` }`)["GiveAIConsent"].(map[string]any)
	if second["consentedAt"] != first["consentedAt"] {
		t.Errorf("giving twice moved the time from %v to %v", first["consentedAt"], second["consentedAt"])
	}
	// Somebody else's agreement is not the caller's.
	if other := world.call(t, world.bob, `query { ReadAIConsent { isConsentGiven } }`)["ReadAIConsent"].(map[string]any); other["isConsentGiven"] != false {
		t.Errorf("a second account has agreed: %v", other)
	}

	withdrawn := world.call(t, world.alice, `mutation { WithdrawAIConsent `+aiConsentFields+` }`)["WithdrawAIConsent"].(map[string]any)
	if withdrawn["isConsentGiven"] != false || withdrawn["consentedAt"] != nil {
		t.Fatalf("withdrawing left the agreement: %v", withdrawn)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		found, err := tx.GetAgent(agentId)
		if err != nil || found == nil {
			t.Fatalf("GetAgent: %v %v", found, err)
		}
		if found.Enabled {
			t.Error("withdrawing left the agent on")
		}
		jobs, err := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: agentId, Statuses: []models.AgentJobStatus{models.AgentJobQueued}}, nil)
		if err != nil {
			t.Fatalf("ListAgentJobs: %s", err)
		}
		if len(jobs) != 0 {
			t.Errorf("withdrawing left %d jobs queued", len(jobs))
		}
	})
}

// The screen names the services the server uses: each once, by the company's
// name, with what this server uses it for and the privacy page configured on
// it, a model on the operator's own network as self-hosted, another
// company's service that speaks the same API by its address, and nothing
// that is switched off or that no model uses.
func TestTheAIProvidersAreNamedOnceEachWithTheirUsesAndPrivacyPages(t *testing.T) {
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

// Agreeing is to the services there are: when the operator adds one the person
// is asked again and the view lists it as new, removing one asks nobody, and a
// server with no service at all never asks.
func TestAgreementCoversTheServicesThereWereAndAsksAgainForANewOne(t *testing.T) {
	user := &models.User{}
	one := []string{"openai"}
	two := []string{"openai", "anthropic"}
	if !user.HasAgreedTo(nil) {
		t.Error("a server with no AI service asked somebody")
	}
	if user.HasAgreedTo(one) {
		t.Error("a person who has not agreed has agreed")
	}
	now := time.Now()
	user.AIConsentAt, user.AIConsentProviders = &now, one
	if !user.HasAgreedTo(one) || user.HasAgreedTo(two) || !user.HasAgreedTo(nil) {
		t.Error("agreeing to one service covered the wrong services")
	}
	user.AIConsentProviders = two
	if !user.HasAgreedTo(one) {
		t.Error("removing a service asked again")
	}
}

// The apps ask as soon as they open, so only somebody with an assistant is
// asked: a person who may use it is, one who may not (they only read mail or
// chat) is not, one whose own assistant is off is not, and nobody is while
// the assistant is switched off on the server.
func TestOnlySomebodyWithAnAssistantIsAskedToAgree(t *testing.T) {
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	var person *models.User
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if person, err = tx.CreateUser(&models.User{Username: "consent-person"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
	})
	dbtest.Exec(t, database, `UPDATE "user" SET "ai_consent_at" = NULL WHERE "id" = '`+person.ID+`'`)
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "main", Kind: config.AgentProviderKindOpenAI}}
	configuration.Agent.Models.Default = "main:model-a"
	resolver := &graph{database: database, config: config.NewMemoryStore(configuration), settings: &api.Settings{}}
	read := func(permissions ...models.Permission) bool {
		t.Helper()
		grants := []models.Grant{}
		for _, permission := range permissions {
			grants = append(grants, models.Grant{Permission: permission})
		}
		principal := &api.Principal{User: person, Permissions: models.NewEffectivePermissions(grants)}
		var isConsentNeeded bool
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			view, err := resolver.ReadAIConsent(asListener(principal, tx))
			if err != nil {
				t.Fatalf("ReadAIConsent: %s", err)
			}
			isConsentNeeded = view.IsConsentNeeded
		})
		return isConsentNeeded
	}

	if !read(models.PermissionAgentUse) {
		t.Error("a person with an assistant was not asked")
	}
	if read(models.PermissionCircleUse) {
		t.Error("a person without an assistant was asked")
	}
	// Withdrawing turns the assistant off, and a person whose assistant is
	// off is not asked again until they turn it on.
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
