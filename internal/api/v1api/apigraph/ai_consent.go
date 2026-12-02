package apigraph

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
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

// AIConsentView is the caller's agreement and what it is an agreement to.
type AIConsentView struct {
	// IsConsentGiven says the caller agreed and has not withdrawn.
	IsConsentGiven bool `json:"isConsentGiven"`

	// ConsentedAt is when they agreed, null while IsConsentGiven is false.
	ConsentedAt *time.Time `json:"consentedAt"`

	// Providers are the AI services this server's assistant uses, each named
	// once. Empty when the operator has configured none.
	Providers []*AIConsentProvider `json:"providers"`
}

// AIConsentProvider is one AI service the server sends to.
type AIConsentProvider struct {
	// ProviderName is the service's own name, such as OpenAI. For a model
	// the operator runs themselves it is the name of its API's family, and
	// IsSelfHosted says so, so that a client words it as a self-hosted model.
	ProviderName string `json:"providerName"`

	// IsSelfHosted says the service is a model at an address of the
	// operator's own rather than the company's.
	IsSelfHosted bool `json:"isSelfHosted"`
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
	return self.aiConsentView(found), nil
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
	updated, err := tx.UpdateUser(principal.User.ID, func(user *models.User) error {
		// Asked twice, it keeps the first time: the date they agreed.
		if user.AIConsentAt == nil {
			consentedAt := time.Now()
			user.AIConsentAt = &consentedAt
		}
		return nil
	})
	if err != nil {
		return nil, translateError(err)
	}
	log.Noticef("%s agreed to send their data to the AI provider", operatorName(ctx))
	return self.aiConsentView(updated), nil
}

func (self *graph) WithdrawAIConsent(ctx context.Context) (*AIConsentView, error) {
	user, err := self.requireAccount(ctx)
	if err != nil {
		return nil, err
	}
	tx := self.transaction(ctx)
	updated, err := tx.UpdateUser(user.ID, func(user *models.User) error {
		user.AIConsentAt = nil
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
	return self.aiConsentView(updated), nil
}

func (self *graph) aiConsentView(user *models.User) *AIConsentView {
	view := &AIConsentView{
		IsConsentGiven: user.HasAIConsent(),
		ConsentedAt:    user.AIConsentAt,
		Providers:      aiConsentProviders(&self.config.Current().Agent),
	}
	return view
}

// aiConsentProviders is the AI services the configuration sends to: the
// provider of every model named in the models section, of the transcription
// and embedding models, and the voice provider, each once, in the order the
// configuration lists its providers. A provider that is switched off, or that
// no model names, is not one the assistant sends to.
func aiConsentProviders(configuration *config.Agent) []*AIConsentProvider {
	names := map[string]bool{}
	for _, work := range config.AgentWorks {
		names[configuration.Models.ForWork(work)] = true
	}
	for _, name := range []string{
		configuration.Models.Default, configuration.Models.Fast, configuration.Models.Quick,
		configuration.Models.Embedding, configuration.Models.Decide, configuration.Models.Categorize,
		configuration.Models.Transcription,
	} {
		names[name] = true
	}
	for _, name := range configuration.Models.Choices {
		names[name] = true
	}
	inUse := map[string]bool{}
	for name := range names {
		if providerName, _ := config.SplitModelName(name); providerName != "" {
			inUse[providerName] = true
		}
	}
	if voiceProvider := configuration.VoiceProvider(); voiceProvider != nil && configuration.Voice.Enabled {
		inUse[voiceProvider.Name] = true
	}
	providers := []*AIConsentProvider{}
	seen := map[string]bool{}
	for index := range configuration.Providers {
		provider := &configuration.Providers[index]
		if !inUse[provider.Name] || !provider.IsEnabled() {
			continue
		}
		view := aiConsentProviderOf(provider)
		key := fmt.Sprintf("%s/%t", view.ProviderName, view.IsSelfHosted)
		if seen[key] {
			continue
		}
		seen[key] = true
		providers = append(providers, view)
	}
	return providers
}

// aiConsentProviderOf names the service a provider entry reaches. The kinds
// of API are the companies' (openai, anthropic, gemini), and a base address
// that is not the company's own is a model the operator hosts.
func aiConsentProviderOf(provider *config.AgentProvider) *AIConsentProvider {
	view := &AIConsentProvider{}
	switch provider.Kind {
	case config.AgentProviderKindOpenAI:
		view.ProviderName = "OpenAI"
		view.IsSelfHosted = isOtherThanCompanyAddress(provider.BaseURL, "api.openai.com")
	case config.AgentProviderKindCodex:
		view.ProviderName = "OpenAI"
	case config.AgentProviderKindAnthropic:
		view.ProviderName = "Anthropic"
		view.IsSelfHosted = isOtherThanCompanyAddress(provider.BaseURL, "api.anthropic.com")
	case config.AgentProviderKindGemini:
		view.ProviderName = "Google"
		view.IsSelfHosted = isOtherThanCompanyAddress(provider.BaseURL, "generativelanguage.googleapis.com")
	case config.AgentProviderKindTypeSafe:
		view.ProviderName = "TypeSafe"
	default:
		view.ProviderName = provider.Name
	}
	return view
}

// isOtherThanCompanyAddress says a base address names some other host than
// the company's own, which is how a model run by the operator is reached. An
// empty address is the company's.
func isOtherThanCompanyAddress(baseURL, companyHost string) bool {
	if strings.TrimSpace(baseURL) == "" {
		return false
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Hostname() == "" {
		return true
	}
	return !strings.EqualFold(parsed.Hostname(), companyHost)
}
