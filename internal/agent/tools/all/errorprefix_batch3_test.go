package all_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/agent/tools/mailbox"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mcp"
	"github.com/ziyan/teanode/internal/mcpserve"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

type errorPrefixBatch3Run struct{ *errorPrefixRun }

func (self *errorPrefixBatch3Run) Database() db.Database { return nil }

func TestMoreToolErrorsKeepTheirTextAtTheMCPEdge(t *testing.T) {
	for _, testCase := range []struct {
		packageName, toolName, arguments, expectedText string
		isStartedByPerson                              bool
	}{
		{packageName: "account", toolName: "account", arguments: `{"action":"update"}`, expectedText: "nothing to change"},
		{packageName: "contact", toolName: "contact_book", arguments: `{"action":"list"}`, expectedText: "this person has no address book"},
		{packageName: "feed", toolName: "feed", arguments: `{"action":"stack"}`, expectedText: "which stack? give stack_key, the feedStackKey list gave"},
		{packageName: "goal", toolName: "goal", arguments: `{"action":"show"}`, expectedText: "which goal? give goal_id, from list"},
		{packageName: "passwords", toolName: "passwords", arguments: `{"action":"read_note"}`, expectedText: "say which note: the item_id that list gives", isStartedByPerson: true},
		{packageName: "share", toolName: "share_file", arguments: `{"to":"unknown"}`, expectedText: `"unknown" is not here, main_chat or feed`},
		{packageName: "todo", toolName: "todo", arguments: `{"action":"bogus"}`, expectedText: `"bogus" is not an action of todo: batch, list or prune`},
		{packageName: "tools", toolName: "calendar", arguments: `{}`, expectedText: "say which action to take"},
	} {
		t.Run(testCase.packageName, func(t *testing.T) {
			tool := tools.Build().Get(testCase.toolName)
			if tool == nil {
				t.Fatalf("missing tool %s", testCase.toolName)
			}
			run := &errorPrefixBatch3Run{errorPrefixRun: &errorPrefixRun{isStartedByPerson: testCase.isStartedByPerson}}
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

func TestMailboxHelperKeepsItsText(t *testing.T) {
	_, err := mailbox.FindMailbox(nil, "")
	if err == nil || err.Error() != "mailbox: the person has not given you any mailbox" {
		t.Fatalf("raw mailbox error = %v", err)
	}
	if answer := errorprefix.ForPerson(err); answer != "the person has not given you any mailbox" {
		t.Fatalf("mailbox answer = %q", answer)
	}
}
