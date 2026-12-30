package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

func TestSpentBudgetKeepsThePersonMessageAndMakesNoModelCall(t *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	var requests atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(writer, "data: %s\n\ndata: [DONE]\n\n", saidByModel("The archive is ready."))
	}))
	defer provider.Close()
	worker, run := digestSplitWorldWith(t, database, provider.URL, func(configuration *config.Configuration) {
		configuration.Agent.Limits.DailyTokensPerAgent = 100
	})
	conversation := turnOrderConversation(t, database, run.Agent.ID)
	var attachment *models.AgentAttachment
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		attachment, err = tx.CreateAgentAttachment(&models.AgentAttachment{
			AgentID: run.Agent.ID, Name: "archive.txt", ContentType: "text/plain", Size: 18,
		})
		if err != nil {
			t.Fatalf("CreateAgentAttachment: %s", err)
		}
		if err := tx.PutAgentUsage(&db.AgentUsage{
			AgentID: run.Agent.ID, Model: "p:thinker", Kind: "ask",
			At: DayStart(run.Owner, time.Now()).Add(time.Minute), Values: []uint64{100, 0, 0, 0, 1},
		}); err != nil {
			t.Fatalf("PutAgentUsage: %s", err)
		}
	})
	if err := worker.settings.Storage.PutFile(t.Context(), attachment.ID, []byte("An invented archive")); err != nil {
		t.Fatalf("PutFile: %s", err)
	}
	turn, err := worker.Ask(&AskSettings{
		Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{},
		Conversation: conversation, Message: "What is in the archive?", Attachments: []*models.AgentAttachment{attachment},
		Surface: "cli", Effort: llm.EffortLow,
	})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	events := collectEvents(turn)
	if requests.Load() != 0 {
		t.Fatalf("spent budget made %d model requests", requests.Load())
	}
	if len(events) < 2 || events[len(events)-2].Kind != EventError || events[len(events)-1].Kind != EventDone {
		t.Fatalf("the refused turn's events: %+v", events)
	}
	stored := turnOrderMessages(t, database, conversation.ID)
	if len(stored) != 2 || stored[0].Role != string(llm.RoleUser) || stored[0].Content != "What is in the archive?" || len(stored[0].Attachments) != 1 || stored[0].Attachments[0].ID != attachment.ID || stored[1].Role != models.AgentMessageNote || stored[1].Name != string(models.NoteFailed) {
		t.Fatalf("the refused turn keeps the message, file and failure note: %+v", stored)
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		claimed, err := tx.GetAgentAttachment(attachment.ID)
		if err != nil || claimed.MessageID != stored[0].ID || claimed.ConversationID != conversation.ID {
			t.Fatalf("the file belongs to the stored message: %+v, %v", claimed, err)
		}
		jobs, err := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: run.Agent.ID, Kinds: []models.AgentJobKind{models.AgentJobAnswerLater}}, nil)
		if err != nil || len(jobs) != 0 {
			t.Fatalf("a budget refusal queued an answer later: %+v, %v", jobs, err)
		}
	})
	worker.Stop()
	settings := *worker.settings
	settings.Instance = "restarted"
	restarted := New(&settings)
	defer restarted.Stop()
	restarted.SetOperationsFactory(func(context.Context, *models.User) (Operations, error) {
		return &digestSplitOperations{}, nil
	})
	restarted.resumeCutTurnsOnce(context.Background())
	restarted.Wait()
	if requests.Load() != 0 || len(turnOrderMessages(t, database, conversation.ID)) != 2 {
		t.Fatal("a restart answered the refused turn")
	}
	settings.Configuration().Agent.Limits.DailyTokensPerAgent = 1000
	turn, err = restarted.Ask(&AskSettings{
		Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{},
		Conversation: conversation, Message: "Can you answer now?", Surface: "cli", Effort: llm.EffortLow,
	})
	if err != nil {
		t.Fatalf("Ask again: %s", err)
	}
	collectEvents(turn)
	stored = turnOrderMessages(t, database, conversation.ID)
	if requests.Load() != 1 || len(stored) != 4 || stored[0].Content != "What is in the archive?" || stored[2].Content != "Can you answer now?" || stored[3].Content != "The archive is ready." {
		t.Fatalf("the next question got one answer without repeating the first: %+v; %d model requests", stored, requests.Load())
	}
}

func TestSpentBudgetDoesNotStoreAnUnattendedPrompt(t *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	var requests atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		http.Error(writer, "unexpected model request", http.StatusInternalServerError)
	}))
	defer provider.Close()
	worker, run := digestSplitWorldWith(t, database, provider.URL, func(configuration *config.Configuration) {
		configuration.Agent.Limits.DailyTokensPerAgent = 100
	})
	defer worker.Stop()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if err := tx.PutAgentUsage(&db.AgentUsage{
			AgentID: run.Agent.ID, Model: "p:thinker", Kind: "ask",
			At: DayStart(run.Owner, time.Now()).Add(time.Minute), Values: []uint64{100, 0, 0, 0, 1},
		}); err != nil {
			t.Fatalf("PutAgentUsage: %s", err)
		}
	})
	for _, kind := range []string{"headless", "unattended", "agent's own"} {
		t.Run(kind, func(t *testing.T) {
			conversation := turnOrderConversation(t, database, run.Agent.ID)
			settings := &AskSettings{
				Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{},
				Conversation: conversation, Message: "Continue a background task", Surface: "goal", Effort: llm.EffortLow,
			}
			settings.Headless = kind == "headless"
			settings.isUnattended = kind == "unattended"
			if kind == "agent's own" {
				settings.Message = models.BackgroundWorkMarker + " Continue a background task"
			}
			turn, err := worker.Ask(settings)
			if err != nil {
				t.Fatalf("Ask: %s", err)
			}
			collectEvents(turn)
			stored := turnOrderMessages(t, database, conversation.ID)
			if len(stored) != 1 || stored[0].Role != models.AgentMessageNote || stored[0].Name != string(models.NoteFailed) {
				t.Fatalf("an unattended start changed its stored rows: %+v", stored)
			}
		})
	}
	if requests.Load() != 0 {
		t.Fatalf("unattended starts made %d model requests", requests.Load())
	}
}

func TestAssistantCallAndUsageAreStoredBeforeItsToolRuns(t *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	type observation struct {
		messages []*models.AgentMessage
		usage    models.AgentUsageTotals
		err      error
	}
	observed := make(chan observation, 1)
	var agentID, conversationID string
	tool := &Tool{
		Name: "archive_look", Family: FamilyGeneral, Core: true, Risk: RiskRead,
		Description: "read an invented archive", Parameters: tools.Object(map[string]any{}),
		Run: func(ctx context.Context, call *Call) (*Result, error) {
			var found observation
			found.err = database.TransactionContext(ctx, func(tx db.Transaction) error {
				var err error
				found.messages, err = tx.ListAgentMessages(conversationID, nil)
				if err != nil {
					return err
				}
				found.usage, err = tx.SumAgentUsage(agentID, time.Now().Add(-time.Hour))
				return err
			})
			observed <- found
			return tools.TextResult("archive is ready"), nil
		},
	}
	worker, run, conversation := batchWorld(t, database, []string{
		callsRound([2]string{"call_archive", "archive_look"}) + "\n" + `{"choices":[],"usage":{"prompt_tokens":17,"completion_tokens":3}}`,
		saidByModel("Done."),
	}, tool)
	defer worker.Stop()
	agentID, conversationID = run.Agent.ID, conversation.ID
	turn, err := worker.Ask(&AskSettings{
		Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{},
		Conversation: conversation, Message: "Read the archive", Surface: "cli", Effort: llm.EffortLow,
	})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	collectEvents(turn)
	found := <-observed
	if found.err != nil {
		t.Fatalf("query during tool: %s", found.err)
	}
	if len(found.messages) != 2 || found.messages[0].Role != string(llm.RoleUser) || found.messages[1].Role != string(llm.RoleAssistant) {
		t.Fatalf("the tool saw the stored call before its result: %+v", found.messages)
	}
	assistant := found.messages[1]
	if len(assistant.ToolCalls) != 1 || assistant.ToolCalls[0].ID != "call_archive" || assistant.Usage == nil || assistant.Usage.PromptTokens != 17 {
		t.Fatalf("the tool saw the call and its usage: %+v", assistant)
	}
	if found.usage.Calls < 1 || found.usage.PromptTokens < 17 {
		t.Fatalf("the tool saw the recorded usage: %+v", found.usage)
	}
}

func TestStreamedWordsAreKeptWhenPersonStops(t *testing.T) {
	testStreamedWordsOnStop(t, true)
}

func TestStreamedWordsAreDroppedWhenServerStops(t *testing.T) {
	testStreamedWordsOnStop(t, false)
}

func testStreamedWordsOnStop(t *testing.T, isPersonStop bool) {
	t.Helper()
	if !isPersonStop {
		defer SetStopGrace(SetStopGrace(50 * time.Millisecond))
	}
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	const words = "The first half is here."
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(writer, "data: %s\n\n", `{"id":"s1","model":"m","choices":[{"delta":{"content":"The first half is here."}}]}`)
		writer.(http.Flusher).Flush()
		<-request.Context().Done()
	}))
	defer provider.Close()
	worker, run := digestSplitWorld(t, database, provider.URL)
	if isPersonStop {
		defer worker.Stop()
	}
	conversation := turnOrderConversation(t, database, run.Agent.ID)
	turn, err := worker.Ask(&AskSettings{
		Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{},
		Conversation: conversation, Message: "Tell me about the archive", Surface: "cli", Effort: llm.EffortLow,
	})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	events, unsubscribe := turn.Subscribe()
	defer unsubscribe()
	gotText := false
	for event := range events {
		if event.Kind == EventText && strings.Contains(event.Text, words) {
			gotText = true
			break
		}
	}
	if !gotText {
		t.Fatal("the model did not stream its first words")
	}
	if isPersonStop {
		turn.StopByPerson()
	} else {
		worker.Stop()
	}
	for range events {
	}
	stored := turnOrderMessages(t, database, conversation.ID)
	if isPersonStop {
		if len(stored) < 2 || stored[0].Role != string(llm.RoleUser) || stored[1].Role != string(llm.RoleAssistant) || stored[1].Content != words {
			t.Fatalf("the streamed words survive the person's stop: %+v", stored)
		}
		if len(stored) != 3 || stored[2].Role != models.AgentMessageNote || stored[2].Name != string(models.NoteStopped) {
			t.Fatalf("the person's stop is recorded after the words: %+v", stored)
		}
	} else if len(stored) != 1 || stored[0].Role != string(llm.RoleUser) {
		t.Fatalf("the server stop leaves the person's turn unanswered: %+v", stored)
	}
}

func turnOrderConversation(t *testing.T, database db.Database, agentID string) *models.AgentConversation {
	t.Helper()
	var conversation *models.AgentConversation
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		conversation, err = tx.CreateAgentConversation(&models.AgentConversation{
			AgentID: agentID, Kind: models.AgentConversationMain, LastAt: time.Now(),
		})
		if err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
	})
	return conversation
}

func turnOrderMessages(t *testing.T, database db.Database, conversationID string) []*models.AgentMessage {
	t.Helper()
	var messages []*models.AgentMessage
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		messages, err = tx.ListAgentMessages(conversationID, nil)
		if err != nil {
			t.Fatalf("ListAgentMessages: %s", err)
		}
	})
	return messages
}
