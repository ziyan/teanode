package graphaccess

import (
	"context"
	"slices"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
)

// providerDisplayName is the provider as people know it. The kind says
// who runs it unless the provider has an address of its own, which makes it
// some other service speaking the same API (a local server, a gateway), and
// then the name the operator gave it is the only name there is.
func providerDisplayName(provider *config.AgentProvider) string {
	if strings.TrimSpace(provider.BaseURL) != "" {
		return provider.Name
	}
	switch provider.Kind {
	case config.AgentProviderKindOpenAI, config.AgentProviderKindCodex:
		return "OpenAI"
	case config.AgentProviderKindAnthropic:
		return "Anthropic"
	case config.AgentProviderKindGemini:
		return "Google"
	case config.AgentProviderKindTypeSafe:
		return "TypeSafe"
	}
	return provider.Name
}

// ModelProviderName names the provider that runs the agent's model for
// this person, which is where what the agent reads goes: OpenAI, Anthropic,
// Google or the operator's own name for it. A typed turn starts on the quick
// model when the operator set one, so its provider is named too when it is
// another. Empty when no model is set up.
func ModelProviderName(ctx context.Context, store config.Store, userId string) (string, error) {
	configuration := store.Current()
	askModel := configuration.Agent.Models.ForWork(config.AgentWorkAsk)
	found, err := api.ContextTransaction(ctx).GetAgentByUser(userId)
	if err != nil {
		return "", err
	}
	// The person's own choice counts only while it is still one of the
	// operator's choices, as it does when a turn is answered.
	if found != nil && strings.TrimSpace(found.AskModel) != "" {
		for _, choice := range configuration.Agent.Models.Choices {
			if choice == strings.TrimSpace(found.AskModel) {
				askModel = choice
			}
		}
	}
	names := []string{}
	for _, modelName := range []string{askModel, configuration.Agent.Models.Quick} {
		providerName, _ := config.SplitModelName(modelName)
		if providerName == "" {
			continue
		}
		displayName := providerName
		if provider := configuration.Agent.Provider(providerName); provider != nil {
			displayName = providerDisplayName(provider)
		}
		if !slices.Contains(names, displayName) {
			names = append(names, displayName)
		}
	}
	return strings.Join(names, " and "), nil
}
