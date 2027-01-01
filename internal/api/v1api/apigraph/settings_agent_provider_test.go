package apigraph

import (
	"testing"

	assistantapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/assistant"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/llm"
)

// A finished sign-in is saved to the provider it was for, which is created
// when there is none of that name; a keyed provider of that name refuses it.
func TestAFinishedSignInIsSavedToItsProvider(t *testing.T) {
	t.Parallel()
	configuration := &config.Configuration{}
	configuration.Agent.Providers = []config.AgentProvider{
		{Name: "keyed", Kind: config.AgentProviderKindOpenAI, APIKey: "a-key"},
		{Name: "plan", Kind: config.AgentProviderKindCodex, RefreshToken: "the-old", Account: "the-old-account"},
	}
	signedIn := &llm.SignInResult{RefreshToken: "the-new", Account: "an-account"}
	if err := assistantapi.KeepSignIn(configuration, "plan", signedIn); err != nil {
		t.Fatal(err)
	}
	if err := assistantapi.KeepSignIn(configuration, "another", signedIn); err != nil {
		t.Fatal(err)
	}
	if err := assistantapi.KeepSignIn(configuration, "keyed", signedIn); err == nil {
		t.Error("a keyed provider took a sign-in")
	}
	providers := configuration.Agent.Providers
	if len(providers) != 3 || providers[1].RefreshToken != "the-new" || providers[1].Account != "an-account" {
		t.Errorf("the existing provider was not signed in again: %+v", providers)
	}
	if created := providers[2]; created.Name != "another" || created.Kind != config.AgentProviderKindCodex || !created.IsEnabled() || created.RefreshToken != "the-new" {
		t.Errorf("the new provider is %+v", created)
	}
	if providers[0].RefreshToken != "" || providers[0].APIKey != "a-key" {
		t.Errorf("the keyed provider changed: %+v", providers[0])
	}
}
