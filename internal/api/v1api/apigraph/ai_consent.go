package apigraph

import (
	"context"
	"fmt"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/models"
)

// AIConsentQuery is whether the caller agreed that their assistant may send
// what it works with to the AI provider this server uses.
type AIConsentQuery interface {
	// Whether the caller has agreed, when, and which AI providers this
	// server's assistant uses, for the screen that asks. Needs sign-in only:
	// it is asked before anything else of the assistant is.
	ReadAIConsent(ctx context.Context) (*AIConsentView, error)
}

// AIConsentMutation gives and takes back that agreement.
type AIConsentMutation interface {
	// Agree that the assistant may send what the caller types, attaches and
	// has it read for a request to the AI providers named by ReadAIConsent.
	// The person's own: refused to an operator signed in as them and to a
	// command the agent ran for them.
	GiveAIConsent(ctx context.Context) (*AIConsentView, error)

	// Take the agreement back. The caller's agent is turned off, its queued
	// work is cancelled, and nothing more of theirs goes to a provider.
	WithdrawAIConsent(ctx context.Context) (*AIConsentView, error)
}

// AIConsentView is the caller's agreement and what it is an agreement to,
// the same for the dashboard and both apps.
type AIConsentView struct {
	// IsConsentGiven says the caller agreed and has not withdrawn. It can be
	// true while IsConsentNeeded is too: the operator added a service since.
	IsConsentGiven bool `json:"isConsentGiven"`

	// IsConsentNeeded says the caller has to be asked: the server uses at
	// least one AI service, they may use the assistant and it is on, and
	// they have not agreed to every one of them. False while the operator
	// has configured none, the caller has no assistant, or theirs is off,
	// and the screen that asks never shows.
	IsConsentNeeded bool `json:"isConsentNeeded"`

	// ConsentedAt is when they agreed, null while IsConsentGiven is false.
	ConsentedAt *time.Time `json:"consentedAt"`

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

	// PrivacyURL is the company's privacy policy; empty for a model the
	// operator hosts.
	PrivacyURL string `json:"privacyUrl"`

	// IsNew says the caller has not agreed to this service: it was added after
	// they did, or they have not agreed at all.
	IsNew bool `json:"isNew"`
}

// agentOffByWithdrawnConsent is why the agent is off, for the log.
const agentOffByWithdrawnConsent = "the person withdrew their agreement to the AI provider"

// giveAIConsentIsThePersons is the refusal for what is not the person's own
// word: the agent's, or an operator's.
const giveAIConsentIsThePersons = "agreeing to send your data to the AI provider is your own word: say it in Settings in the dashboard or the phone app, or with `teanode user ai-consent allow` typed by you"

func (self *graph) ReadAIConsent(ctx context.Context) (*AIConsentView, error) {
	user, err := self.requireAccount(ctx)
	if err != nil {
		return nil, err
	}
	found, err := self.transaction(ctx).GetUser(user.ID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, api.ErrNotLoggedIn
	}
	return self.aiConsentView(ctx, found), nil
}

func (self *graph) GiveAIConsent(ctx context.Context) (*AIConsentView, error) {
	principal, err := self.requireSignedIn(ctx)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotLoggedIn
	}
	// The agent's own operations carry no credential kind, and a command the
	// agent ran carries the header: neither is the person.
	if principal.IsImpersonation() || principal.CredentialKind == "" {
		return nil, fmt.Errorf("%w: %s", api.ErrPermissionDenied, giveAIConsentIsThePersons)
	}
	if request := api.ContextRequest(ctx); request != nil && request.Header.Get(api.AgentCommandHeader) != "" {
		return nil, fmt.Errorf("%w: %s", api.ErrPermissionDenied, giveAIConsentIsThePersons)
	}
	tx := self.transaction(ctx)
	providerKeys := self.config.Current().Agent.ConsentProviderKeys()
	updated, err := tx.UpdateUser(principal.User.ID, func(user *models.User) error {
		// Asked twice with nothing new to agree to, it keeps the first time:
		// the date they agreed. Agreeing to a service added since is a new
		// agreement and a new date.
		if user.AIConsentAt == nil || !user.HasAgreedTo(providerKeys) {
			consentedAt := time.Now()
			user.AIConsentAt = &consentedAt
		}
		user.AIConsentProviders = providerKeys
		return nil
	})
	if err != nil {
		return nil, translateError(err)
	}
	log.Noticef("%s agreed to send their data to the AI provider", operatorName(ctx))
	return self.aiConsentView(ctx, updated), nil
}

func (self *graph) WithdrawAIConsent(ctx context.Context) (*AIConsentView, error) {
	user, err := self.requireAccount(ctx)
	if err != nil {
		return nil, err
	}
	tx := self.transaction(ctx)
	updated, err := tx.UpdateUser(user.ID, func(user *models.User) error {
		user.AIConsentAt = nil
		user.AIConsentProviders = nil
		return nil
	})
	if err != nil {
		return nil, translateError(err)
	}
	// Turned off the way the agent page turns it off: queued work is
	// cancelled and what was learned is kept.
	found, err := tx.GetAgentByUser(user.ID)
	if err != nil {
		return nil, err
	}
	if found != nil {
		if _, err := tx.UpdateAgent(found.ID, func(agent *models.Agent) error {
			agent.Enabled = false
			return nil
		}); err != nil {
			return nil, translateError(err)
		}
		if _, err := tx.CancelAgentJobs(found.ID, ""); err != nil {
			return nil, err
		}
	}
	log.Noticef("%s withdrew their agreement to the AI provider and turned their agent off (%s)", operatorName(ctx), agentOffByWithdrawnConsent)
	return self.aiConsentView(ctx, updated), nil
}

func (self *graph) aiConsentView(ctx context.Context, user *models.User) *AIConsentView {
	configuration := &self.config.Current().Agent
	// Only somebody with an assistant is asked: the apps ask as soon as they
	// open, and a person who can only read mail or chat has nothing to agree
	// to.
	principal := api.ContextPrincipal(ctx)
	canUseAssistant := configuration.Enabled && principal != nil && principal.Permissions.Has(models.PermissionAgentUse)
	// Nor is somebody whose assistant is off: withdrawing turns it off, and
	// the apps' screen has only the one answer, so asking again would take
	// the withdrawal back. Turning the assistant on again asks.
	if canUseAssistant {
		if found, err := self.transaction(ctx).GetAgentByUser(user.ID); err == nil && found != nil && !found.Enabled {
			canUseAssistant = false
		}
	}
	providers := []*AIConsentProvider{}
	for _, provider := range configuration.ConsentProviders() {
		providers = append(providers, &AIConsentProvider{
			ProviderName: provider.Name, IsSelfHosted: provider.IsSelfHosted, UsedFor: provider.UsedFor, PrivacyURL: provider.PrivacyURL,
			IsNew: !user.HasAgreedTo(provider.Keys),
		})
	}
	return &AIConsentView{
		IsConsentGiven:  user.AIConsentAt != nil,
		IsConsentNeeded: canUseAssistant && !agent.HasAIConsent(user, configuration),
		ConsentedAt:     user.AIConsentAt,
		Providers:       providers,
	}
}
