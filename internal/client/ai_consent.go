package client

import (
	"context"
	"time"
)

// AIConsent is whether the signed-in person agreed that their assistant may
// send what it works with to the AI providers this server uses.
type AIConsent struct {
	IsConsentGiven bool `json:"isConsentGiven"`
	// IsConsentNeeded says the server uses a service they have not agreed to.
	IsConsentNeeded bool                 `json:"isConsentNeeded"`
	ConsentedAt     *time.Time           `json:"consentedAt"`
	Providers       []*AIConsentProvider `json:"providers"`
}

// AIConsentProvider is one AI service the server sends to.
type AIConsentProvider struct {
	ProviderName string   `json:"providerName"`
	IsSelfHosted bool     `json:"isSelfHosted"`
	UsedFor      []string `json:"usedFor"`
	PrivacyURL   string   `json:"privacyUrl"`
	IsNew        bool     `json:"isNew"`
}

const aiConsentFields = `{ isConsentGiven isConsentNeeded consentedAt providers { providerName isSelfHosted usedFor privacyUrl isNew } }`

// ReadAIConsent reads the signed-in person's agreement.
func ReadAIConsent(ctx context.Context, connection *Client) (*AIConsent, error) {
	var result struct {
		ReadAIConsent *AIConsent `json:"ReadAIConsent"`
	}
	if err := connection.Execute(ctx, `query { ReadAIConsent `+aiConsentFields+` }`, nil, &result); err != nil {
		return nil, err
	}
	return result.ReadAIConsent, nil
}

// GiveAIConsent records that the signed-in person agrees.
func GiveAIConsent(ctx context.Context, connection *Client) (*AIConsent, error) {
	var result struct {
		GiveAIConsent *AIConsent `json:"GiveAIConsent"`
	}
	if err := connection.Execute(ctx, `mutation { GiveAIConsent `+aiConsentFields+` }`, nil, &result); err != nil {
		return nil, err
	}
	return result.GiveAIConsent, nil
}

// WithdrawAIConsent takes the agreement back and turns their agent off.
func WithdrawAIConsent(ctx context.Context, connection *Client) (*AIConsent, error) {
	var result struct {
		WithdrawAIConsent *AIConsent `json:"WithdrawAIConsent"`
	}
	if err := connection.Execute(ctx, `mutation { WithdrawAIConsent `+aiConsentFields+` }`, nil, &result); err != nil {
		return nil, err
	}
	return result.WithdrawAIConsent, nil
}
