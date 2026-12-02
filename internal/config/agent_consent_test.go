package config

import (
	"slices"
	"testing"
)

func TestAServiceIsNamedForWhereItsDataGoes(t *testing.T) {
	cases := []struct {
		baseURL          string
		wantName         string
		wantIsSelfHosted bool
		wantPrivacyURL   bool
	}{
		{baseURL: "", wantName: "OpenAI", wantPrivacyURL: true},
		{baseURL: "https://api.openai.com/v1", wantName: "OpenAI", wantPrivacyURL: true},
		{baseURL: "http://127.0.0.1:8000/v1", wantName: "models", wantIsSelfHosted: true},
		{baseURL: "http://192.168.1.20:8000/v1", wantName: "models", wantIsSelfHosted: true},
		{baseURL: "http://gpu-box:8000/v1", wantName: "models", wantIsSelfHosted: true},
		{baseURL: "http://inference.lan/v1", wantName: "models", wantIsSelfHosted: true},
		{baseURL: "https://api.example-models.test/v1", wantName: "api.example-models.test"},
	}
	for _, testCase := range cases {
		view := consentProviderOf(&AgentProvider{Name: "models", Kind: AgentProviderKindOpenAI, BaseURL: testCase.baseURL})
		if view.Name != testCase.wantName || view.IsSelfHosted != testCase.wantIsSelfHosted || (view.PrivacyURL != "") != testCase.wantPrivacyURL {
			t.Errorf("%q: got %+v", testCase.baseURL, view)
		}
	}
}

func TestOneCompanyReachedTwoWaysIsAskedAboutOnce(t *testing.T) {
	configuration := Agent{Providers: []AgentProvider{
		{Name: "signin", Kind: AgentProviderKindCodex},
		{Name: "key", Kind: AgentProviderKindOpenAI},
		{Name: "house", Kind: AgentProviderKindOpenAI, BaseURL: "http://192.168.1.20:8000/v1"},
	}}
	configuration.Models.Default = "signin:large"
	configuration.Models.Embedding = "key:small"
	configuration.Models.Decide = "house:tiny"

	providers := configuration.ConsentProviders()
	if len(providers) != 2 {
		t.Fatalf("want OpenAI once and the operator's model, got %+v", providers)
	}
	if providers[0].Name != "OpenAI" || len(providers[0].Keys) != 2 || !slices.Equal(providers[0].UsedFor, []string{ConsentUseConversation, ConsentUseBackground, ConsentUseEmbeddings}) {
		t.Errorf("OpenAI: got %+v", providers[0])
	}
	if !providers[1].IsSelfHosted {
		t.Errorf("operator's model: got %+v", providers[1])
	}
	if keys := configuration.ConsentProviderKeys(); len(keys) != 3 {
		t.Errorf("every way in is agreed to separately, got %v", keys)
	}
}
