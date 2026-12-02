package config

import (
	"net"
	"net/url"
	"slices"
	"strings"
)

// The ways a provider is used on a server, as the screen that asks for the
// person's agreement says them. They are codes: each client words them in the
// person's language.
const (
	ConsentUseConversation  = "conversation"
	ConsentUseBackground    = "background"
	ConsentUseDecisions     = "decisions"
	ConsentUseEmbeddings    = "embeddings"
	ConsentUseTranscription = "transcription"
	ConsentUseVoice         = "voice"
)

var consentUseOrder = []string{ConsentUseConversation, ConsentUseBackground, ConsentUseDecisions, ConsentUseEmbeddings, ConsentUseTranscription, ConsentUseVoice}

// ConsentProvider is one AI service this server sends a person's data to, as
// the person is asked about it.
type ConsentProvider struct {
	// Keys are the service's identities: each provider entry's kind and the
	// host it is reached at. One company reached two ways (an API key and a
	// subscription sign-in) is one service with two keys. What a person agreed
	// to is a list of keys, so that a service the operator adds later is asked
	// about again, and one that is removed is not.
	Keys []string

	// Name is the company's name for a known service, else the configured
	// provider's own name.
	Name string

	// IsSelfHosted says the service is at an address of the operator's own
	// rather than the company's.
	IsSelfHosted bool

	// UsedFor says what this server uses it for, as ConsentUse codes.
	UsedFor []string

	// PrivacyURL is the company's privacy policy; empty for a self-hosted
	// model and for a service with no public page to point to.
	PrivacyURL string
}

// ConsentProviders are the services the enabled providers some model or the
// voice setting names reach, each company once, in the order the
// configuration lists them. A server with none sends nothing to an AI
// service, and nobody is asked.
func (self *Agent) ConsentProviders() []ConsentProvider {
	uses := map[string]map[string]bool{}
	use := func(modelName, code string) {
		if providerName, _ := SplitModelName(modelName); providerName != "" {
			if uses[providerName] == nil {
				uses[providerName] = map[string]bool{}
			}
			uses[providerName][code] = true
		}
	}
	for _, work := range AgentWorks {
		code := ConsentUseBackground
		if work == AgentWorkAsk || work == AgentWorkReply || work == AgentWorkSchedule {
			code = ConsentUseConversation
		}
		use(self.Models.ForWork(work), code)
	}
	for _, name := range append([]string{self.Models.Default, self.Models.Quick}, self.Models.Choices...) {
		use(name, ConsentUseConversation)
	}
	use(self.Models.Fast, ConsentUseBackground)
	use(self.Models.Decide, ConsentUseDecisions)
	use(self.Models.Categorize, ConsentUseDecisions)
	use(self.Models.Embedding, ConsentUseEmbeddings)
	use(self.Models.Transcription, ConsentUseTranscription)
	if voiceProvider := self.VoiceProvider(); voiceProvider != nil && self.Voice.Enabled {
		use(voiceProvider.Name+":voice", ConsentUseVoice)
	}

	providers := []ConsentProvider{}
	for index := range self.Providers {
		provider := &self.Providers[index]
		if len(uses[provider.Name]) == 0 || !provider.IsEnabled() {
			continue
		}
		view := consentProviderOf(provider)
		position := slices.IndexFunc(providers, func(known ConsentProvider) bool {
			return known.Name == view.Name && known.IsSelfHosted == view.IsSelfHosted && known.PrivacyURL == view.PrivacyURL
		})
		if position < 0 {
			providers = append(providers, view)
			position = len(providers) - 1
		} else if !slices.Contains(providers[position].Keys, view.Keys[0]) {
			providers[position].Keys = append(providers[position].Keys, view.Keys[0])
		}
		for code := range uses[provider.Name] {
			if !slices.Contains(providers[position].UsedFor, code) {
				providers[position].UsedFor = append(providers[position].UsedFor, code)
			}
		}
		slices.SortFunc(providers[position].UsedFor, func(first, second string) int {
			return slices.Index(consentUseOrder, first) - slices.Index(consentUseOrder, second)
		})
	}
	return providers
}

// ConsentProviderKeys are the identities of ConsentProviders.
func (self *Agent) ConsentProviderKeys() []string {
	keys := []string{}
	for _, provider := range self.ConsentProviders() {
		keys = append(keys, provider.Keys...)
	}
	return keys
}

// consentProviderOf names the service a provider entry reaches. The kinds of
// API are the companies' (openai, anthropic, gemini), and a base address that
// is not the company's own is a model somebody hosts.
func consentProviderOf(provider *AgentProvider) ConsentProvider {
	key := provider.Kind
	if host := hostOf(provider.BaseURL); host != "" {
		key += "@" + host
	}
	view := ConsentProvider{Name: provider.Name}
	switch provider.Kind {
	case AgentProviderKindOpenAI:
		view.Name, view.PrivacyURL = "OpenAI", "https://openai.com/policies/privacy-policy"
		view.IsSelfHosted = isOtherThanCompanyHost(provider.BaseURL, "api.openai.com")
	case AgentProviderKindCodex:
		view.Name, view.PrivacyURL = "OpenAI", "https://openai.com/policies/privacy-policy"
	case AgentProviderKindAnthropic:
		view.Name, view.PrivacyURL = "Anthropic", "https://www.anthropic.com/legal/privacy"
		view.IsSelfHosted = isOtherThanCompanyHost(provider.BaseURL, "api.anthropic.com")
	case AgentProviderKindGemini:
		view.Name, view.PrivacyURL = "Google", "https://policies.google.com/privacy"
		view.IsSelfHosted = isOtherThanCompanyHost(provider.BaseURL, "generativelanguage.googleapis.com")
	case AgentProviderKindTypeSafe:
		view.Name = "TypeSafe"
	}
	if view.IsSelfHosted {
		// Not the company's own address. Only one on the server's own network
		// is the operator's model; anywhere else is another company's service
		// that speaks the same API, named by its address so the person knows
		// where their data goes.
		view.PrivacyURL = ""
		if host := hostOf(provider.BaseURL); host != "" && !isOwnNetworkHost(host) {
			view.Name, view.IsSelfHosted = host, false
		} else {
			view.Name = provider.Name
		}
	} else {
		// The company's own address is the kind alone, however it is written.
		key = provider.Kind
	}
	view.Keys = []string{key}
	return view
}

func hostOf(baseURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

func isOtherThanCompanyHost(baseURL, companyHost string) bool {
	if strings.TrimSpace(baseURL) == "" {
		return false
	}
	host := hostOf(baseURL)
	return host == "" || host != companyHost
}

// isOwnNetworkHost says a host is on the server's own network: a loopback or
// private address, or a name with no dot or one of the names kept for local
// networks.
func isOwnNetworkHost(host string) bool {
	if address := net.ParseIP(host); address != nil {
		return address.IsLoopback() || address.IsPrivate() || address.IsLinkLocalUnicast()
	}
	if !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range []string{".local", ".internal", ".lan", ".home.arpa", ".localhost"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}
