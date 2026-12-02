package config

import "testing"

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
		{baseURL: "https://api.example-models.com/v1", wantName: "api.example-models.com"},
	}
	for _, testCase := range cases {
		view := consentProviderOf(&AgentProvider{Name: "models", Kind: AgentProviderKindOpenAI, BaseURL: testCase.baseURL})
		if view.Name != testCase.wantName || view.IsSelfHosted != testCase.wantIsSelfHosted || (view.PrivacyURL != "") != testCase.wantPrivacyURL {
			t.Errorf("%q: got %+v", testCase.baseURL, view)
		}
	}
}
