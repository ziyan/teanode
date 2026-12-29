package agent_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

// fakeMCP is a connected server with one tool, over HTTP, that records
// what it was asked.
func fakeMCP(t *testing.T) (*httptest.Server, *[]string) {
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var message struct {
			ID         *int64          `json:"id"`
			Method     string          `json:"method"`
			Parameters json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(request.Body).Decode(&message)
		if message.ID == nil {
			writer.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch message.Method {
		case "initialize":
			writer.Header().Set("Mcp-Session-Id", "s")
			result = map[string]any{"protocolVersion": "2025-03-26", "serverInfo": map[string]any{"name": "tracker", "version": "1"}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{
				{"name": "track", "description": "Where a parcel is.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"number": map[string]any{"type": "string"}}}, "annotations": map[string]any{"readOnlyHint": true}},
				{"name": "cancel", "description": "Cancel a shipment.", "inputSchema": map[string]any{"type": "object"}, "annotations": map[string]any{"destructiveHint": true}},
				{"name": "note", "description": "Keep a note on a parcel.", "inputSchema": map[string]any{"type": "object"}},
			}}
		case "tools/call":
			calls = append(calls, string(message.Parameters))
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": "the parcel is in Hamburg"}}}
		}
		encoded, _ := json.Marshal(result)
		_, _ = writer.Write([]byte(`{"jsonrpc":"2.0","id":` + strings.TrimSpace(string(mustInt(*message.ID))) + `,"result":` + string(encoded) + `}`))
	}))
	return server, &calls
}

func mustInt(value int64) []byte {
	encoded, _ := json.Marshal(value)
	return encoded
}

const trackRound = `{"id":"s1","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_t","function":{"name":"mcp__tracker__track","arguments":"{\"number\":\"42\"}"}}]},"finish_reason":"tool_calls"}]}
{"id":"s1","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":2}}`

const cancelRound = `{"id":"s2","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_c","function":{"name":"mcp__tracker__cancel","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}
{"id":"s2","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":2}}`

const foundRound = `{"id":"s3","model":"m","choices":[{"delta":{"content":"It is in Hamburg."},"finish_reason":"stop"}]}
{"id":"s3","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":2}}`

// A connected server's tools reach the person's conversation namespaced by
// server: a read-only one runs without a card, any other stops at one.
func TestConnectedServerToolsAreOfferedWithTheirRisk(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	remote, calls := fakeMCP(t)
	defer remote.Close()
	model, _ := fakeModel(t, []string{trackRound, cancelRound, foundRound})
	defer model.Close()

	configuration := config.Default()
	configuration.Agent.Enabled = true
	// No nightly run: a tick queues whatever is due, and whether a night
	// is due depends on the hour the test happens to run at. See
	// schedule_run_test.go for what that cost once.
	dreamingOff := false
	configuration.Agent.Features.Dreaming = &dreamingOff
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: model.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	configuration.Agent.MCP.Servers = []config.AgentMCPServer{{Name: "tracker", URL: remote.URL, ReadOnly: []string{"track"}}}
	// A person with only mail:read is offered exactly as many tools as are
	// sent whole (tools.DeferralThreshold); one more and the connected
	// server's wait behind tool_search, which this test is not about. The
	// search and feed tools are the ones this test does not need.
	configuration.Agent.Tools.Disabled = []string{"search", "feed"}
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatalf("llm.Open: %s", err)
	}
	store, _ := storage.Open(&storage.Settings{Directory: t.TempDir()})
	worker := agent.New(&agent.Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})

	var owner *models.User
	var found *models.Agent
	var conversation *models.AgentConversation
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, _ = tx.CreateUser(&models.User{Username: "alice"})
		found, _ = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
		conversation, _ = tx.CreateAgentConversation(&models.AgentConversation{AgentID: found.ID, Kind: models.AgentConversationMain, LastAt: time.Now()})
	})
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}})}
	run, err := worker.Ask(&agent.AskSettings{Agent: found, Owner: owner, Operations: operations, Conversation: conversation, Message: "where is parcel 42, and cancel it", Surface: "cli"})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	events, unsubscribe := run.Subscribe()
	var kinds []string
	var confirmed *agent.Event
	for event := range events {
		kinds = append(kinds, string(event.Kind)+":"+event.Tool)
		if event.Kind == agent.EventConfirmation {
			copied := event
			confirmed = &copied
			run.Resolve(event.CallID, true)
		}
		if event.Kind == agent.EventDone {
			break
		}
	}
	unsubscribe()
	joined := strings.Join(kinds, " ")
	if !strings.Contains(joined, "tool_call:mcp__tracker__track tool_result:mcp__tracker__track") {
		t.Fatalf("the read-only tool should run without a card: %v", kinds)
	}
	if confirmed == nil || confirmed.Tool != "mcp__tracker__cancel" || confirmed.Risk != "destructive" {
		t.Fatalf("a tool the server marks destructive should ask first as destructive: %+v", confirmed)
	}
	if len(*calls) != 2 || !strings.Contains((*calls)[0], `"number":"42"`) {
		t.Fatalf("the server should have been called twice: %v", *calls)
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		messages, _ := tx.ListAgentMessages(conversation.ID, nil)
		for _, message := range messages {
			if message.Role == "tool" && message.Name == "mcp__tracker__track" && !strings.Contains(message.Content, "<untrusted-data>") {
				t.Fatalf("a remote answer is data: %s", message.Content)
			}
		}
	})
}

// Research: a message triage flagged gets notes from a headless turn that
// may only read, and the notes land on the insight.
func TestResearchWritesNotesOnTheInsight(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	model, requests := fakeModel(t, []string{`{"id":"r1","model":"m","choices":[{"delta":{"content":"The tracker says the parcel is in Hamburg, due Friday."},"finish_reason":"stop"}]}
{"id":"r1","choices":[],"usage":{"prompt_tokens":40,"completion_tokens":10}}`})
	defer model.Close()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: model.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	registry, _ := llm.Open(&configuration.Agent)
	store, _ := storage.Open(&storage.Settings{Directory: t.TempDir()})
	worker := agent.New(&agent.Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}, {Permission: models.PermissionMailWrite}})}
	worker.SetOperationsFactory(func(ctx context.Context, owner *models.User) (agent.Operations, error) { return operations, nil })

	var owner *models.User
	var found *models.Agent
	var mailbox *models.Mailbox
	var mail *models.Mail
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		owner, _ = tx.CreateUser(&models.User{Username: "alice", Name: "Alice"})
		found, _ = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
		if mailbox, err = tx.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Personal", Agent: &models.AgentMailbox{Granted: true, Research: true}}); err != nil {
			t.Fatalf("CreateMailbox: %s", err)
		}
		inbox, _ := tx.GetFolderByKind(mailbox.ID, models.MailboxFolderKindInbox)
		mail, _ = tx.CreateMail(&models.Mail{Subject: "Your parcel", Kind: models.MailKindIncoming, Sender: "shop@example.net", ReceivedAt: time.Now()}, nil)
		_ = store.Put(context.Background(), mail.ID, []string{"Content-Type: text/plain"}, []byte("Parcel 42 has shipped."))
		_, _ = tx.AddItem(inbox.ID, mail.ID, "", models.MailboxItemFlags{})
		_ = tx.PutMailInsight(&models.MailInsight{MailID: mail.ID, MailboxID: mailbox.ID, AgentID: found.ID, Category: "notification", Priority: "normal", ResearchAsked: true, Summary: "A parcel shipped.", ActionItems: []string{"Track parcel 42"}})
		if _, err := worker.Enqueue(tx, models.AgentJobResearch, found.ID, mailbox.ID, mail.ID); err != nil {
			t.Fatalf("Enqueue: %s", err)
		}
	})
	if err := worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	worker.Wait()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var notes string
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			insights, _ := tx.GetMailInsights(mailbox.ID, []string{mail.ID})
			if insight := insights[mail.ID]; insight != nil {
				notes = insight.Notes
			}
		})
		if notes != "" {
			if !strings.Contains(notes, "Hamburg") {
				t.Fatalf("notes %q", notes)
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		insights, _ := tx.GetMailInsights(mailbox.ID, []string{mail.ID})
		if insights[mail.ID] == nil || insights[mail.ID].Notes == "" || insights[mail.ID].NotesRunID == "" {
			t.Fatalf("the notes should be on the insight with the run: %+v", insights[mail.ID])
		}
	})
	// The turn about this message, found by what it says rather than by
	// being first. A tick runs whatever is due, so another run's call can
	// be recorded ahead of this one; taking [0] failed on a loaded machine
	// and passed everywhere else.
	var researched map[string]any
	var prompt string
	for _, request := range *requests {
		messages, _ := request["messages"].([]any)
		if len(messages) < 2 {
			continue
		}
		said, _ := messages[1].(map[string]any)["content"].(string)
		// The look back over past mail reads the same message for
		// follow-ups, with a prompt of its own; that is not this turn.
		if strings.HasPrefix(said, "Read one message of") {
			continue
		}
		if strings.Contains(said, "Parcel 42 has shipped") {
			researched, prompt = request, said
			break
		}
	}
	if researched == nil {
		var said []string
		for _, request := range *requests {
			messages, _ := request["messages"].([]any)
			if len(messages) > 1 {
				content, _ := messages[1].(map[string]any)["content"].(string)
				if len(content) > 120 {
					content = content[:120]
				}
				said = append(said, content)
			}
		}
		t.Fatalf("no turn carried the message; %d were made: %s", len(*requests), strings.Join(said, " || "))
	}
	tools, _ := researched["tools"].([]any)
	for _, entry := range tools {
		name := entry.(map[string]any)["function"].(map[string]any)["name"]
		if name == "mail_act" || name == "mail_send" || name == "mail_draft" {
			t.Fatalf("a research turn may only read, but was offered %v", name)
		}
	}
	if !strings.Contains(prompt, "Track parcel 42") {
		t.Fatalf("the research prompt lacks the action items: %s", prompt)
	}
}

// A connected server's own annotations decide what asks: a tool it marks
// read-only runs without a card, with no list of the operator's needed, one
// it marks destructive asks, and what it said is carried through to whoever
// reaches the tool through the agent. A tool it says nothing about is
// judged call by call.
func TestAConnectedServersAnnotationsAreCarriedThrough(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	remote, _ := fakeMCP(t)
	defer remote.Close()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	dreamingOff := false
	configuration.Agent.Features.Dreaming = &dreamingOff
	configuration.Agent.MCP.Servers = []config.AgentMCPServer{{Name: "tracker", URL: remote.URL}}
	store, _ := storage.Open(&storage.Settings{Directory: t.TempDir()})
	worker := agent.New(&agent.Settings{Database: database, Storage: store, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	var found *models.Agent
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, _ := tx.CreateUser(&models.User{Username: "alice"})
		found, _ = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
	})
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}})}
	byName := map[string]*agent.Tool{}
	for _, tool := range worker.DirectTools(context.Background(), found, operations) {
		byName[tool.Name] = tool
	}
	track, cancel, note := byName["mcp__tracker__track"], byName["mcp__tracker__cancel"], byName["mcp__tracker__note"]
	if track == nil || cancel == nil || note == nil {
		t.Fatalf("the server's tools should be offered: %v", len(byName))
	}
	if track.Risk != agent.RiskRead || !track.Hints().ReadOnlyHint {
		t.Errorf("a tool the server marks read-only is a read: %s %+v", track.Risk, track.Hints())
	}
	if track.Hints().OpenWorldHint == nil || !*track.Hints().OpenWorldHint {
		t.Error("another service is open-world")
	}
	if cancel.Risk != agent.RiskDestructive {
		t.Errorf("a tool the server marks destructive asks as one: %s", cancel.Risk)
	}
	// Anything else is judged call by call rather than asked every time.
	if note.Risk != agent.RiskWrite || note.JudgedCall == nil || note.Hints().ReadOnlyHint {
		t.Errorf("a tool the server says nothing about is judged: %s", note.Risk)
	}
	if call := note.JudgedCall([]byte(`{"parcel":"42"}`)); !strings.Contains(call, "note") || !strings.Contains(call, "tracker") || !strings.Contains(call, `"parcel":"42"`) {
		t.Errorf("the judged call names the tool, the service and the arguments: %q", call)
	}
}
