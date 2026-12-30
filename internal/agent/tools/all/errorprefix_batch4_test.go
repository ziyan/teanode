package all_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/mcp"
	"github.com/ziyan/teanode/internal/mcpserve"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestRemainingToolErrorsKeepTheirTextAtTheMCPEdge(t *testing.T) {
	for _, testCase := range []struct {
		packageName, toolName, arguments, expectedText string
		withMailbox                                    bool
	}{
		{packageName: "artifact", toolName: "artifact", arguments: `{}`, expectedText: "an artifact needs a title and its content"},
		{packageName: "idea", toolName: "idea", arguments: `{"action":"get"}`, expectedText: "get needs idea_id"},
		{packageName: "note", toolName: "note", arguments: `{"action":"read"}`, expectedText: "read needs note_id; list gives them", withMailbox: true},
		{packageName: "people", toolName: "group_manage", arguments: `{"action":"create"}`, expectedText: "a group needs a name"},
		{packageName: "recording", toolName: "recording", arguments: `{"operation":"read"}`, expectedText: "give recording_id from list"},
		{packageName: "reminder", toolName: "reminder", arguments: `{"action":"add"}`, expectedText: "they have not given you their reminders; it is a switch on their agent's page, beside the calendar"},
		{packageName: "subscription", toolName: "subscription", arguments: `{"action":"mute"}`, expectedText: "mute needs the list's key", withMailbox: true},
		{packageName: "team", toolName: "team", arguments: `{"action":"open"}`, expectedText: "open needs project"},
	} {
		t.Run(testCase.packageName, func(t *testing.T) {
			tool := tools.Build().Get(testCase.toolName)
			if tool == nil {
				t.Fatalf("missing tool %s", testCase.toolName)
			}
			run := &errorPrefixBatch3Run{errorPrefixRun: &errorPrefixRun{withMailbox: testCase.withMailbox}}
			_, toolError := tool.Run(tools.WithRun(context.Background(), run), &tools.Call{ID: "call", Arguments: []byte(testCase.arguments)})
			if toolError == nil || !strings.HasPrefix(toolError.Error(), testCase.packageName+": ") {
				t.Fatalf("raw tool error = %v, want %s prefix", toolError, testCase.packageName)
			}
			if answer := errorprefix.ForPerson(toolError); answer != testCase.expectedText {
				t.Fatalf("tool answer = %q, want %q", answer, testCase.expectedText)
			}
			parameters, err := json.Marshal(map[string]any{"name": testCase.toolName, "arguments": json.RawMessage(testCase.arguments)})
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
			if !result.IsError || len(result.Content) == 0 || result.Content[0].Text != testCase.expectedText {
				t.Fatalf("MCP answer = %+v, want %q", result, testCase.expectedText)
			}
		})
	}
}

func TestCatalogPanicsNameItsPackage(t *testing.T) {
	for _, testCase := range []struct {
		name, expectedText string
		register           func(*tools.Catalog)
	}{
		{name: "missing", expectedText: "tools: a tool needs a name", register: func(catalog *tools.Catalog) {
			catalog.Register(&tools.Tool{})
		}},
		{name: "duplicate", expectedText: "tools: two tools named example", register: func(catalog *tools.Catalog) {
			catalog.Register(&tools.Tool{Name: "example"})
			catalog.Register(&tools.Tool{Name: "example"})
		}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); recovered != testCase.expectedText {
					t.Fatalf("panic = %v, want %q", recovered, testCase.expectedText)
				}
			}()
			testCase.register(tools.NewCatalog())
		})
	}
}
