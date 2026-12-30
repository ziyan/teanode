package llm

import (
	"slices"
	"strings"
)

// Role is who a message is from.
type Role string

// The roles. Every provider has these four, under one name or another.
const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ChatMessage is one message in a conversation with a model.
//
// Content is text. Parts, when set, carry text and images together and
// take precedence over Content. An assistant message may carry ToolCalls;
// a tool message answers one of them, named by ToolCallID, and carries the
// tool's name for the providers that want it back.
type ChatMessage struct {
	Role       Role
	Content    string
	Parts      []ContentPart
	ToolCalls  []ToolCall
	ToolCallID string
	Name       string

	// CacheBreakpoint asks a provider that caches a stable prefix to cache
	// everything up to and including this message. Ignored by the ones
	// that cannot.
	CacheBreakpoint bool

	// SourceID is the stored message this one was loaded from, when it
	// was: what a compaction records to say where the verbatim transcript
	// resumes. Never sent to a provider.
	SourceID string

	// IsFromPrivateTurn says the stored message belongs to a turn in which a
	// private tool was called, judged over the whole stored conversation when
	// it was loaded. A history that starts after a compaction may begin in the
	// middle of such a turn, where the call that makes it private is no longer
	// in the history. Never sent to a provider.
	IsFromPrivateTurn bool
}

// ContentPart is one piece of a multimodal message.
type ContentPart struct {
	Type string // "text" or "image"
	Text string

	// For an image: the media type and the bytes.
	MediaType string
	Data      []byte
}

// prepareForWire drops blank text on a copy of a message. A tool call and
// its answer must both survive even when neither has words.
func (self *ChatMessage) prepareForWire() bool {
	if len(self.Parts) > 0 {
		self.Content = ""
		isBlank := func(part ContentPart) bool { return part.Type != "image" && strings.TrimSpace(part.Text) == "" }
		if slices.ContainsFunc(self.Parts, isBlank) {
			self.Parts = slices.DeleteFunc(slices.Clone(self.Parts), isBlank)
		}
	} else if strings.TrimSpace(self.Content) == "" {
		self.Content = ""
	}
	if self.Role == RoleSystem {
		return self.Text() != ""
	}
	return self.Content != "" || len(self.Parts) > 0 || len(self.ToolCalls) > 0 || self.Role == RoleTool
}

// Text is the message's text: Content, or the text parts joined.
func (self *ChatMessage) Text() string {
	if len(self.Parts) == 0 {
		return self.Content
	}
	text := ""
	for _, part := range self.Parts {
		if part.Type == "text" {
			text += part.Text
		}
	}
	return text
}

// ToolDefinition describes a tool the model may call. Parameters is a JSON
// schema object.
type ToolDefinition struct {
	Name        string
	Description string
	Parameters  map[string]any
}

// ToolCall is the model asking for a tool to be run. Arguments is the JSON
// the model wrote, as it wrote it; the caller repairs and parses it.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// ChatRequest is one call to a model.
type ChatRequest struct {
	Model    string
	Messages []ChatMessage
	Tools    []ToolDefinition

	// MaxTokens bounds the answer. Zero lets the provider choose, and where
	// the provider requires a value (Anthropic's max_tokens) it is the most the
	// model may write.
	MaxTokens   int
	Temperature *float64

	// JSONObject asks for the answer as one JSON object, where the provider
	// supports asking. The prompt must still say so; this only removes the
	// fences.
	JSONObject bool

	// ToolChoice is "none" to keep the tools in the prompt but refuse a
	// call this round, for the round that has to end in words; empty
	// leaves the choice to the model.
	ToolChoice string

	// ReasoningEffort is how hard a model that reasons should think before
	// it answers: "low", "medium" or "high". Empty is the provider's own
	// default, which for OpenAI's newer models with tools is no reasoning
	// at all. Only providers that can take it with tools read it; the rest
	// leave it out.
	ReasoningEffort string

	// CacheKey names requests that share a beginning -- the rounds of one
	// conversation -- so a provider that routes by it serves them from the
	// same cache. Empty leaves the routing to the provider.
	CacheKey string
}

// Reasoning efforts a request may ask for.
const (
	EffortLow    = "low"
	EffortMedium = "medium"
	EffortHigh   = "high"
)

// ChatResponse is what the model answered.
type ChatResponse struct {
	ID           string
	Model        string
	Message      ChatMessage
	FinishReason string // "stop", "tool_calls", "length", or the provider's own word
	Usage        Usage
}

// Usage is what a call cost, in tokens. Cache counts are what the provider
// reported reading from and writing to its prompt cache, and are already
// included in or excluded from PromptTokens the way that provider counts
// them; Total adds them all. AudioInputTokens are input tokens that were
// audio, counted apart from PromptTokens (which then holds only the text
// input) because a transcription model bills them at another price.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CacheWriteTokens int

	AudioInputTokens int
}

// Add sums two usages.
func (self Usage) Add(other Usage) Usage {
	return Usage{
		PromptTokens:     self.PromptTokens + other.PromptTokens,
		CompletionTokens: self.CompletionTokens + other.CompletionTokens,
		CacheReadTokens:  self.CacheReadTokens + other.CacheReadTokens,
		CacheWriteTokens: self.CacheWriteTokens + other.CacheWriteTokens,
		AudioInputTokens: self.AudioInputTokens + other.AudioInputTokens,
	}
}

// Total is every token the call touched.
func (self Usage) Total() int {
	return self.PromptTokens + self.CompletionTokens + self.CacheReadTokens + self.CacheWriteTokens + self.AudioInputTokens
}

// StreamEventKind is what a streamed event carries.
type StreamEventKind string

// The kinds of streamed event: a piece of text, a whole tool call once it
// is complete, the final response with usage, or an error that ends the
// stream.
const (
	StreamText     StreamEventKind = "text"
	StreamToolCall StreamEventKind = "tool_call"
	StreamDone     StreamEventKind = "done"
	StreamError    StreamEventKind = "error"
)

// StreamEvent is one event from ChatStream. The channel closes after Done
// or Error.
type StreamEvent struct {
	Kind     StreamEventKind
	Text     string
	ToolCall *ToolCall
	Response *ChatResponse
	Err      error
}

// ModelInformation is one model a provider offers.
type ModelInformation struct {
	ID              string
	ContextLength   int   // 0 when the provider does not say
	MaxOutputTokens int   // the most the model writes in one answer, 0 when the provider does not say
	Created         int64 // unix seconds, 0 when unknown
}
