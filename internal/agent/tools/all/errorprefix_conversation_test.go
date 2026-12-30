package all_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/mcp"
	"github.com/ziyan/teanode/internal/mcpserve"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestConversationErrorKeepsItsTextAtTheMCPEdge(t *testing.T) {
	const expectedText = "read_attachment needs the agent_attachment_id of a file, which the message it came with gives"
	const arguments = `{"action":"read_attachment"}`
	tool := tools.Build().Get("conversation")
	if tool == nil {
		t.Fatal("missing conversation tool")
	}
	run := &errorPrefixRun{}
	_, toolError := tool.Run(tools.WithRun(context.Background(), run), &tools.Call{ID: "call", Arguments: []byte(arguments)})
	if toolError == nil || toolError.Error() != "conversation: "+expectedText {
		t.Fatalf("raw tool error = %v", toolError)
	}
	if answer := errorprefix.ForPerson(toolError); answer != expectedText {
		t.Fatalf("tool answer = %q, want %q", answer, expectedText)
	}
	parameters, err := json.Marshal(map[string]any{"name": "conversation", "arguments": json.RawMessage(arguments)})
	if err != nil {
		t.Fatal(err)
	}
	requestId := int64(1)
	response := mcpserve.New("test", "v1", errorPrefixMcpTools{run: run}).Handle(context.Background(), &mcp.Request{
		JSONRPC: "2.0", ID: &requestId, Method: "tools/call", Parameters: parameters,
	})
	if response == nil || response.Error != nil {
		t.Fatalf("MCP call failed: %+v", response)
	}
	var result mcp.CallResult
	if err := json.Unmarshal(response.Result, &result); err != nil {
		t.Fatal(err)
	}
	if !result.IsError || len(result.Content) == 0 || result.Content[0].Text != expectedText {
		t.Fatalf("MCP answer = %+v, want %q", result, expectedText)
	}
}
