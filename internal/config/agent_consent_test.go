package config

import (
	"slices"
	"strings"
	"testing"
)

func TestAServiceIsNamedForWhereItsDataGoes(t *testing.T) {
	cases := []struct {
		baseURL          string
		wantName         string
		wantIsSelfHosted bool
	}{
		{baseURL: "", wantName: "OpenAI"},
		{baseURL: "https://api.openai.com/v1", wantName: "OpenAI"},
		{baseURL: "http://127.0.0.1:8000/v1", wantName: "models", wantIsSelfHosted: true},
		{baseURL: "http://192.168.1.20:8000/v1", wantName: "models", wantIsSelfHosted: true},
		{baseURL: "http://gpu-box:8000/v1", wantName: "models", wantIsSelfHosted: true},
		{baseURL: "http://inference.lan/v1", wantName: "models", wantIsSelfHosted: true},
		{baseURL: "https://api.example-models.test/v1", wantName: "api.example-models.test"},
	}
	for _, testCase := range cases {
		view := consentProviderOf(&AgentProvider{Name: "models", Kind: AgentProviderKindOpenAI, BaseURL: testCase.baseURL})
		// Nothing is linked unless the operator configured a policy.
		if view.Name != testCase.wantName || view.IsSelfHosted != testCase.wantIsSelfHosted || view.PrivacyURL != "" {
			t.Errorf("%q: got %+v", testCase.baseURL, view)
		}
	}
}

// The privacy policy is the one configured on the provider: a model the
// operator runs may link their own, and an address is used as written.
func TestThePrivacyPolicyIsTheOneConfigured(t *testing.T) {
	view := consentProviderOf(&AgentProvider{Name: "house", Kind: AgentProviderKindOpenAI, BaseURL: "http://192.168.1.20:8000/v1", PrivacyURL: " https://operator.example.com/privacy "})
	if !view.IsSelfHosted || view.PrivacyURL != "https://operator.example.com/privacy" {
		t.Errorf("a self-hosted model with its operator's policy: %+v", view)
	}
}

func TestOneCompanyReachedTwoWaysIsAskedAboutOnce(t *testing.T) {
	configuration := Agent{Providers: []AgentProvider{
		{Name: "signin", Kind: AgentProviderKindCodex},
		{Name: "key", Kind: AgentProviderKindOpenAI, PrivacyURL: "https://models.example.com/privacy"},
		{Name: "house", Kind: AgentProviderKindOpenAI, BaseURL: "http://192.168.1.20:8000/v1"},
	}}
	configuration.Models.Default = "signin:large"
	configuration.Models.Embedding = "key:small"
	configuration.Models.Decide = "house:tiny"

	providers := configuration.ConsentProviders()
	if len(providers) != 2 {
		t.Fatalf("want OpenAI once and the operator's model, got %+v", providers)
	}
	// The policy configured on either entry is the company's.
	if providers[0].Name != "OpenAI" || providers[0].PrivacyURL != "https://models.example.com/privacy" || len(providers[0].Keys) != 2 || !slices.Equal(providers[0].UsedFor, []string{ConsentUseConversation, ConsentUseBackground, ConsentUseEmbeddings}) {
		t.Errorf("OpenAI: got %+v", providers[0])
	}
	if !providers[1].IsSelfHosted {
		t.Errorf("operator's model: got %+v", providers[1])
	}
	if keys := configuration.ConsentProviderKeys(); len(keys) != 3 {
		t.Errorf("every way in is agreed to separately, got %v", keys)
	}
}

// A privacy policy is a web page a person opens, so only an http or https
// address is taken.
func TestAPrivacyPolicyMustBeAWebPage(t *testing.T) {
	for address, isValid := range map[string]bool{
		"https://models.example.com/privacy": true,
		"http://models.example.com/privacy":  true,
		"javascript:alert(1)":                false,
		"models.example.com/privacy":         false,
		"https://":                           false,
	} {
		configuration := Default()
		configuration.Agent.Providers = append(configuration.Agent.Providers, AgentProvider{Name: "models", Kind: AgentProviderKindOpenAI, PrivacyURL: address})
		err := configuration.Validate()
		hasProblem := err != nil && strings.Contains(err.Error(), "privacyUrl")
		if hasProblem == isValid {
			t.Errorf("%q: %v", address, err)
		}
	}
}
