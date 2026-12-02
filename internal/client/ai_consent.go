package client

import "context"

// AIConsent is what the phone apps ask about: whether the signed-in person is
// to be asked, and the AI services this server sends to. The server keeps no
// agreement; each app remembers it on its own device.
type AIConsent struct {
	IsConsentNeeded bool                 `json:"isConsentNeeded"`
	Providers       []*AIConsentProvider `json:"providers"`
}

// AIConsentProvider is one AI service the server sends to.
type AIConsentProvider struct {
	ProviderName string   `json:"providerName"`
	IsSelfHosted bool     `json:"isSelfHosted"`
	UsedFor      []string `json:"usedFor"`
	PrivacyURL   string   `json:"privacyUrl"`
	ProviderKeys []string `json:"providerKeys"`
}

// ReadAIConsent reads the AI services this server uses.
func ReadAIConsent(ctx context.Context, connection *Client) (*AIConsent, error) {
	var result struct {
		ReadAIConsent *AIConsent `json:"ReadAIConsent"`
	}
	if err := connection.Execute(ctx, `query { ReadAIConsent { isConsentNeeded providers { providerName isSelfHosted usedFor privacyUrl providerKeys } } }`, nil, &result); err != nil {
		return nil, err
	}
	return result.ReadAIConsent, nil
}
