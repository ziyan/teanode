package all_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	_ "github.com/ziyan/teanode/internal/agent/tools/all"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/mcp"
	"github.com/ziyan/teanode/internal/mcpserve"
	"github.com/ziyan/teanode/internal/models"
)

type errorPrefixRun struct {
	tools.Run
	withMailbox       bool
	withDomain        bool
	withoutAgent      bool
	isStartedByPerson bool
	isAgentEnabled    bool
}

func (self *errorPrefixRun) Owner() *models.User {
	return &models.User{ID: "u1", Timezone: "UTC"}
}
func (self *errorPrefixRun) Agent() *models.Agent {
	if self.withoutAgent {
		return nil
	}
	return &models.Agent{ID: "a1"}
}
func (self *errorPrefixRun) Conversation() *models.AgentConversation {
	return &models.AgentConversation{ID: "c1"}
}
func (self *errorPrefixRun) Configuration() *config.Configuration {
	configuration := config.Default()
	configuration.Agent.Enabled = self.isAgentEnabled
	return configuration
}
func (self *errorPrefixRun) Operations() tools.Operations {
	return errorPrefixOperations{withMailbox: self.withMailbox, withDomain: self.withDomain}
}
func (self *errorPrefixRun) Surface() string         { return "" }
func (self *errorPrefixRun) Headless() bool          { return false }
func (self *errorPrefixRun) CanAsk() bool            { return false }
func (self *errorPrefixRun) ReadOnly() bool          { return false }
func (self *errorPrefixRun) IsStartedByPerson() bool { return self.isStartedByPerson }

type errorPrefixOperations struct{ withMailbox, withDomain bool }

func (errorPrefixOperations) Permissions() *models.EffectivePermissions {
	return &models.EffectivePermissions{Everywhere: models.Permissions()}
}
func (self errorPrefixOperations) Execute(_ context.Context, document string, _ map[string]any, result any) error {
	if self.withMailbox && strings.Contains(document, "ListMailboxes") {
		return json.Unmarshal([]byte(`{"ListMailboxes":[{"mailbox":{"id":"m1","name":"Example","agent":{"granted":true}},"folders":[]}]}`), result)
	}
	if self.withDomain && strings.Contains(document, "ListDomains") {
		return json.Unmarshal([]byte(`{"ListDomains":[{"id":"d1","domain":"example.test"}]}`), result)
	}
	return nil
}

type errorPrefixMcpTools struct{ run tools.Run }

func (self errorPrefixMcpTools) List(context.Context) ([]mcp.Tool, error) { return nil, nil }

func (self errorPrefixMcpTools) Call(ctx context.Context, name string, arguments json.RawMessage) (mcpserve.Answer, error) {
	tool := tools.Build().Get(name)
	result, err := tool.Run(tools.WithRun(ctx, self.run), &tools.Call{ID: "call", Arguments: arguments})
	if err != nil {
		return mcpserve.Answer{}, err
	}
	return mcpserve.Answer{Text: result.Content}, nil
}

func TestToolErrorsKeepTheirTextAtTheMCPEdge(t *testing.T) {
	for _, testCase := range []struct {
		packageName, toolName, arguments, expectedText                           string
		withMailbox, withDomain, withoutAgent, isStartedByPerson, isAgentEnabled bool
	}{
		{packageName: "agentprofile", toolName: "agent_profile", arguments: `{}`},
		{packageName: "askuser", toolName: "ask_user", arguments: `{}`},
		{packageName: "browser", toolName: "browser", arguments: `{"action":"steps","target":"tab","steps":[{"action":"steps"}]}`, expectedText: "step 1 is a steps call; list the steps in one steps call, they cannot be nested", isAgentEnabled: true},
		{packageName: "circle", toolName: "circle", arguments: `{"action":"role","member_role":"bogus"}`},
		{packageName: "coding", toolName: "codex", arguments: `{}`},
		{packageName: "computer", toolName: "shell", arguments: `{}`, expectedText: "a command is needed"},
		{packageName: "connected", toolName: "connected_server", arguments: `{}`},
		{packageName: "datetime", toolName: "datetime", arguments: `{"action":"bogus"}`},
		{packageName: "domain", toolName: "domain", arguments: `{"action":"update"}`, withDomain: true},
		{packageName: "folder", toolName: "folder_manage", arguments: `{"action":"bogus"}`, withMailbox: true},
		{packageName: "finance", toolName: "finance", arguments: `{"operation":"bogus"}`},
		{packageName: "calendar", toolName: "calendar", arguments: `{"action":"edit"}`, expectedText: "say which event, by the identifier the agenda gives"},
		{packageName: "journal", toolName: "journal", arguments: `{"action":"day","day":"not-a-day"}`, expectedText: `day "not-a-day" is not a day: write YYYY-MM-DD, yesterday or today`, isStartedByPerson: true},
		{packageName: "knowledge", toolName: "knowledge", arguments: `{"action":"bogus"}`, expectedText: `"bogus" is not an action of knowledge`},
		{packageName: "location", toolName: "location", arguments: `{"action":"search"}`},
		{packageName: "mailact", toolName: "mail_act", arguments: `{}`},
		{packageName: "mailaudit", toolName: "mail_audit", arguments: `{"action":"content","mail_id":"m1"}`},
		{packageName: "mailboxsettings", toolName: "mailbox_settings", arguments: `{}`, withMailbox: true},
		{packageName: "mailcomposehelp", toolName: "mail_compose_help", arguments: `{}`},
		{packageName: "maildraft", toolName: "mail_draft", arguments: `{}`},
		{packageName: "mailread", toolName: "mail_read", arguments: `{}`},
		{packageName: "mailsearch", toolName: "mail_search", arguments: `{}`},
		{packageName: "mailsend", toolName: "mail_send", arguments: `{}`},
		{packageName: "memory", toolName: "memory", arguments: `{"action":"bogus"}`, expectedText: `"bogus" is not an action of memory`},
		{packageName: "memorycheck", toolName: "memory_check", arguments: `{}`, withoutAgent: true},
		{packageName: "openpage", toolName: "open_page", arguments: `{}`},
		{packageName: "photo", toolName: "photo", arguments: `{"operation":"album-create"}`, expectedText: "album-create needs album_title"},
		{packageName: "operator", toolName: "domain", arguments: `{"action":"update"}`},
		{packageName: "phone", toolName: "account", arguments: `{"action":"phone_notifications"}`},
		{packageName: "replyqueue", toolName: "reply_queue", arguments: `{"action":"cancel"}`},
		{packageName: "rule", toolName: "rule", arguments: `{"action":"add"}`, withMailbox: true},
		{packageName: "searcheverything", toolName: "search", arguments: `{}`},
		{packageName: "server", toolName: "server_upgrade", arguments: `{"action":"bogus"}`},
		{packageName: "shopping", toolName: "shopping", arguments: `{"action":"decide_match","match_id":"m1"}`},
		{packageName: "webfetch", toolName: "web_fetch", arguments: `{}`},
		{packageName: "websearch", toolName: "web_search", arguments: `{}`},
	} {
		t.Run(testCase.packageName, func(t *testing.T) {
			tool := tools.Build().Get(testCase.toolName)
			if tool == nil {
				t.Fatalf("missing tool %s", testCase.toolName)
			}
			run := &errorPrefixRun{withMailbox: testCase.withMailbox, withDomain: testCase.withDomain, withoutAgent: testCase.withoutAgent, isStartedByPerson: testCase.isStartedByPerson, isAgentEnabled: testCase.isAgentEnabled}
			_, toolError := tool.Run(tools.WithRun(context.Background(), run), &tools.Call{ID: "call", Arguments: []byte(testCase.arguments)})
			if toolError == nil {
				t.Fatal("wrong argument did not fail")
			}
			if testCase.packageName != "webfetch" && !strings.HasPrefix(toolError.Error(), testCase.packageName+": ") {
				t.Fatalf("wrong error source: %q", toolError)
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
			if !result.IsError || len(result.Content) == 0 {
				t.Fatalf("MCP did not return a tool error: %+v", result)
			}
			answer := result.Content[0].Text
			if strings.HasPrefix(answer, testCase.packageName+": ") {
				t.Fatalf("MCP exposed the package name: %q", answer)
			}
			if testCase.packageName != "webfetch" && answer != strings.TrimPrefix(toolError.Error(), testCase.packageName+": ") {
				t.Fatalf("MCP changed the old answer: got %q, raw %q", answer, toolError)
			}
			if testCase.expectedText != "" && answer != testCase.expectedText {
				t.Fatalf("MCP answer = %q, want %q", answer, testCase.expectedText)
			}
		})
	}
}
