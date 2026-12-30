package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

func TestARestartFinishesAStreamCutByTheServer(t *testing.T) {
	for _, hasTool := range []bool{false, true} {
		name := "without a tool"
		if hasTool {
			name = "after a tool result"
		}
		t.Run(name, func(t *testing.T) {
			database, closeDatabase := dbtest.AcquireDatabase(t)
			defer closeDatabase()
			var modelRequests atomic.Int32
			finalRequest := make(chan []byte, 1)
			provider := stoppedStreamProvider(hasTool, &modelRequests, finalRequest)
			defer provider.Close()
			worker, run := digestSplitWorld(t, database, provider.URL)
			conversation := turnOrderConversation(t, database, run.Agent.ID)
			var toolRuns atomic.Int32
			var tool *Tool
			if hasTool {
				tool = &Tool{
					Name: "archive_look", Family: FamilyGeneral, Core: true, Risk: RiskRead,
					Description: "read an invented archive", Parameters: tools.Object(map[string]any{}),
					Run: func(ctx context.Context, call *Call) (*Result, error) {
						toolRuns.Add(1)
						return tools.TextResult("the archive has one page"), nil
					},
				}
				worker.catalog.Register(tool)
			}
			turn, err := worker.Ask(&AskSettings{
				Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{},
				Conversation: conversation, Message: "Read the archive", Surface: "drawer", Effort: llm.EffortLow,
			})
			if err != nil {
				t.Fatalf("Ask: %s", err)
			}
			events, unsubscribe := turn.Subscribe()
			defer unsubscribe()
			gotPartial := false
			for event := range events {
				if event.Kind == EventText && event.Text == "The unfinished half." {
					gotPartial = true
					break
				}
			}
			if !gotPartial {
				t.Fatal("the first turn did not stream its partial words")
			}
			previousGrace := SetStopGrace(50 * time.Millisecond)
			defer SetStopGrace(previousGrace)
			worker.Stop()
			for range events {
			}
			before := turnOrderMessages(t, database, conversation.ID)
			wantBefore := 1
			if hasTool {
				wantBefore = 3
			}
			if len(before) != wantBefore || before[0].Role != string(llm.RoleUser) {
				t.Fatalf("the cut turn's stored rows: %+v", before)
			}
			if hasTool && (before[1].Role != string(llm.RoleAssistant) || len(before[1].ToolCalls) != 1 || before[2].Role != string(llm.RoleTool)) {
				t.Fatalf("the completed call remains stored: %+v", before)
			}
			settings := *worker.settings
			settings.Instance = "restarted"
			restarted := New(&settings)
			defer restarted.Stop()
			restarted.SetOperationsFactory(func(context.Context, *models.User) (Operations, error) {
				return &digestSplitOperations{}, nil
			})
			if tool != nil {
				restarted.catalog.Register(tool)
			}
			restarted.resumeCutTurnsOnce(context.Background())
			restarted.Wait()
			after := turnOrderMessages(t, database, conversation.ID)
			if len(after) != wantBefore+2 || after[wantBefore].Role != string(llm.RoleUser) || !strings.HasPrefix(after[wantBefore].Content, models.RestartResumeMarker) || after[wantBefore+1].Role != string(llm.RoleAssistant) || after[wantBefore+1].Content != "The whole answer." {
				t.Fatalf("the restarted turn finishes once: %+v", after)
			}
			for _, message := range after {
				if strings.Contains(message.Content, "The unfinished half.") {
					t.Fatalf("the half answer was kept: %+v", after)
				}
			}
			wantRequests := int32(2)
			if hasTool {
				wantRequests = 3
			}
			if modelRequests.Load() != wantRequests {
				t.Fatalf("model requests: %d, want %d", modelRequests.Load(), wantRequests)
			}
			if hasTool {
				if toolRuns.Load() != 1 {
					t.Fatalf("completed tool ran %d times", toolRuns.Load())
				}
				if request := <-finalRequest; !bytes.Contains(request, []byte(`"role":"tool"`)) || !bytes.Contains(request, []byte("the archive has one page")) {
					t.Fatalf("the resumed model did not read the stored tool result: %s", request)
				}
			}
		})
	}
}

func TestAnAnswerAfterALimitIsStillWaitingWhenItsStreamIsCut(t *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	var modelRequests atomic.Int32
	provider := stoppedStreamProvider(false, &modelRequests, make(chan []byte, 1))
	defer provider.Close()
	worker, run := digestSplitWorld(t, database, provider.URL)
	defer worker.Stop()
	conversation := turnOrderConversation(t, database, run.Agent.ID)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if _, err := tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: string(llm.RoleUser), Content: "Read the archive"}); err != nil {
			t.Fatalf("AppendAgentMessage: %s", err)
		}
	})
	turn, err := worker.Ask(&AskSettings{
		Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{},
		Conversation: conversation, Message: answerLaterMessage, Surface: answerLaterSurface, Effort: llm.EffortLow,
	})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	events, unsubscribe := turn.Subscribe()
	defer unsubscribe()
	gotPartial := false
	for event := range events {
		if event.Kind == EventText && event.Text == "The unfinished half." {
			gotPartial = true
			break
		}
	}
	if !gotPartial {
		t.Fatal("the answer after a limit did not stream")
	}
	turn.Stop()
	for range events {
	}
	var waiting *waitingAnswer
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		waiting, err = findWaitingAnswer(tx, conversation)
		if err != nil {
			t.Fatalf("findWaitingAnswer: %s", err)
		}
	})
	if waiting == nil {
		t.Fatal("the interrupted answer still waits for the model's allowance")
	}
	for _, message := range turnOrderMessages(t, database, conversation.ID) {
		if strings.Contains(message.Content, "The unfinished half.") {
			t.Fatal("the half answer made the waiting question look answered")
		}
	}
}

func stoppedStreamProvider(hasTool bool, modelRequests *atomic.Int32, finalRequest chan<- []byte) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		if answerReactionChoice(writer, body) {
			return
		}
		index := modelRequests.Add(1)
		writer.Header().Set("Content-Type", "text/event-stream")
		if hasTool && index == 1 {
			for _, line := range strings.Split(callsRound([2]string{"call_archive", "archive_look"}), "\n") {
				_, _ = fmt.Fprintf(writer, "data: %s\n\n", line)
			}
			_, _ = fmt.Fprint(writer, "data: [DONE]\n\n")
			return
		}
		partialAt := int32(1)
		if hasTool {
			partialAt = 2
		}
		if index == partialAt {
			_, _ = fmt.Fprint(writer, `data: {"id":"s1","model":"m","choices":[{"delta":{"content":"The unfinished half."}}]}`+"\n\n")
			writer.(http.Flusher).Flush()
			<-request.Context().Done()
			return
		}
		finalRequest <- body
		_, _ = fmt.Fprint(writer, `data: {"id":"s2","model":"m","choices":[{"delta":{"content":"The whole answer."},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
}
