package agent

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A spoken turn is offered end_call and may hang up, which ends the turn,
// but not after a question; a typed one is not offered it. A spoken turn
// marks its conversation as talked in, so a turn the agent wakes into
// minutes later is worded to be read aloud, and one in a conversation nobody
// spoke in is not.
func TestASpokenTurnCanEndTheCallAndAWokenTurnAfterItIsReadAloud(t *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	var mutex sync.Mutex
	var toolNames [][]string
	var systemTexts []string
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		if answerReactionChoice(writer, raw) {
			return
		}
		var body struct {
			Stream   bool `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		_ = json.Unmarshal(raw, &body)
		if !body.Stream {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{}"},"finish_reason":"stop"}],"usage":{}}`))
			return
		}
		names := []string{}
		for _, tool := range body.Tools {
			names = append(names, tool.Function.Name)
		}
		var system strings.Builder
		hasToolResult := false
		for _, message := range body.Messages {
			if message.Role == "system" {
				text, _ := json.Marshal(message.Content)
				system.Write(text)
			}
			// Only a result since the person's latest words counts: the
			// history can carry the calls of an earlier turn.
			if message.Role == "user" {
				hasToolResult = false
			}
			if message.Role == "tool" {
				hasToolResult = true
			}
		}
		func() {
			mutex.Lock()
			defer mutex.Unlock()
			toolNames = append(toolNames, names)
			systemTexts = append(systemTexts, system.String())
		}()
		writer.Header().Set("Content-Type", "text/event-stream")
		isOffered := false
		for _, name := range names {
			isOffered = isOffered || name == endCallToolName
		}
		if isOffered && !hasToolResult {
			_, _ = writer.Write([]byte("data: " + `{"id":"s1","model":"m","choices":[{"delta":{"content":"Bye for now.","tool_calls":[{"index":0,"id":"call_1","function":{"name":"end_call","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}` + "\n\ndata: [DONE]\n\n"))
			return
		}
		_, _ = writer.Write([]byte("data: " + `{"id":"s2","model":"m","choices":[{"delta":{"content":"Done."},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":3}}` + "\n\ndata: [DONE]\n\n"))
	}))
	defer provider.Close()

	worker, run := digestSplitWorldWith(t, database, provider.URL, func(configuration *config.Configuration) {
		configuration.Agent.Voice = config.AgentVoice{Enabled: true}
	})
	var spoken, typed, asked *models.AgentConversation
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if spoken, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: run.Agent.ID, Kind: models.AgentConversationMain, LastAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if typed, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: run.Agent.ID, Kind: models.AgentConversationNamed, Title: "typed", LastAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if asked, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: run.Agent.ID, Kind: models.AgentConversationNamed, Title: "asked", LastAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	})
	askSaying := func(conversation *models.AgentConversation, surfaceName, message string) {
		t.Helper()
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			found, err := tx.GetAgentConversation(conversation.ID)
			if err != nil {
				t.Fatal(err)
			}
			conversation = found
		})
		turn, err := worker.Ask(&AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{}, Conversation: conversation, Message: message, Surface: surfaceName})
		if err != nil {
			t.Fatalf("Ask: %s", err)
		}
		<-turn.done
	}
	ask := func(conversation *models.AgentConversation, surfaceName string) {
		t.Helper()
		askSaying(conversation, surfaceName, "that's all, thanks")
	}
	isOffered := func(names []string) bool {
		for _, name := range names {
			if name == endCallToolName {
				return true
			}
		}
		return false
	}

	ask(spoken, "ios_voice")
	if len(toolNames) != 1 || !isOffered(toolNames[0]) {
		t.Fatalf("a spoken turn was not offered end_call, or was asked again after hanging up: %v", toolNames)
	}
	// A question is never a goodbye: the hang-up is refused and the turn
	// goes on to answer it.
	roundsBefore := len(toolNames)
	askSaying(asked, "ios_voice", "what is the weather today?")
	if len(toolNames)-roundsBefore != 2 {
		t.Fatalf("a call was ended after a question: %d rounds", len(toolNames)-roundsBefore)
	}
	ask(typed, "drawer")
	if isOffered(toolNames[len(toolNames)-1]) {
		t.Fatalf("a typed turn was offered end_call")
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		found, err := tx.GetAgentConversation(spoken.ID)
		if err != nil || found.LastSpokenAt == nil || time.Since(*found.LastSpokenAt) > time.Minute {
			t.Fatalf("the spoken conversation was not marked: %+v %v", found, err)
		}
		other, err := tx.GetAgentConversation(typed.ID)
		if err != nil || other.LastSpokenAt != nil {
			t.Fatalf("a typed conversation was marked as spoken in")
		}
	})

	const readAloud = "talking with you on a call in this conversation a few minutes ago"
	ask(spoken, backgroundSurface)
	if last := systemTexts[len(systemTexts)-1]; !strings.Contains(last, readAloud) || !strings.Contains(last, "listening, not reading") {
		t.Fatalf("a woken turn after a call is not worded for the ear")
	}
	if isOffered(toolNames[len(toolNames)-1]) {
		t.Fatalf("a woken turn was offered end_call")
	}
	ask(typed, backgroundSurface)
	if strings.Contains(systemTexts[len(systemTexts)-1], readAloud) {
		t.Fatalf("a woken turn nobody spoke before is worded as read aloud")
	}
}

// A spoken conversation is spoken lately for a quarter of an hour.
func TestSpokenLatelyLastsAQuarterOfAnHour(t *testing.T) {
	t.Parallel()
	now := time.Now()
	spokenAt := now.Add(-14 * time.Minute)
	if !wasSpokenLately(&models.AgentConversation{LastSpokenAt: &spokenAt}, now) {
		t.Fatalf("fourteen minutes ago is not lately")
	}
	spokenAt = now.Add(-16 * time.Minute)
	if wasSpokenLately(&models.AgentConversation{LastSpokenAt: &spokenAt}, now) || wasSpokenLately(&models.AgentConversation{}, now) || wasSpokenLately(nil, now) {
		t.Fatalf("not lately is lately")
	}
}
