package llm

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestWritersOmitBlankTextAndKeepToolPairs(test *testing.T) {
	test.Parallel()
	blank := ContentPart{Type: "text"}
	spaces := ContentPart{Type: "text", Text: " \n"}
	picture := ContentPart{Type: "image", MediaType: "image/png", Data: []byte("pic")}
	words := ContentPart{Type: "text", Text: " words "}
	request := &ChatRequest{Model: "fixture", MaxTokens: 10, Messages: []ChatMessage{
		{Role: RoleSystem, Content: " "},
		{Role: RoleUser, Parts: []ContentPart{blank, picture, spaces}},
		{Role: RoleAssistant},
		{Role: RoleSystem, Parts: []ContentPart{blank}},
		{Role: RoleUser, Parts: []ContentPart{spaces, words, blank}},
		{Role: RoleUser},
		{Role: RoleUser, Parts: []ContentPart{blank}, Content: "ignored"},
		{Role: RoleAssistant, Parts: []ContentPart{spaces}, ToolCalls: []ToolCall{{ID: "call", Name: "read", Arguments: "{}"}}},
		{Role: RoleTool, ToolCallID: "call", Name: "read", Parts: []ContentPart{blank}},
	}}
	responses, err := EncodeResponses(request, true)
	if err != nil {
		test.Fatal(err)
	}
	for _, writer := range []struct {
		name, field string
		body        any
		expected    string
	}{
		{"Anthropic", "messages", (&anthropic{}).encode(test.Context(), request, false), `[
 {"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"cGlj"}},{"type":"text","text":" words "}]},
 {"role":"assistant","content":[{"type":"tool_use","id":"call","name":"read","input":{}}]},
 {"role":"user","content":[{"type":"tool_result","tool_use_id":"call"}]}]`},
		{"Gemini", "contents", (&gemini{}).encode(request), `[
 {"role":"user","parts":[{"inlineData":{"mimeType":"image/png","data":"cGlj"}},{"text":" words "}]},
 {"role":"model","parts":[{"functionCall":{"name":"read","args":{}}}]},
 {"role":"user","parts":[{"functionResponse":{"name":"read","response":{"result":""}}}]}]`},
		{"Chat Completions", "messages", (&openAi{}).encode(request, false), `[
 {"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,cGlj"}}]},
 {"role":"user","content":[{"type":"text","text":" words "}]},
 {"role":"assistant","content":null,"tool_calls":[{"type":"function","id":"call","function":{"name":"read","arguments":"{}"}}]},
 {"role":"tool","name":"read","tool_call_id":"call","content":""}]`},
		{"Responses", "input", json.RawMessage(responses), `[
 {"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,cGlj"}]},
 {"type":"message","role":"user","content":[{"type":"input_text","text":" words "}]},
 {"type":"function_call","call_id":"call","name":"read","arguments":"{}"},
 {"type":"function_call_output","call_id":"call","output":""}]`},
	} {
		test.Run(writer.name, func(test *testing.T) {
			encoded, err := json.Marshal(writer.body)
			if err != nil {
				test.Fatal(err)
			}
			var body map[string]any
			if err := json.Unmarshal(encoded, &body); err != nil {
				test.Fatal(err)
			}
			var expected []any
			if err := json.Unmarshal([]byte(writer.expected), &expected); err != nil {
				test.Fatal(err)
			}
			if body["system"] != nil || body["systemInstruction"] != nil || !reflect.DeepEqual(body[writer.field], expected) {
				test.Errorf("unexpected request: %s", encoded)
			}
		})
	}
}
