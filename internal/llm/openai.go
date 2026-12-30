package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/ziyan/teanode/internal/util/deferutil"
)

// openAi speaks the chat completion API. It is what OpenAI serves and what
// Ollama, vLLM, llama.cpp, OpenRouter, xAI and Mistral serve too, which is
// why an operator running a local model configures a provider of this
// kind and points it at their own base URL.
type openAi struct {
	baseUrl string
	apiKey  string
	client  *http.Client

	// speaksResponses is whether the service has the Responses endpoint,
	// which is OpenAI's own: a compatible server has chat completions only.
	speaksResponses bool

	mutex       sync.Mutex
	noReasoning map[string]bool
	// mustReason is the models that refuse function tools while they reason
	// on chat completions and refuse an effort of "none" too, so a turn with
	// tools goes to the Responses endpoint, asking for low.
	mustReason map[string]bool
	// systemFirst is the models whose chat template takes one system
	// message and only at the front: llama.cpp with a Qwen template
	// answers 500 to a second one, and the loop sends what is true now
	// as a second one after the history so the first can be cached.
	systemFirst map[string]bool
}

// OpenAIDefaultBaseURL is the API root of an openai provider that names none.
const OpenAIDefaultBaseURL = "https://api.openai.com/v1"

func newOpenAi(baseUrl, apiKey string, client *http.Client) *openAi {
	if baseUrl == "" {
		baseUrl = OpenAIDefaultBaseURL
	}
	made := &openAi{baseUrl: strings.TrimRight(baseUrl, "/"), apiKey: apiKey, client: client}
	made.speaksResponses = made.official()
	return made
}

func (self *openAi) Kind() string { return "openai" }

func (self *openAi) headers() map[string]string {
	headers := map[string]string{}
	if self.apiKey != "" {
		headers["Authorization"] = "Bearer " + self.apiKey
	}
	return headers
}

// official says whether this is OpenAI itself rather than a compatible
// server. The two differ in one request field: OpenAI's newer models
// reject max_tokens and want max_completion_tokens, and older compatible
// servers know only max_tokens.
func (self *openAi) official() bool {
	return strings.HasPrefix(self.baseUrl, "https://api.openai.com")
}

type openAiMessage struct {
	Role       string           `json:"role"`
	Content    any              `json:"content"`
	ToolCalls  []openAiToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	Name       string           `json:"name,omitempty"`
}

type openAiToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type openAiRequest struct {
	Model               string          `json:"model"`
	Messages            []openAiMessage `json:"messages"`
	Tools               []any           `json:"tools,omitempty"`
	ToolChoice          string          `json:"tool_choice,omitempty"`
	MaxTokens           int             `json:"max_tokens,omitempty"`
	MaxCompletionTokens int             `json:"max_completion_tokens,omitempty"`
	Temperature         *float64        `json:"temperature,omitempty"`
	ResponseFormat      any             `json:"response_format,omitempty"`
	Stream              bool            `json:"stream,omitempty"`
	StreamOptions       any             `json:"stream_options,omitempty"`

	// ReasoningEffort is sent as "none" to a model that refuses function
	// tools while it reasons on this endpoint; see reasoningRefused.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

// reasoningRefused says whether an error is the newer models' refusal to
// take function tools with their default reasoning on chat completions:
// "Function tools with reasoning_effort are not supported ... set
// reasoning_effort to 'none'". The call is repeated with exactly that,
// and the model is remembered so the next call does not pay twice.
func reasoningRefused(err error) bool {
	return err != nil && strings.Contains(err.Error(), "reasoning_effort") // error-text-audit: compares provider refusal words
}

// noReasoningRefused says whether an error is a model refusing an effort of
// "none": "'reasoning_effort' does not support 'none' with this model".
func noReasoningRefused(err error) bool {
	return err != nil && strings.Contains(err.Error(), "does not support 'none'") // error-text-audit: compares provider refusal words
}

func (self *openAi) refusesReasoning(model string) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.noReasoning[model]
}

// systemRefused says the template refused a system message anywhere but
// first. The words are llama.cpp's, raised from the Qwen template.
func systemRefused(err error) bool {
	return err != nil && strings.Contains(err.Error(), "System message must be at the beginning") // error-text-audit: compares provider refusal words
}

func (self *openAi) wantsSystemFirst(model string) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.systemFirst[model]
}

func (self *openAi) rememberSystemFirst(model string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.systemFirst == nil {
		self.systemFirst = map[string]bool{}
	}
	self.systemFirst[model] = true
}

// systemsMerged is the request with every system message folded into the
// first, in order, for a template that takes one. The later ones lose
// their place after the history, which is where they were put so the
// first could be cached; a template that refuses them cached nothing
// anyway.
func systemsMerged(request *ChatRequest) *ChatRequest {
	merged := *request
	var system []string
	kept := make([]ChatMessage, 0, len(request.Messages))
	for _, message := range request.Messages {
		if message.Role == RoleSystem {
			system = append(system, message.Content)
			continue
		}
		kept = append(kept, message)
	}
	if len(system) <= 1 {
		return request
	}
	merged.Messages = append([]ChatMessage{{Role: RoleSystem, Content: strings.Join(system, "\n\n"), CacheBreakpoint: true}}, kept...)
	return &merged
}

func (self *openAi) rememberMustReason(model string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.mustReason == nil {
		self.mustReason = map[string]bool{}
	}
	self.mustReason[model] = true
}

func (self *openAi) isMustReason(model string) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.mustReason[model]
}

func (self *openAi) rememberRefusal(model string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.noReasoning == nil {
		self.noReasoning = map[string]bool{}
	}
	self.noReasoning[model] = true
}

func (self *openAi) encode(request *ChatRequest, stream bool) *openAiRequest {
	body := &openAiRequest{Model: request.Model, Temperature: request.Temperature, ToolChoice: request.ToolChoice}
	for _, message := range request.Messages {
		if !message.prepareForWire() {
			continue
		}
		encoded := openAiMessage{Role: string(message.Role), ToolCallID: message.ToolCallID, Name: message.Name}
		if len(message.Parts) > 0 {
			var parts []any
			for _, part := range message.Parts {
				switch part.Type {
				case "image":
					parts = append(parts, map[string]any{
						"type": "image_url",
						"image_url": map[string]any{
							"url": "data:" + part.MediaType + ";base64," + base64.StdEncoding.EncodeToString(part.Data),
						},
					})
				default:
					parts = append(parts, map[string]any{"type": "text", "text": part.Text})
				}
			}
			encoded.Content = parts
		} else {
			encoded.Content = message.Content
		}
		for _, call := range message.ToolCalls {
			var toolCall openAiToolCall
			toolCall.ID = call.ID
			toolCall.Type = "function"
			toolCall.Function.Name = call.Name
			toolCall.Function.Arguments = call.Arguments
			encoded.ToolCalls = append(encoded.ToolCalls, toolCall)
		}
		// An assistant message that only calls tools has no content; the
		// API wants null rather than an empty string there.
		if message.Role == RoleAssistant && message.Content == "" && len(message.Parts) == 0 && len(message.ToolCalls) > 0 {
			encoded.Content = nil
		}
		body.Messages = append(body.Messages, encoded)
	}
	for _, tool := range request.Tools {
		parameters := tool.Parameters
		if parameters == nil {
			parameters = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		body.Tools = append(body.Tools, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        tool.Name,
				"description": tool.Description,
				"parameters":  parameters,
			},
		})
	}
	if request.MaxTokens > 0 {
		if self.official() {
			body.MaxCompletionTokens = request.MaxTokens
		} else {
			body.MaxTokens = request.MaxTokens
		}
	}
	if request.JSONObject {
		body.ResponseFormat = map[string]any{"type": "json_object"}
	}
	if stream {
		body.Stream = true
		body.StreamOptions = map[string]any{"include_usage": true}
	}
	return body
}

type openAiUsage struct {
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	PromptTokensDetails *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

func (self *openAiUsage) usage() Usage {
	usage := Usage{PromptTokens: self.PromptTokens, CompletionTokens: self.CompletionTokens}
	if self.PromptTokensDetails != nil {
		// OpenAI counts cached tokens inside prompt_tokens; keep the
		// prompt count as the total and report the cached part beside it.
		usage.CacheReadTokens = self.PromptTokensDetails.CachedTokens
		usage.PromptTokens -= self.PromptTokensDetails.CachedTokens
	}
	return usage
}

type openAiResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Message      openAiMessage `json:"message"`
		FinishReason string        `json:"finish_reason"`
	} `json:"choices"`
	Usage *openAiUsage `json:"usage"`
}

func (self *openAi) Chat(ctx context.Context, request *ChatRequest) (*ChatResponse, error) {
	if self.reasonsThroughResponses(request) {
		events, err := self.responses(ctx, request)
		if err != nil {
			return nil, err
		}
		for event := range events {
			switch event.Kind {
			case StreamError:
				return nil, event.Err
			case StreamDone:
				return event.Response, nil
			}
		}
		return nil, errors.New("llm: the model answered nothing")
	}
	var response openAiResponse
	if self.wantsSystemFirst(request.Model) {
		request = systemsMerged(request)
	}
	body := self.encode(request, false)
	if len(body.Tools) > 0 && self.refusesReasoning(request.Model) {
		body.ReasoningEffort = "none"
	}
	err := doJson(ctx, self.client, http.MethodPost, self.baseUrl+"/chat/completions", self.headers(), body, &response)
	if err != nil && len(body.Tools) > 0 && body.ReasoningEffort == "" && reasoningRefused(err) {
		self.rememberRefusal(request.Model)
		body.ReasoningEffort = "none"
		err = doJson(ctx, self.client, http.MethodPost, self.baseUrl+"/chat/completions", self.headers(), body, &response)
	}
	if len(body.Tools) > 0 && self.speaksResponses && noReasoningRefused(err) {
		self.rememberMustReason(request.Model)
		return self.Chat(ctx, request)
	}
	if err != nil && systemRefused(err) {
		self.rememberSystemFirst(request.Model)
		body = self.encode(systemsMerged(request), false)
		if len(body.Tools) > 0 && self.refusesReasoning(request.Model) {
			body.ReasoningEffort = "none"
		}
		err = doJson(ctx, self.client, http.MethodPost, self.baseUrl+"/chat/completions", self.headers(), body, &response)
	}
	if err != nil {
		return nil, err
	}
	if len(response.Choices) == 0 {
		return nil, fmt.Errorf("llm: the provider answered with no choices")
	}
	choice := response.Choices[0]
	result := &ChatResponse{ID: response.ID, Model: response.Model, FinishReason: normalizeFinish(choice.FinishReason)}
	result.Message.Role = RoleAssistant
	if text, ok := choice.Message.Content.(string); ok {
		result.Message.Content = text
	}
	for _, call := range choice.Message.ToolCalls {
		result.Message.ToolCalls = append(result.Message.ToolCalls, ToolCall{ID: call.ID, Name: call.Function.Name, Arguments: call.Function.Arguments})
	}
	// A call the server did not parse is read from the words.
	if len(result.Message.ToolCalls) == 0 && len(request.Tools) > 0 {
		if textual, rest := TextualToolCalls(result.Message.Content); len(textual) > 0 {
			result.Message.Content = rest
			result.Message.ToolCalls = textual
		}
	}
	if len(result.Message.ToolCalls) > 0 && result.FinishReason != "length" {
		result.FinishReason = "tool_calls"
	}
	if response.Usage != nil {
		result.Usage = response.Usage.usage()
	}
	return result, nil
}

func normalizeFinish(reason string) string {
	switch reason {
	case "", "stop", "end_turn":
		return "stop"
	case "length", "max_tokens":
		return "length"
	case "tool_calls", "function_call", "tool_use":
		return "tool_calls"
	}
	return reason
}

type openAiChunk struct {
	// Error is what a gateway sends inside a 200 stream when the model
	// fails midway: no choices, and a stream that must not end as "stop".
	Error *struct {
		Message         string          `json:"message"`
		Type            string          `json:"type"`
		Code            streamErrorCode `json:"code"`
		ResetsAt        int64           `json:"resets_at"`
		ResetsInSeconds int64           `json:"resets_in_seconds"`
	} `json:"error"`
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *openAiUsage `json:"usage"`
}

func (self *openAi) ChatStream(ctx context.Context, request *ChatRequest) (<-chan StreamEvent, error) {
	if self.reasonsThroughResponses(request) {
		return self.responses(ctx, request)
	}
	if self.wantsSystemFirst(request.Model) {
		request = systemsMerged(request)
	}
	encoded := self.encode(request, true)
	if len(encoded.Tools) > 0 && self.refusesReasoning(request.Model) {
		encoded.ReasoningEffort = "none"
	}
	body, err := openStream(ctx, self.client, self.baseUrl+"/chat/completions", self.headers(), encoded)
	if err != nil && len(encoded.Tools) > 0 && encoded.ReasoningEffort == "" && reasoningRefused(err) {
		self.rememberRefusal(request.Model)
		encoded.ReasoningEffort = "none"
		body, err = openStream(ctx, self.client, self.baseUrl+"/chat/completions", self.headers(), encoded)
	}
	if len(encoded.Tools) > 0 && self.speaksResponses && noReasoningRefused(err) {
		self.rememberMustReason(request.Model)
		return self.ChatStream(ctx, request)
	}
	if err != nil && systemRefused(err) {
		self.rememberSystemFirst(request.Model)
		encoded = self.encode(systemsMerged(request), true)
		if len(encoded.Tools) > 0 && self.refusesReasoning(request.Model) {
			encoded.ReasoningEffort = "none"
		}
		body, err = openStream(ctx, self.client, self.baseUrl+"/chat/completions", self.headers(), encoded)
	}
	if err != nil {
		return nil, err
	}
	events := make(chan StreamEvent, 16)
	go func() {
		defer deferutil.Recover()
		defer close(events)
		defer func() { _ = body.Close() }()
		response := &ChatResponse{FinishReason: "stop"}
		response.Message.Role = RoleAssistant
		var text strings.Builder
		calls := map[int]*ToolCall{}
		var failed error
		err := eventStream(body, func(data string) bool {
			if data == "[DONE]" {
				return false
			}
			var chunk openAiChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				log.Debugf("skipping a chunk that is not JSON: %s", err)
				return true
			}
			if chunk.Error != nil {
				failed = fmt.Errorf("llm: the provider answered mid-stream: %s", chunk.Error.Message)
				// An allowance spent keeps its type, code and reset time,
				// so that it is held back as an HTTP 429 is.
				if limit := streamLimitError(chunk.Error.Message, chunk.Error.Type, chunk.Error.Code, chunk.Error.ResetsAt, chunk.Error.ResetsInSeconds); limit != nil {
					failed = limit
				}
				return false
			}
			if chunk.ID != "" {
				response.ID = chunk.ID
			}
			if chunk.Model != "" {
				response.Model = chunk.Model
			}
			if chunk.Usage != nil {
				response.Usage = chunk.Usage.usage()
			}
			for _, choice := range chunk.Choices {
				if choice.Delta.Content != "" {
					text.WriteString(choice.Delta.Content)
					select {
					case events <- StreamEvent{Kind: StreamText, Text: choice.Delta.Content}:
					case <-ctx.Done():
						failed = ctx.Err()
						return false
					}
				}
				for _, delta := range choice.Delta.ToolCalls {
					call := calls[delta.Index]
					if call == nil {
						call = &ToolCall{}
						calls[delta.Index] = call
					}
					if delta.ID != "" {
						call.ID = delta.ID
					}
					if delta.Function.Name != "" {
						call.Name += delta.Function.Name
					}
					call.Arguments += delta.Function.Arguments
				}
				if choice.FinishReason != "" {
					response.FinishReason = normalizeFinish(choice.FinishReason)
				}
			}
			return true
		})
		if err == nil && failed != nil {
			// A cut stream is not a finished answer: cancelled, or failed
			// midway, it is reported as such rather than kept as complete.
			err = failed
		}
		if err != nil {
			events <- StreamEvent{Kind: StreamError, Err: fmt.Errorf("llm: reading the stream: %w", err)}
			return
		}
		response.Message.Content = text.String()
		// A call the server did not parse is read from the words.
		if len(calls) == 0 && len(request.Tools) > 0 {
			if textual, rest := TextualToolCalls(response.Message.Content); len(textual) > 0 {
				response.Message.Content = rest
				for index := range textual {
					calls[index] = &textual[index]
				}
			}
		}
		indexes := make([]int, 0, len(calls))
		for index := range calls {
			indexes = append(indexes, index)
		}
		sort.Ints(indexes)
		for _, index := range indexes {
			call := *calls[index]
			if call.ID == "" {
				call.ID = fmt.Sprintf("call_%d", index)
			}
			response.Message.ToolCalls = append(response.Message.ToolCalls, call)
			select {
			case events <- StreamEvent{Kind: StreamToolCall, ToolCall: &call}:
			case <-ctx.Done():
				return
			}
		}
		if len(response.Message.ToolCalls) > 0 && response.FinishReason != "length" {
			response.FinishReason = "tool_calls"
		}
		events <- StreamEvent{Kind: StreamDone, Response: response}
	}()
	return events, nil
}

func (self *openAi) ListModels(ctx context.Context) ([]ModelInformation, error) {
	var response struct {
		Data []struct {
			ID      string `json:"id"`
			Created int64  `json:"created"`
			// Some compatible servers report a context length under one
			// of these names; OpenAI reports none.
			ContextLength int `json:"context_length"`
			ContextWindow int `json:"context_window"`
		} `json:"data"`
	}
	if err := doJson(ctx, self.client, http.MethodGet, self.baseUrl+"/models", self.headers(), nil, &response); err != nil {
		return nil, err
	}
	models := make([]ModelInformation, 0, len(response.Data))
	for _, model := range response.Data {
		length := model.ContextLength
		if length == 0 {
			length = model.ContextWindow
		}
		models = append(models, ModelInformation{ID: model.ID, Created: model.Created, ContextLength: length})
	}
	sort.Slice(models, func(left, right int) bool { return models[left].ID < models[right].ID })
	return models, nil
}

func (self *openAi) Embed(ctx context.Context, request EmbedRequest) ([][]float32, Usage, error) {
	var response struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage *openAiUsage `json:"usage"`
	}
	body := map[string]any{"model": request.Model, "input": request.Inputs}
	if request.Dimensions > 0 {
		body["dimensions"] = request.Dimensions
	}
	if err := doJson(ctx, self.client, http.MethodPost, self.baseUrl+"/embeddings", self.headers(), body, &response); err != nil {
		return nil, Usage{}, err
	}
	vectors := make([][]float32, len(request.Inputs))
	for _, item := range response.Data {
		if item.Index >= 0 && item.Index < len(vectors) {
			vectors[item.Index] = item.Embedding
		}
	}
	usage := Usage{}
	if response.Usage != nil {
		usage = response.Usage.usage()
	}
	return vectors, usage, nil
}

// reasonsThroughResponses says whether a request goes to the Responses
// endpoint rather than chat completions: one that asks for reasoning, to
// OpenAI itself. Chat completions refuses function tools while a newer
// model reasons, so every turn with tools went out with reasoning "none",
// and the agent answered from the first thing a search turned up. The
// Responses endpoint takes both. A model that refuses "none" as well goes
// there with tools even when no reasoning was asked for.
func (self *openAi) reasonsThroughResponses(request *ChatRequest) bool {
	if !self.speaksResponses {
		return false
	}
	return request.ReasoningEffort != "" || (len(request.Tools) > 0 && self.isMustReason(request.Model))
}

// responses sends a request to the Responses endpoint, in the same shape
// the ChatGPT sign-in speaks, and reads the answer as it streams.
func (self *openAi) responses(ctx context.Context, request *ChatRequest) (<-chan StreamEvent, error) {
	if request.ReasoningEffort == "" {
		// Here only for a model that will not take tools without reasoning:
		// the least it takes, as close as it allows to the none asked for.
		lowest := *request
		lowest.ReasoningEffort = EffortLow
		request = &lowest
	}
	wire := &codex{doesTakeOutputLimit: true}
	body, err := wire.encode(request)
	if err != nil {
		return nil, err
	}
	post, err := http.NewRequestWithContext(ctx, http.MethodPost, self.baseUrl+"/responses", strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("llm: %w", err)
	}
	for key, value := range self.headers() {
		post.Header.Set(key, value)
	}
	post.Header.Set("Content-Type", "application/json")
	post.Header.Set("Accept", "text/event-stream")
	answer, err := guardedDo(self.client, post, streamIdleTimeout, 0)
	if err != nil {
		return nil, fmt.Errorf("llm: %w", err)
	}
	if answer.StatusCode/100 != 2 {
		defer func() { _ = answer.Body.Close() }()
		return nil, wire.refused(answer)
	}
	events := make(chan StreamEvent, 16)
	go func() {
		defer deferutil.Recover()
		defer close(events)
		defer func() { _ = answer.Body.Close() }()
		wire.read(answer, request.Model, events)
	}()
	return events, nil
}
