package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/config"
)

// A fake OpenAI-compatible server: records the last request body and
// answers with fixed shapes, so the client's encoding and decoding are both
// checked without the network.
func fakeModelProviderServer(t *testing.T, requests *[]map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer key-1" {
			writer.WriteHeader(401)
			_, _ = writer.Write([]byte(`{"error":{"message":"bad key"}}`))
			return
		}
		switch request.URL.Path {
		case "/v1/models":
			_, _ = writer.Write([]byte(`{"data":[{"id":"zeta","created":2},{"id":"alpha","created":1}]}`))
		case "/v1/embeddings":
			var body map[string]any
			_ = json.NewDecoder(request.Body).Decode(&body)
			*requests = append(*requests, body)
			_, _ = writer.Write([]byte(`{"data":[{"index":1,"embedding":[0.5,0.5]},{"index":0,"embedding":[1,0]}],"usage":{"prompt_tokens":7}}`))
		case "/v1/chat/completions":
			var body map[string]any
			_ = json.NewDecoder(request.Body).Decode(&body)
			*requests = append(*requests, body)
			if stream, _ := body["stream"].(bool); stream {
				writer.Header().Set("Content-Type", "text/event-stream")
				for _, line := range []string{
					`{"id":"s1","model":"m","choices":[{"delta":{"content":"Hel"}}]}`,
					`{"id":"s1","choices":[{"delta":{"content":"lo"}}]}`,
					`{"id":"s1","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_a","function":{"name":"mail_search","arguments":"{\"que"}}]}}]}`,
					`{"id":"s1","choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"ry\":\"x\"}"}}]},"finish_reason":"tool_calls"}]}`,
					`{"id":"s1","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":3}}`,
				} {
					_, _ = writer.Write([]byte("data: " + line + "\n\n"))
				}
				_, _ = writer.Write([]byte("data: [DONE]\n\n"))
				return
			}
			if _, hasTools := body["tools"]; hasTools {
				_, _ = writer.Write([]byte(`{"id":"c1","model":"m","choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"mail_search","arguments":"{\"query\":\"plumber\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":20,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":8}}}`))
				return
			}
			_, _ = writer.Write([]byte(`{"id":"c2","model":"m","choices":[{"message":{"role":"assistant","content":"Hello there"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2}}`))
		default:
			writer.WriteHeader(404)
		}
	}))
}

func TestOpenAIChatToolCallsAndUsage(t *testing.T) {
	var requests []map[string]any
	server := fakeModelProviderServer(t, &requests)
	defer server.Close()
	provider, err := chatFor("openai", server.URL+"/v1", "key-1")
	if err != nil {
		t.Fatal(err)
	}
	response, err := provider.Chat(context.Background(), &ChatRequest{
		Model: "m",
		Messages: []ChatMessage{
			{Role: RoleSystem, Content: "be brief"},
			{Role: RoleUser, Content: "find the plumber"},
		},
		Tools:     []ToolDefinition{{Name: "mail_search", Description: "search", Parameters: map[string]any{"type": "object"}}},
		MaxTokens: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Message.ToolCalls) != 1 || response.Message.ToolCalls[0].Name != "mail_search" || response.Message.ToolCalls[0].Arguments != `{"query":"plumber"}` {
		t.Fatalf("tool calls: %+v", response.Message.ToolCalls)
	}
	if response.FinishReason != "tool_calls" {
		t.Fatalf("finish reason %q", response.FinishReason)
	}
	if response.Usage.PromptTokens != 12 || response.Usage.CacheReadTokens != 8 || response.Usage.CompletionTokens != 5 {
		t.Fatalf("usage %+v", response.Usage)
	}
	sent := requests[0]
	if sent["max_tokens"] != float64(50) {
		t.Fatalf("a compatible server gets max_tokens, got %v", sent)
	}
	if _, has := sent["max_completion_tokens"]; has {
		t.Fatal("a compatible server must not get max_completion_tokens")
	}
	messages := sent["messages"].([]any)
	if messages[0].(map[string]any)["role"] != "system" {
		t.Fatalf("messages %v", messages)
	}
}

func TestOpenAIChatPlainAnswer(t *testing.T) {
	var requests []map[string]any
	server := fakeModelProviderServer(t, &requests)
	defer server.Close()
	provider, _ := chatFor("openai", server.URL+"/v1", "key-1")
	response, err := provider.Chat(context.Background(), &ChatRequest{Model: "m", Messages: []ChatMessage{{Role: RoleUser, Content: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	if response.Message.Content != "Hello there" || response.FinishReason != "stop" {
		t.Fatalf("response %+v", response)
	}
}

func TestOpenAIStreamAssemblesTextAndToolCalls(t *testing.T) {
	var requests []map[string]any
	server := fakeModelProviderServer(t, &requests)
	defer server.Close()
	provider, _ := chatFor("openai", server.URL+"/v1", "key-1")
	events, err := provider.ChatStream(context.Background(), &ChatRequest{Model: "m", Messages: []ChatMessage{{Role: RoleUser, Content: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	var text string
	var done *ChatResponse
	toolCalls := 0
	for event := range events {
		switch event.Kind {
		case StreamText:
			text += event.Text
		case StreamToolCall:
			toolCalls++
		case StreamDone:
			done = event.Response
		case StreamError:
			t.Fatal(event.Err)
		}
	}
	if text != "Hello" || toolCalls != 1 || done == nil {
		t.Fatalf("text %q, tool calls %d, done %v", text, toolCalls, done)
	}
	if done.Message.ToolCalls[0].Arguments != `{"query":"x"}` || done.Message.ToolCalls[0].ID != "call_a" {
		t.Fatalf("assembled call %+v", done.Message.ToolCalls[0])
	}
	if done.Usage.PromptTokens != 10 || done.FinishReason != "tool_calls" {
		t.Fatalf("done %+v", done)
	}
	if requests[0]["stream"] != true {
		t.Fatal("the request did not ask to stream")
	}
}

func TestOpenAIListModelsAndEmbed(t *testing.T) {
	var requests []map[string]any
	server := fakeModelProviderServer(t, &requests)
	defer server.Close()
	provider, _ := chatFor("openai", server.URL+"/v1", "key-1")
	models, err := provider.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0].ID != "alpha" || models[1].ID != "zeta" {
		t.Fatalf("models %+v", models)
	}
	vectors, usage, err := provider.(Embedder).Embed(context.Background(), EmbedRequest{Model: "e", Inputs: []string{"a", "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 2 || vectors[0][0] != 1 || vectors[1][0] != 0.5 || usage.PromptTokens != 7 {
		t.Fatalf("vectors %v usage %+v", vectors, usage)
	}
}

// A narrower vector is asked for by passing the width through; a provider
// that does not understand it answers at its own, which is why the width
// travels with the model's name wherever a vector is kept.
func TestEmbeddingAsksForAWidthWhenOneIsWanted(t *testing.T) {
	var requests []map[string]any
	server := fakeModelProviderServer(t, &requests)
	defer server.Close()
	provider, _ := chatFor("openai", server.URL+"/v1", "key-1")
	if _, _, err := provider.(Embedder).Embed(context.Background(), EmbedRequest{
		Model: "e", Inputs: []string{"a"}, Dimensions: 512,
	}); err != nil {
		t.Fatal(err)
	}
	last := requests[len(requests)-1]
	if last["dimensions"] != float64(512) {
		t.Fatalf("the width should be asked for: %+v", last)
	}
	if _, _, err := provider.(Embedder).Embed(context.Background(), EmbedRequest{
		Model: "e", Inputs: []string{"a"},
	}); err != nil {
		t.Fatal(err)
	}
	last = requests[len(requests)-1]
	if _, asked := last["dimensions"]; asked {
		t.Fatalf("and left out when nobody asked: %+v", last)
	}
}

func TestOpenAIErrorsCarryTheProvidersMessage(t *testing.T) {
	var requests []map[string]any
	server := fakeModelProviderServer(t, &requests)
	defer server.Close()
	provider, _ := chatFor("openai", server.URL+"/v1", "wrong")
	_, err := provider.ListModels(context.Background())
	var apiError *APIError
	if err == nil || !strings.Contains(err.Error(), "bad key") {
		t.Fatalf("error %v", err)
	}
	if !errorsAs(err, &apiError) || apiError.Status != 401 {
		t.Fatalf("error %v is not an APIError with the status", err)
	}
}

func errorsAs(err error, target **APIError) bool {
	typed, ok := err.(*APIError)
	if ok {
		*target = typed
	}
	return ok
}

func TestAnthropicChatEncodesAlternationAndDecodesToolUse(t *testing.T) {
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("x-api-key") != "k" || request.Header.Get("anthropic-version") == "" {
			writer.WriteHeader(401)
			return
		}
		_ = json.NewDecoder(request.Body).Decode(&sent)
		if stream, _ := sent["stream"].(bool); stream {
			writer.Header().Set("Content-Type", "text/event-stream")
			for _, event := range []string{
				`{"type":"message_start","message":{"id":"m1","model":"claude","usage":{"input_tokens":9,"cache_read_input_tokens":4}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"text"}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Sure."}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"tu_1","name":"mail_read"}}`,
				`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"item_id\":"}}`,
				`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"i1\"}"}}`,
				`{"type":"content_block_stop","index":1}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":6}}`,
				`{"type":"message_stop"}`,
			} {
				_, _ = writer.Write([]byte("event: x\ndata: " + event + "\n\n"))
			}
			return
		}
		_, _ = writer.Write([]byte(`{"id":"m2","model":"claude","content":[{"type":"text","text":"Reading."},{"type":"tool_use","id":"tu_2","name":"mail_read","input":{"item_id":"i2"}}],"stop_reason":"tool_use","usage":{"input_tokens":30,"output_tokens":8,"cache_creation_input_tokens":12}}`))
	}))
	defer server.Close()
	provider, _ := chatFor("anthropic", server.URL, "k")
	response, err := provider.Chat(context.Background(), &ChatRequest{
		Model: "claude",
		Messages: []ChatMessage{
			{Role: RoleSystem, Content: "conduct", CacheBreakpoint: true},
			{Role: RoleUser, Content: "read it"},
			{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "tu_0", Name: "mail_read", Arguments: `{"item_id":"i0"}`}}},
			{Role: RoleTool, ToolCallID: "tu_0", Name: "mail_read", Content: "the message"},
			{Role: RoleTool, ToolCallID: "tu_0b", Name: "mail_read", Content: "another"},
		},
		Tools: []ToolDefinition{{Name: "mail_read", Description: "read"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Message.Content != "Reading." || len(response.Message.ToolCalls) != 1 || response.Message.ToolCalls[0].Arguments != `{"item_id":"i2"}` {
		t.Fatalf("response %+v", response.Message)
	}
	if response.Usage.CacheWriteTokens != 12 || response.FinishReason != "tool_calls" {
		t.Fatalf("usage %+v finish %s", response.Usage, response.FinishReason)
	}
	messages := sent["messages"].([]any)
	if len(messages) != 3 {
		t.Fatalf("two consecutive tool results must merge into one user message; got %d messages: %v", len(messages), messages)
	}
	last := messages[2].(map[string]any)
	if last["role"] != "user" || len(last["content"].([]any)) != 2 {
		t.Fatalf("last message %v", last)
	}
	system := sent["system"].([]any)[0].(map[string]any)
	if system["cache_control"] == nil {
		t.Fatal("the cache breakpoint on the system message was not sent")
	}
	if sent["max_tokens"] != float64(anthropicLargestMaxTokens) {
		t.Fatalf("max_tokens %v", sent["max_tokens"])
	}

	events, err := provider.ChatStream(context.Background(), &ChatRequest{Model: "claude", Messages: []ChatMessage{{Role: RoleUser, Content: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	var text string
	var done *ChatResponse
	for event := range events {
		switch event.Kind {
		case StreamText:
			text += event.Text
		case StreamDone:
			done = event.Response
		case StreamError:
			t.Fatal(event.Err)
		}
	}
	if text != "Sure." || done == nil || len(done.Message.ToolCalls) != 1 || done.Message.ToolCalls[0].Arguments != `{"item_id":"i1"}` {
		t.Fatalf("stream text %q done %+v", text, done)
	}
	if done.Usage.PromptTokens != 9 || done.Usage.CacheReadTokens != 4 || done.Usage.CompletionTokens != 6 {
		t.Fatalf("usage %+v", done.Usage)
	}
}

func TestGeminiChatEncodesFunctionCalling(t *testing.T) {
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("x-goog-api-key") != "g" {
			writer.WriteHeader(403)
			return
		}
		if strings.HasSuffix(request.URL.Path, "/models") {
			_, _ = writer.Write([]byte(`{"models":[{"name":"models/gemini-x","inputTokenLimit":1000000,"supportedGenerationMethods":["generateContent"]},{"name":"models/aqa","supportedGenerationMethods":["generateAnswer"]}]}`))
			return
		}
		_ = json.NewDecoder(request.Body).Decode(&sent)
		_, _ = writer.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Looking."},{"functionCall":{"name":"mail_search","args":{"query":"roof"}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":15,"candidatesTokenCount":4,"cachedContentTokenCount":5},"modelVersion":"gemini-x-001"}`))
	}))
	defer server.Close()
	provider, _ := chatFor("gemini", server.URL, "g")
	response, err := provider.Chat(context.Background(), &ChatRequest{
		Model: "gemini-x",
		Messages: []ChatMessage{
			{Role: RoleSystem, Content: "conduct"},
			{Role: RoleUser, Content: "what about the roof"},
			{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "call_1", Name: "mail_search", Arguments: `{"query":"x"}`}}},
			{Role: RoleTool, ToolCallID: "call_1", Name: "mail_search", Content: `{"rows":[]}`},
		},
		Tools: []ToolDefinition{{Name: "mail_search", Description: "search", Parameters: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Message.Content != "Looking." || len(response.Message.ToolCalls) != 1 || response.Message.ToolCalls[0].Arguments != `{"query":"roof"}` {
		t.Fatalf("response %+v", response.Message)
	}
	if response.Usage.PromptTokens != 10 || response.Usage.CacheReadTokens != 5 || response.Model != "gemini-x-001" {
		t.Fatalf("usage %+v model %s", response.Usage, response.Model)
	}
	contents := sent["contents"].([]any)
	if len(contents) != 3 || contents[1].(map[string]any)["role"] != "model" {
		t.Fatalf("contents %v", contents)
	}
	functionResponse := contents[2].(map[string]any)["parts"].([]any)[0].(map[string]any)["functionResponse"].(map[string]any)
	if functionResponse["name"] != "mail_search" {
		t.Fatalf("function response %v", functionResponse)
	}
	models, err := provider.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "gemini-x" || models[0].ContextLength != 1000000 {
		t.Fatalf("models %+v", models)
	}
}

func TestRegistryIsNilWhenDisabled(t *testing.T) {
	registry, err := Open(&config.Agent{Enabled: false, Providers: []config.AgentProvider{{Name: "p", Kind: "openai", APIKey: "k"}}})
	if err != nil || registry != nil {
		t.Fatalf("a disabled agent must open to nil, got %v, %v", registry, err)
	}
}

func TestRegistryResolvesWorkAndOffersEntries(t *testing.T) {
	off := false
	configuration := &config.Agent{
		Enabled: true,
		Providers: []config.AgentProvider{
			{Name: "local", Kind: "openai", BaseURL: "http://127.0.0.1:1", ModelEntries: []config.AgentModelEntry{{Model: "qwen2.5:14b"}, {Model: "qwen2.5:7b"}}},
			{Name: "cloud", Kind: "anthropic", APIKey: "k", Enabled: &off},
		},
		Models: config.AgentModels{Default: "local:qwen2.5:14b", Fast: "local:qwen2.5:7b", Reply: "local:qwen2.5:14b"},
	}
	registry, err := Open(configuration)
	if err != nil {
		t.Fatal(err)
	}
	_, model, err := registry.ForWork(config.AgentWorkTriage)
	if err != nil || model != "qwen2.5:7b" {
		t.Fatalf("triage should resolve to fast: %q %v", model, err)
	}
	_, model, err = registry.ForWork(config.AgentWorkAsk)
	if err != nil || model != "qwen2.5:14b" {
		t.Fatalf("ask should resolve to default: %q %v", model, err)
	}
	if _, _, err := registry.ForModel("local:llama3"); err == nil {
		t.Fatal("a model that is not an entry must be refused")
	}
	if _, _, err := registry.ForModel("cloud:claude"); err == nil {
		t.Fatal("a disabled provider must be refused")
	}
	if _, err := registry.Embedding(); err == nil {
		t.Fatal("no embedding model is configured")
	}
	named := NameModels("local", []ModelInformation{{ID: "qwen2.5:7b", ContextLength: 32000}, {ID: "llama3"}})
	if len(named) != 2 || named[0].Name != "local:qwen2.5:7b" || named[0].ContextLength != 32000 || named[1].Name != "local:llama3" {
		t.Fatalf("named %+v", named)
	}
}

func TestExtractJSONFindsAndRepairs(t *testing.T) {
	type answer struct {
		Category string `json:"category"`
		Priority string `json:"priority"`
	}
	for _, text := range []string{
		`{"category":"newsletter","priority":"low"}`,
		"Here you go:\n```json\n{\"category\":\"newsletter\",\"priority\":\"low\"}\n```\nDone.",
		`Sure! {"category": "newsletter", "priority": "low",} trailing`,
		`{'category': 'newsletter', 'priority': 'low'}`,
		`{"category":"newsletter","priority":"low`,
	} {
		value, err := Extract[answer](text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if value.Category != "newsletter" || value.Priority != "low" {
			t.Fatalf("%q: %+v", text, value)
		}
	}
	if _, err := Extract[answer]("no json here"); err == nil {
		t.Fatal("text without JSON must fail")
	}
}

func TestEstimateTokensIsRoughButMonotonic(t *testing.T) {
	short := EstimateTokens("hello")
	long := EstimateTokens(strings.Repeat("hello world ", 100))
	if short <= 0 || long <= short {
		t.Fatalf("short %d long %d", short, long)
	}
	if EstimateTokens("日本語のテキスト") < 8 {
		t.Fatal("wide characters cost more than a quarter token each")
	}
	// Records cost more than prose of the same length: about three
	// characters to a token against four and a half.
	prose := strings.Repeat("The garden is watered in the morning, before it gets warm. ", 20)
	records := strings.Repeat(`{"id":"a1b2","size":48,"isWatered":true,"at":"07:30"},`, 20)
	if perToken := float64(len(prose)) / float64(EstimateTokens(prose)); perToken < 4 || perToken > 5 {
		t.Errorf("prose is %.1f characters to a token", perToken)
	}
	if perToken := float64(len(records)) / float64(EstimateTokens(records)); perToken > 3 {
		t.Errorf("records are %.1f characters to a token", perToken)
	}
}

// A newer model refuses function tools while it reasons on chat
// completions and says to set reasoning_effort to none: the client does
// exactly that, once, and remembers the model.
func TestOpenAIRetriesWithReasoningOffWhenToolsRefused(t *testing.T) {
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(request.Body).Decode(&body)
		bodies = append(bodies, body)
		if _, hasTools := body["tools"]; hasTools && body["reasoning_effort"] != "none" {
			writer.WriteHeader(400)
			_, _ = writer.Write([]byte(`{"error":{"message":"Function tools with reasoning_effort are not supported for gpt-5.6-terra in /v1/chat/completions. To use function tools, use /v1/responses or set reasoning_effort to 'none'."}}`))
			return
		}
		_, _ = writer.Write([]byte(`{"id":"c1","model":"gpt-5.6-terra","choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2}}`))
	}))
	defer server.Close()
	provider := newOpenAI(server.URL+"/v1", "key-1", server.Client())
	request := &ChatRequest{Model: "gpt-5.6-terra", Messages: []ChatMessage{{Role: RoleUser, Content: "hi"}}, Tools: []ToolDefinition{{Name: "mail_search", Parameters: map[string]any{"type": "object"}}}}
	response, err := provider.Chat(context.Background(), request)
	if err != nil || response.Message.Content != "done" {
		t.Fatalf("response %v, err %v", response, err)
	}
	if len(bodies) != 2 || bodies[0]["reasoning_effort"] != nil || bodies[1]["reasoning_effort"] != "none" {
		t.Fatalf("expected one refusal then a retry with reasoning off, got %d calls: %v", len(bodies), bodies)
	}
	if _, err := provider.Chat(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 3 || bodies[2]["reasoning_effort"] != "none" {
		t.Fatalf("the model should be remembered as refusing, got %d calls", len(bodies))
	}
}

// A template that takes one system message, at the front, refuses the
// second one the loop sends after the history. The provider folds them
// into one and asks again, and from then on sends them folded first time.
func TestOpenAIFoldsSystemMessagesForATemplateThatWantsOne(t *testing.T) {
	var systems []int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(request.Body).Decode(&body)
		count := 0
		for index, message := range body.Messages {
			if message.Role == "system" {
				count++
				if index > 0 {
					writer.WriteHeader(http.StatusInternalServerError)
					_, _ = writer.Write([]byte(`{"error":{"code":500,"message":"raise_exception('System message must be at the beginning')"}}`))
					return
				}
			}
		}
		systems = append(systems, count)
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"id":"c","model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	defer server.Close()
	provider, _ := chatFor("openai", server.URL+"/v1", "k")
	request := &ChatRequest{Model: "m", Messages: []ChatMessage{
		{Role: RoleSystem, Content: "You are helpful."},
		{Role: RoleUser, Content: "hi"},
		{Role: RoleSystem, Content: "It is Tuesday."},
	}}
	for round := 0; round < 2; round++ {
		response, err := provider.Chat(context.Background(), request)
		if err != nil || response.Message.Content != "ok" {
			t.Fatalf("round %d: %v %+v", round, err, response)
		}
	}
	// One answered call per round, each with one system message; the
	// refusal on the first round is not in the list.
	if len(systems) != 2 || systems[0] != 1 || systems[1] != 1 {
		t.Fatalf("system messages per answered call: %v", systems)
	}
}

// chatFor is NewProvider for a kind that holds a conversation, which is
// what most of these tests are about. NewProvider answers a Service, since
// not every kind chats; asserting it once here keeps that out of every
// test that only wants to send a message.
func chatFor(kind, baseUrl, apiKey string) (Provider, error) {
	service, err := NewProvider(kind, baseUrl, apiKey)
	if err != nil {
		return nil, err
	}
	provider, ok := service.(Provider)
	if !ok {
		return nil, fmt.Errorf("llm: a %q provider does not chat", kind)
	}
	return provider, nil
}

// An empty account and a rate limit both come back as 429, and the two
// have to be told apart: one clears by itself and the other never does.
func TestAnEmptyAccountIsNotARateLimit(t *testing.T) {
	for _, message := range []string{
		"You have no credits remaining. Add credits to continue using the API.",
		"You exceeded your current quota, please check your plan and billing details.",
		"Your credit balance is too low to access the API.",
		"insufficient_quota",
	} {
		if !IsOutOfCreditError(&APIError{Status: 429, Message: message}) {
			t.Errorf("not read as an empty account: %q", message)
		}
	}
	for _, message := range []string{
		"Rate limit reached for requests. Please try again in 20s.",
		"Too many requests, slow down.",
		"The server had an error while processing your request.",
	} {
		if IsOutOfCreditError(&APIError{Status: 429, Message: message}) {
			t.Errorf("read as an empty account: %q", message)
		}
	}
	if !IsOutOfCreditError(&APIError{Status: 402, Message: "payment required"}) {
		t.Error("402 is an account that cannot pay")
	}
	if IsOutOfCreditError(nil) {
		t.Error("no error is not an empty account")
	}
}

// A model is offered when it is an enabled entry of an enabled provider, and
// its window is the entry's own figure when it has one, else the provider's.
func TestRegistryOffersEnabledEntriesAndPrefersTheEntryWindow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"data":[{"id":"alpha-large","context_length":200000},{"id":"alpha-small","context_length":32000},{"id":"alpha-unlisted-in-entries","context_length":8000}]}`))
	}))
	defer server.Close()
	off := false
	configuration := &config.Agent{
		Enabled: true,
		Providers: []config.AgentProvider{{
			Name: "alpha", Kind: "openai", BaseURL: server.URL,
			ModelEntries: []config.AgentModelEntry{
				{Model: "alpha-large", ContextWindow: 150000},
				{Model: "alpha-small"},
				{Model: "alpha-off", Enabled: &off},
			},
		}},
		Models: config.AgentModels{Default: "alpha:alpha-large"},
		Voice:  config.AgentVoice{Provider: "elsewhere"},
	}
	registry, err := Open(configuration)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.ForModel("alpha:alpha-off"); err == nil {
		t.Fatal("an entry that is switched off must be refused")
	}
	if _, _, err := registry.ForModel("alpha:alpha-unlisted-in-entries"); err == nil {
		t.Fatal("a model the provider lists but has no entry must be refused")
	}
	if _, _, err := registry.ForModel("alpha:alpha-small"); err != nil {
		t.Fatalf("an enabled entry must be offered: %v", err)
	}
	if length := registry.ContextLength(context.Background(), "alpha:alpha-large"); length != 150000 {
		t.Fatalf("the entry's window must win over the provider's 200000, got %d", length)
	}
	if length := registry.ContextLength(context.Background(), "alpha:alpha-small"); length != 32000 {
		t.Fatalf("an entry with no window takes the provider's, got %d", length)
	}
	listed := registry.ListModels(context.Background())
	if len(listed) != 2 || listed[0].Name != "alpha:alpha-large" || listed[0].ContextLength != 150000 || listed[1].Name != "alpha:alpha-small" || listed[1].ContextLength != 32000 {
		t.Fatalf("the list is the enabled entries with their windows: %+v", listed)
	}
	reported := registry.ReportedContextLengths("alpha")
	if reported["alpha-large"] != 200000 || reported["alpha-small"] != 32000 {
		t.Fatalf("the provider's own figures are kept apart from the override: %+v", reported)
	}
}

// The model that hears voice messages is on no role, and the provider offers
// it all the same, so a server set up with the defaults can transcribe; and
// the registry's offer does not write into the configuration it was given.
func TestRegistryOffersTheVoiceTranscriptionModel(t *testing.T) {
	configuration := &config.Agent{
		Enabled:   true,
		Providers: []config.AgentProvider{{Name: "alpha", Kind: "openai", BaseURL: "http://127.0.0.1:1", ModelEntries: []config.AgentModelEntry{{Model: "alpha-large"}}}},
		Models:    config.AgentModels{Default: "alpha:alpha-large"},
		Voice:     config.AgentVoice{Enabled: true, TranscriptionModel: "alpha-hear"},
	}
	registry, err := Open(configuration)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.ForModel("alpha:alpha-hear"); err != nil {
		t.Fatalf("the voice transcription model is offered: %v", err)
	}
	if _, _, err := registry.ForModel("alpha:alpha-other"); err == nil {
		t.Fatal("a model nobody uses is not")
	}
	if len(configuration.Providers[0].ModelEntries) != 1 {
		t.Fatalf("Open wrote into the configuration it was given: %+v", configuration.Providers[0].ModelEntries)
	}
}

// The model list is read page by page until the API says there are no more,
// and the longest answer a model may write, as the list gives it, is what is
// sent as max_tokens when the caller set none.
func TestAnthropicListsEveryPageAndUsesTheModelsOutputLimit(t *testing.T) {
	var sent map[string]any
	var listRequests []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/v1/models" {
			listRequests = append(listRequests, request.URL.RawQuery)
			if request.URL.Query().Get("after_id") == "" {
				_, _ = writer.Write([]byte(`{"data":[{"id":"claude-b","max_input_tokens":200000,"max_tokens":32000}],"has_more":true,"last_id":"claude-b"}`))
				return
			}
			_, _ = writer.Write([]byte(`{"data":[{"id":"claude-a","max_input_tokens":1000000,"max_tokens":48000}],"has_more":false,"last_id":"claude-a"}`))
			return
		}
		_ = json.NewDecoder(request.Body).Decode(&sent)
		_, _ = writer.Write([]byte(`{"id":"m","model":"claude-a","content":[{"type":"text","text":"Hi."}],"stop_reason":"max_tokens","usage":{}}`))
	}))
	defer server.Close()
	provider, _ := chatFor("anthropic", server.URL, "k")
	models, err := provider.ListModels(context.Background())
	if err != nil || len(models) != 2 || models[0].ID != "claude-a" || models[0].MaxOutputTokens != 48000 || models[1].ContextLength != 200000 {
		t.Fatalf("models %+v, error %v", models, err)
	}
	if len(listRequests) != 2 || !strings.Contains(listRequests[1], "after_id=claude-b") {
		t.Fatalf("list requests %v", listRequests)
	}
	response, err := provider.Chat(context.Background(), &ChatRequest{Model: "claude-a", Messages: []ChatMessage{{Role: RoleUser, Content: "hi"}}})
	if err != nil || response.FinishReason != "length" {
		t.Fatalf("response %+v, error %v", response, err)
	}
	if sent["max_tokens"] != float64(48000) {
		t.Fatalf("max_tokens %v, want the model's own 48000", sent["max_tokens"])
	}
}
