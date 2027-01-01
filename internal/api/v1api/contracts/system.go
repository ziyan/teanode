package contracts

type ServiceCapabilities struct {
	IsMailRoutingEnabled bool `json:"isMailRoutingEnabled"`
	IsMailboxEnabled     bool `json:"isMailboxEnabled"`
	IsCalendarEnabled    bool `json:"isCalendarEnabled"`
	IsRemindersEnabled   bool `json:"isRemindersEnabled"`
	IsContactsEnabled    bool `json:"isContactsEnabled"`
	IsPhotosEnabled      bool `json:"isPhotosEnabled"`
	// IsPhotosChosen is true when an operator turned Photos on in setup, and
	// false when it is on only because nothing was chosen (the default, which
	// every new server has). Only a chosen Photos says the server was set up
	// for it.
	IsPhotosChosen           bool `json:"isPhotosChosen"`
	IsAssistantEnabled       bool `json:"isAssistantEnabled"`
	HasPendingServiceRestart bool `json:"hasPendingServiceRestart"`
	HasCompletedSetup        bool `json:"hasCompletedSetup"`
	// HasModelProvider says a provider and a default model are configured,
	// which is what the assistant needs before it can be started.
	HasModelProvider bool `json:"hasModelProvider"`
}

// AgentModelEntry is one model a provider offers. It is what the provider
// settings list, and what SaveAgentModelEntry takes.
type AgentModelEntry struct {
	// Model is the id the service knows it by, and what a role stores
	// after the provider's name and a colon.
	Model string `json:"model"`

	// Name is what people read; empty reads as the id.
	Name string `json:"name" graphapi:"nullable"`

	// ContextWindow corrects the window the provider reports, in tokens;
	// zero takes the provider's figure.
	ContextWindow int `json:"contextWindow" graphapi:"nullable"`

	// ReportedContextWindow is the provider's own figure, 0 when it has
	// not said. Read only.
	ReportedContextWindow int `json:"reportedContextWindow" graphapi:"outputonly"`

	// Pricing is what it costs per million tokens. Null means the entry has
	// none of its own and takes the provider's prices; a value, even all
	// zeros, is the model's own price (all zeros is free).
	Pricing *AgentPricing `json:"pricing" graphapi:"nullable"`

	// IsEnabled keeps the entry while switching it off.
	IsEnabled *bool `json:"isEnabled" graphapi:"nullable"`

	// UsedFor is the roles that point at the model: default, quick,
	// embedding, and so on. Read only.
	UsedFor []string `json:"usedFor" graphapi:"outputonly"`
}

// AgentPricing is what a model costs per million tokens; a zero is unknown.
type AgentPricing struct {
	Input      float64 `json:"input" graphapi:"nullable"`
	Output     float64 `json:"output" graphapi:"nullable"`
	CacheRead  float64 `json:"cacheRead" graphapi:"nullable"`
	CacheWrite float64 `json:"cacheWrite" graphapi:"nullable"`
	AudioInput float64 `json:"audioInput" graphapi:"nullable"`
}
