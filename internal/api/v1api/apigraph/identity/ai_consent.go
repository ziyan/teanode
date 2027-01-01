package identity

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/models"
)

// AIConsentQuery is what the phone apps need to ask a person whether their
// assistant may send what it works with to the AI services this server uses.
// The server keeps no agreement: each app remembers on its own device that
// the person tapped Continue, and compares the services it remembers with the
// ones listed here.
type AIConsentQuery interface {
	// Whether the caller is to be asked, and which AI services this server
	// uses, for the screen that asks. Needs sign-in only: it is asked before
	// anything else of the assistant is.
	ReadAIConsent(ctx context.Context) (*AIConsentView, error)
}

// AIConsentView is what the apps ask about, the same for both.
type AIConsentView struct {
	// IsConsentNeeded says the app is to ask: the server uses at least one AI
	// service, the caller may use the assistant, and the caller's own
	// assistant is not switched off. False while the operator
	// has configured no service, the caller has no assistant, or theirs is
	// off. It does not depend on what the app remembers: the app compares
	// that with each provider's ProviderKeys itself.
	IsConsentNeeded bool `json:"isConsentNeeded"`

	// Providers are the AI services this server sends to, each once, with
	// what this server uses it for. Empty when the operator has configured
	// none.
	Providers []*AIConsentProvider `json:"providers"`
}

// AIConsentProvider is one AI service the server sends to.
type AIConsentProvider struct {
	// ProviderName is the company's name for the service, such as OpenAI, or
	// the name the operator gave it. IsSelfHosted says it is a model at an
	// address of the operator's own, which a client words as such.
	ProviderName string `json:"providerName"`
	IsSelfHosted bool   `json:"isSelfHosted"`

	// UsedFor says what this server uses it for: conversation, background,
	// decisions, embeddings, transcription or voice. Each client words them
	// in the person's language.
	UsedFor []string `json:"usedFor"`

	// PrivacyURL is the privacy policy the operator configured on the
	// provider; empty when none was.
	PrivacyURL string `json:"privacyUrl"`

	// ProviderKeys are the identities of this service that an app remembers
	// the person agreed to, so that a service added later is asked about
	// again and one removed is not.
	ProviderKeys []string `json:"providerKeys"`
}

func (self *IdentityResolver) ReadAIConsent(ctx context.Context) (*AIConsentView, error) {
	user, err := self.RequireAccount(ctx)
	if err != nil {
		return nil, err
	}
	configuration := &self.Config.Current().Agent
	providers := []*AIConsentProvider{}
	for _, provider := range configuration.ConsentProviders() {
		providers = append(providers, &AIConsentProvider{
			ProviderName: provider.Name, IsSelfHosted: provider.IsSelfHosted, UsedFor: provider.UsedFor, PrivacyURL: provider.PrivacyURL,
			ProviderKeys: append([]string{}, provider.Keys...),
		})
	}
	// Only somebody with an assistant is asked: the apps ask as soon as they
	// open, and a person who can only read mail or chat has nothing to agree
	// to.
	principal := api.ContextPrincipal(ctx)
	canUseAssistant := configuration.Enabled && principal != nil && principal.Permissions.Has(models.PermissionAgentUse)
	// Nor is somebody whose assistant is off: they are asked when they turn
	// it on.
	if canUseAssistant {
		if found, err := api.ContextTransaction(ctx).GetAgentByUser(user.ID); err == nil && found != nil && !found.Enabled {
			canUseAssistant = false
		}
	}
	return &AIConsentView{
		IsConsentNeeded: canUseAssistant && len(providers) > 0,
		Providers:       providers,
	}, nil
}
