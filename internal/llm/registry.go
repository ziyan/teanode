package llm

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// modelsCacheLifetime is how long a provider's model list is kept. Five
// minutes: long enough that a settings page opened twice does not ask
// twice, short enough that a model pulled into a local server appears
// before anyone wonders why it has not.
const modelsCacheLifetime = 5 * time.Minute

// Registry holds one client per enabled provider and answers the question
// the rest of the server asks: which provider and model does this kind of
// work.
type Registry struct {
	configuration config.Agent
	providers     map[string]*providerEntry

	cacheMutex sync.Mutex
	cache      map[string]cachedModels

	// entriesMutex guards each provider's ModelEntries, which
	// RefreshModelEntries replaces when the settings change. The slice is
	// replaced whole and never changed in place, so a reader that has
	// taken it under the read lock may keep using it after letting go.
	entriesMutex sync.RWMutex

	// now is the clock the providers' holds are judged by; nil is the real
	// one. A test sets it to step past a hold without waiting.
	now func() time.Time

	// backMutex guards onProviderBack, which is told the name of a provider
	// a success has lifted a hold on.
	backMutex      sync.Mutex
	onProviderBack func(provider string)

	// recheckingMutex guards rechecking, the providers whose spent plan is
	// being asked again; one asker each.
	recheckingMutex sync.Mutex
	rechecking      map[string]bool

	// wait is how the plan asker waits; nil is time.Sleep. A test replaces it.
	wait func(duration time.Duration)
}

type providerEntry struct {
	configuration config.AgentProvider
	service       Service

	// hold is set when the provider refuses for want of allowance, and
	// modelHolds, by model, when one of its models is rate limited. See
	// hold.go.
	hold            providerHold
	modelHoldsMutex sync.Mutex
	modelHolds      map[string]*providerHold
}

// offered is the provider's configuration with the model entries as they
// are now.
func (self *Registry) offered(entry *providerEntry) *config.AgentProvider {
	self.entriesMutex.RLock()
	defer self.entriesMutex.RUnlock()
	provider := entry.configuration
	return &provider
}

// RefreshModelEntries has each provider offer the model entries the given
// configuration lists now, so that a model added in the settings resolves
// without a restart. Providers, keys and roles are not touched: those still
// take effect when the server starts.
func (self *Registry) RefreshModelEntries(configuration *config.Agent) {
	if self == nil || configuration == nil {
		return
	}
	copied := *configuration
	copied.Providers = make([]config.AgentProvider, len(configuration.Providers))
	for index, declared := range configuration.Providers {
		declared.ModelEntries = append([]config.AgentModelEntry(nil), declared.ModelEntries...)
		copied.Providers[index] = declared
	}
	copied.OfferRoleModels()
	self.entriesMutex.Lock()
	defer self.entriesMutex.Unlock()
	for index := range copied.Providers {
		if entry := self.providers[copied.Providers[index].Name]; entry != nil {
			entry.configuration.ModelEntries = copied.Providers[index].ModelEntries
		}
	}
}

type cachedModels struct {
	models    []ModelInformation
	expiresAt time.Time
}

// ProviderModel is one model, named the way the configuration names it.
type ProviderModel struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	Name          string `json:"name"` // "provider:model"
	ContextLength int    `json:"contextLength,omitempty"`
}

// Open builds the registry, or returns nil when the agent is disabled. A
// nil registry is the whole of "no model": nothing downstream is
// constructed, and no client exists that could dial anything.
func Open(configuration *config.Agent) (*Registry, error) {
	if configuration == nil || !configuration.Enabled {
		return nil, nil
	}
	registry := &Registry{
		configuration: *configuration,
		providers:     map[string]*providerEntry{},
		cache:         map[string]cachedModels{},
	}
	// The registry works on its own copy of the providers: offering the
	// models the roles name must not write into the caller's configuration.
	registry.configuration.Providers = make([]config.AgentProvider, len(configuration.Providers))
	for index, declared := range configuration.Providers {
		declared.ModelEntries = append([]config.AgentModelEntry(nil), declared.ModelEntries...)
		registry.configuration.Providers[index] = declared
	}
	registry.configuration.OfferRoleModels()
	for _, declared := range registry.configuration.Providers {
		if !declared.IsEnabled() {
			continue
		}
		// A provider that signs in takes a refresh token where the others
		// take a key, so which constructor is asked is the kind's business.
		// Both answer a Service: what the thing can actually do is asked of
		// it afterwards, by the caller that wants a conversation, a vector
		// or a decision.
		var service Service
		var err error
		switch declared.Kind {
		case config.AgentProviderKindCodex:
			service, err = NewSignedInProvider(declared.Kind, declared.BaseURL,
				declared.RefreshToken, declared.Account)
		default:
			service, err = NewProvider(declared.Kind, declared.BaseURL, declared.APIKey)
		}
		if err != nil {
			return nil, fmt.Errorf("llm: provider %q: %w", declared.Name, err)
		}
		registry.providers[declared.Name] = &providerEntry{configuration: declared, service: service}
	}
	if len(registry.providers) == 0 {
		return nil, fmt.Errorf("llm: the agent is enabled but no provider is")
	}
	return registry, nil
}

// signedInService is a provider that holds a refresh token rather than a key.
type signedInService interface {
	adoptRefreshToken(refreshToken string)
	onRotated(rotated func(refreshToken string))
	shareSignIn(provider string, store SignInStore)
	refreshToken() string
}

// ShareSignIns has every signed-in provider keep its sign-in with the other
// instances through a store, instead of handing rotated refresh tokens to
// KeepRefreshTokens: a refresh takes the provider's lock, looks at what
// another instance stored first, and stores what it gets before letting go.
func (self *Registry) ShareSignIns(store SignInStore) {
	for name, entry := range self.providers {
		if signer, isSignedIn := entry.service.(signedInService); isSignedIn {
			signer.shareSignIn(name, store)
		}
	}
}

// AdoptRefreshToken hands a signed-in provider a refresh token the
// configuration now holds: a new sign-in, or a rotation written back. The
// one it already holds changes nothing.
func (self *Registry) AdoptRefreshToken(provider, refreshToken string) {
	entry := self.providers[provider]
	if entry == nil {
		return
	}
	if signer, isSignedIn := entry.service.(signedInService); isSignedIn {
		signer.adoptRefreshToken(refreshToken)
	}
}

// KeepRefreshTokens has every signed-in provider hand a rotated refresh
// token to keep, by the provider's name, so that whoever holds the
// configuration can write it down. It is called on a goroutine of its own,
// with the newest token the provider holds by then: a rotation arrives in
// the middle of a refresh, which must not wait on a write.
func (self *Registry) KeepRefreshTokens(keep func(provider, refreshToken string)) {
	var serialized sync.Mutex
	for name, entry := range self.providers {
		signer, isSignedIn := entry.service.(signedInService)
		if !isSignedIn {
			continue
		}
		name := name
		signer.onRotated(func(string) {
			go func() {
				defer deferutil.Recover()
				serialized.Lock()
				defer serialized.Unlock()
				keep(name, signer.refreshToken())
			}()
		})
	}
}

// Configuration is what the registry was built from.
func (self *Registry) Configuration() *config.Agent {
	return &self.configuration
}

// Limits is the operator's limits.
func (self *Registry) Limits() config.AgentLimits {
	return self.configuration.Limits
}

// resolve turns "provider:model" into a client and a model name.
func (self *Registry) resolve(name string) (*providerEntry, string, error) {
	providerName, model := config.SplitModelName(name)
	if providerName == "" || model == "" {
		return nil, "", fmt.Errorf("llm: %q is not written provider:model", name)
	}
	entry := self.providers[providerName]
	if entry == nil {
		return nil, "", fmt.Errorf("llm: provider %q is not declared or not enabled", providerName)
	}
	if !self.offered(entry).Offers(model) {
		return nil, "", fmt.Errorf("llm: provider %q has no enabled model %q", providerName, model)
	}
	return entry, model, nil
}

// ForWork is the provider and model assigned to a kind of work.
func (self *Registry) ForWork(work config.AgentWork) (Provider, string, error) {
	name := self.configuration.Models.ForWork(work)
	if name == "" {
		return nil, "", fmt.Errorf("llm: no model is assigned to %s", work)
	}
	entry, model, err := self.resolve(name)
	if err != nil {
		return nil, "", err
	}
	return self.chatting(entry, model)
}

// ForModel is the provider behind an explicit "provider:model", for the
// one place a person's own choice is honoured.
func (self *Registry) ForModel(name string) (Provider, string, error) {
	entry, model, err := self.resolve(name)
	if err != nil {
		return nil, "", err
	}
	return self.chatting(entry, model)
}

// chatting is the entry as something that holds a conversation, or the
// reason it is not. A provider that only decides is the case: it is a
// mistake to have assigned it to work that writes, and the configuration
// check refuses it, so this is what is left if one ever gets past.
func (self *Registry) chatting(entry *providerEntry, model string) (Provider, string, error) {
	provider, ok := entry.service.(Provider)
	if !ok {
		return nil, "", fmt.Errorf("llm: provider %q decides between answers and does not write", entry.configuration.Name)
	}
	limited := &limitedProvider{Provider: provider, guard: self.guardOf(entry, model)}
	limited.guard.onPlanSpent = func() { self.recheckPlan(entry, limited) }
	return limited, model, nil
}

// EmbeddingSelection keeps the request and stored vector identity tied to the
// same registry snapshot. Model settings take effect when the registry restarts.
type EmbeddingSelection struct {
	Embedder   Embedder
	Model      string
	Name       string
	Dimensions int
}

// HasEmbedding reports whether the running registry has an embedding model.
func (self *Registry) HasEmbedding() bool {
	return self != nil && self.configuration.Models.Embedding != ""
}

// Embedding resolves the configured embedding model and vector space.
func (self *Registry) Embedding() (*EmbeddingSelection, error) {
	name := self.configuration.Models.Embedding
	if name == "" {
		return nil, fmt.Errorf("llm: no embedding model is configured")
	}
	entry, model, err := self.resolve(name)
	if err != nil {
		return nil, err
	}
	embedder, ok := entry.service.(Embedder)
	if !ok {
		return nil, fmt.Errorf("llm: provider %q cannot embed", entry.configuration.Name)
	}
	dimensions := self.configuration.Models.EmbeddingDimensions
	if dimensions > 0 {
		name += "@" + strconv.Itoa(dimensions)
	}
	return &EmbeddingSelection{Embedder: &limitedEmbedder{Embedder: embedder, guard: self.guardOf(entry, model)}, Model: model, Name: name, Dimensions: dimensions}, nil
}

// Deciding is the decider and model for a question whose answers are known
// in advance, or an error saying there is none.
//
// Beside Embedding, and for the same reason: it is a capability some
// providers have and most do not, so it is asked for by name rather than
// assumed of whatever is configured.
func (self *Registry) Deciding() (Decider, string, error) {
	name := self.configuration.Models.Decide
	if name == "" {
		return nil, "", fmt.Errorf("llm: no decision model is configured")
	}
	return self.DecidingFor(name)
}

// DecidingFor is the decider behind an explicit "provider:model", or an
// error when that provider cannot decide: for a setting that may name a
// decision model or a chat model, such as the categorize model, and asks
// which.
func (self *Registry) DecidingFor(name string) (Decider, string, error) {
	entry, model, err := self.resolve(name)
	if err != nil {
		return nil, "", err
	}
	decider, ok := entry.service.(Decider)
	if !ok {
		return nil, "", fmt.Errorf("llm: provider %q cannot decide", entry.configuration.Name)
	}
	// A decider asks one model per request, and the one it asks is the one
	// configured here rather than whatever it would name by itself.
	if bound, ok := decider.(interface{ forModel(string) Decider }); ok {
		decider = bound.forModel(model)
	}
	return &limitedDecider{Decider: decider, guard: self.guardOf(entry, model)}, model, nil
}

// Pricing is what a provider charges, for the usage view.
func (self *Registry) Pricing(provider string) config.AgentPricing {
	if entry := self.providers[provider]; entry != nil {
		return entry.configuration.Pricing
	}
	return config.AgentPricing{}
}

// ListModels is the models of every enabled provider: its entries that are
// switched on, named provider:model, each with the window the entry gives it
// or else the provider's own figure. A provider that cannot be reached still
// lists its entries, without the figure it would have reported; the settings
// page has Test for the specific answer.
func (self *Registry) ListModels(ctx context.Context) []ProviderModel {
	var models []ProviderModel
	for name, entry := range self.providers {
		var reported []ProviderModel
		if listed, err := self.listProvider(ctx, name, entry, false); err != nil {
			log.Warningf("cannot list the models of provider %q: %s", name, err)
		} else {
			reported = listed
		}
		provider := self.offered(entry)
		for index := range provider.ModelEntries {
			modelEntry := &provider.ModelEntries[index]
			if !modelEntry.IsEnabled() {
				continue
			}
			models = append(models, ProviderModel{
				Provider:      name,
				Model:         modelEntry.Model,
				Name:          name + ":" + modelEntry.Model,
				ContextLength: contextLengthOf(modelEntry, reported),
			})
		}
	}
	sort.Slice(models, func(left, right int) bool { return models[left].Name < models[right].Name })
	return models
}

// contextLengthOf is the window of an entry: its own figure when it has one,
// else what the provider reported, else zero.
func contextLengthOf(entry *config.AgentModelEntry, reported []ProviderModel) int {
	if entry.ContextWindow > 0 {
		return entry.ContextWindow
	}
	for _, candidate := range reported {
		if candidate.Model == entry.Model {
			return candidate.ContextLength
		}
	}
	return 0
}

// ContextLength is the window of a "provider:model": the one its entry
// names, else the provider's figure from its cached model list, or zero when
// the provider does not say or cannot be reached.
func (self *Registry) ContextLength(ctx context.Context, name string) int {
	providerName, model := config.SplitModelName(name)
	entry := self.providers[providerName]
	if entry == nil {
		return 0
	}
	if modelEntry := self.offered(entry).ModelEntryFor(model); modelEntry != nil && modelEntry.ContextWindow > 0 {
		return modelEntry.ContextWindow
	}
	listed, err := self.listProvider(ctx, providerName, entry, false)
	if err != nil {
		return 0
	}
	for _, candidate := range listed {
		if candidate.Model == model {
			return candidate.ContextLength
		}
	}
	return 0
}

// ReportedContextLengths is the window each model of a provider is listed
// with, by id, from the last model list kept whether or not it has expired.
// It never asks the provider: it is for a page that must not wait on one. A
// provider that has not been asked since the server started has none, and a
// model the provider gave no window has 0.
func (self *Registry) ReportedContextLengths(providerName string) map[string]int {
	lengths := map[string]int{}
	if self == nil {
		return lengths
	}
	self.cacheMutex.Lock()
	defer self.cacheMutex.Unlock()
	for _, model := range self.cache[providerName].models {
		lengths[model.ID] = model.ContextLength
	}
	return lengths
}

// TestProvider asks one provider for its models now, ignoring the cache,
// which is what the settings page's Test button does.
func (self *Registry) TestProvider(ctx context.Context, name string) ([]ProviderModel, error) {
	entry := self.providers[name]
	if entry == nil {
		return nil, fmt.Errorf("llm: provider %q is not declared or not enabled", name)
	}
	return self.listProvider(ctx, name, entry, true)
}

func (self *Registry) listProvider(ctx context.Context, name string, entry *providerEntry, fresh bool) ([]ProviderModel, error) {
	cached, ok := self.cachedList(name)
	var listed []ModelInformation
	if ok && !fresh && time.Now().Before(cached.expiresAt) {
		listed = cached.models
	} else {
		var err error
		listed, err = entry.service.ListModels(ctx)
		if err != nil {
			return nil, err
		}
		self.keepList(name, listed)
	}
	return NameModels(name, listed), nil
}

func (self *Registry) cachedList(name string) (cachedModels, bool) {
	self.cacheMutex.Lock()
	defer self.cacheMutex.Unlock()
	cached, ok := self.cache[name]
	return cached, ok
}

func (self *Registry) keepList(name string, listed []ModelInformation) {
	self.cacheMutex.Lock()
	defer self.cacheMutex.Unlock()
	self.cache[name] = cachedModels{models: listed, expiresAt: time.Now().Add(modelsCacheLifetime)}
}

// NameModels names each model a provider lists the way the configuration
// does. It is the provider's whole list: which of them are offered is the
// provider's entries, not this.
func NameModels(provider string, listed []ModelInformation) []ProviderModel {
	models := make([]ProviderModel, 0, len(listed))
	for _, model := range listed {
		models = append(models, ProviderModel{
			Provider:      provider,
			Model:         model.ID,
			Name:          provider + ":" + model.ID,
			ContextLength: model.ContextLength,
		})
	}
	return models
}
