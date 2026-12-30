package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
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

// compactingModel answers a compaction turn with the note and any other
// round with the answer, and keeps what it was sent. Its model list gives
// the window as contextLength, or leaves it out when that is zero.
//
// Writing the note is a turn of the loop in its own right now, so which
// call this is cannot be told from how many came before it: the older
// conversation is read in as many parts as it takes. sent reads the
// requests so far under the lock that records them: a quiet compaction may
// still be asking while a test reads.
func compactingModel(note, answer string, contextLength int) (server *httptest.Server, sent func() []map[string]any) {
	var requests []map[string]any
	var mutex sync.Mutex
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet && strings.HasSuffix(request.URL.Path, "/models") {
			writer.Header().Set("Content-Type", "application/json")
			if contextLength > 0 {
				_, _ = fmt.Fprintf(writer, `{"data":[{"id":"thinker","context_length":%d}]}`, contextLength)
			} else {
				_, _ = fmt.Fprint(writer, `{"data":[{"id":"thinker"}]}`)
			}
			return
		}
		var body map[string]any
		_ = json.NewDecoder(request.Body).Decode(&body)
		func() {
			mutex.Lock()
			defer mutex.Unlock()
			requests = append(requests, body)
		}()
		said := answer
		if strings.Contains(lastThingAsked(body), "Write a note that stands in for it") {
			said = note
		}
		content, _ := json.Marshal(said)
		if stream, _ := body["stream"].(bool); !stream {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(writer,
				`{"id":"d","model":"m","choices":[{"message":{"role":"assistant","content":%s},"finish_reason":"stop"}],"usage":{"prompt_tokens":50,"completion_tokens":10}}`,
				content)
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(writer,
			"data: {\"id\":\"s1\",\"model\":\"m\",\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":50,\"completion_tokens\":10}}\n\ndata: [DONE]\n\n",
			content)
	}))
	return server, func() []map[string]any {
		mutex.Lock()
		defer mutex.Unlock()
		return slices.Clone(requests)
	}
}

// lastThingAsked is the last message the person's side sent, which is
// where the prompt sits: the persona goes in front of it as a system
// message, so the last message of all is not it.
func lastThingAsked(body map[string]any) string {
	asked := ""
	messages, _ := body["messages"].([]any)
	for _, message := range messages {
		row, _ := message.(map[string]any)
		if row["role"] == "user" {
			asked = toString(row["content"])
		}
	}
	return asked
}

// A long conversation is compacted before the round: the model gets a
// note and the recent turns verbatim. The next turn gets the same note
// and the same tail, not the note alone, and does not compact again.
// longConversation is an agent whose main conversation holds thirty long
// exchanges, well past what a round carries on a small window, talking to
// a model whose window is contextLength.
func longConversation(t *testing.T, note, answer string, contextLength int) (ask func(string), requests func() []map[string]any, notes func() int) {
	database, closeDatabase := dbtest.AcquireDatabase(t)
	t.Cleanup(closeDatabase)

	model, requests := compactingModel(note, answer, contextLength)
	t.Cleanup(model.Close)
	configuration := config.Default()
	configuration.Agent.Enabled = true
	// The night is not what this is about, and whether one is due depends
	// on the wall clock: the tick queued a dream in CI at one in the morning
	// and the test saw two jobs where it expected one.
	configuration.Agent.Features.Dreaming = new(bool)
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: model.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatalf("llm.Open: %s", err)
	}
	store, err := storage.Open(&storage.Settings{Directory: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.Open: %s", err)
	}
	worker := agent.New(&agent.Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	// Writing the note is a turn of its own, and a turn acts as the person.
	worker.SetOperationsFactory(func(context.Context, *models.User) (agent.Operations, error) {
		return &fakeOperations{permissions: models.NewEffectivePermissions(nil)}, nil
	})

	var owner *models.User
	var found *models.Agent
	var conversation *models.AgentConversation
	filler := strings.Repeat("The plumber's invoice, the mooring fee, the regatta on the 21st. ", 60)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if found, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: found.ID, Kind: models.AgentConversationMain, LastAt: time.Now()}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
		// Thirty exchanges of a few thousand characters each.
		for turn := 1; turn <= 30; turn++ {
			for _, message := range []*models.AgentMessage{
				{ConversationID: conversation.ID, Role: "user", Content: "turn " + strconv.Itoa(turn) + ": " + filler},
				{ConversationID: conversation.ID, Role: "assistant", Content: "reply " + strconv.Itoa(turn) + ": " + filler},
			} {
				if _, err := tx.AppendAgentMessage(message); err != nil {
					t.Fatalf("AppendAgentMessage: %s", err)
				}
			}
		}
	})
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}})}

	ask = func(message string) {
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			if conversation, err = tx.GetAgentConversation(conversation.ID); err != nil {
				t.Fatalf("GetAgentConversation: %s", err)
			}
		})
		run, err := worker.Ask(&agent.AskSettings{Agent: found, Owner: owner, Operations: operations, Conversation: conversation, Message: message, Surface: "cli"})
		if err != nil {
			t.Fatalf("Ask: %s", err)
		}
		for _, event := range collect(run) {
			if event.Kind == agent.EventError {
				t.Fatalf("the turn failed: %s", event.Error)
			}
		}
	}
	notes = func() int {
		count := 0
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			stored, _ := tx.ListAgentMessages(conversation.ID, nil)
			for _, message := range stored {
				if message.Role == "compaction" {
					count++
				}
			}
		})
		return count
	}
	return ask, requests, notes
}

func TestCompactionKeepsTheRecentTurns(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	const note = "Decided: the regatta is on the 21st. Open: what the mooring costs."
	const answered = "The invoice is [Invoice 42](mail:item1)."
	model, requests := compactingModel(note, answered, 0)
	defer model.Close()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	// The night is not what this is about, and whether one is due depends
	// on the wall clock: the tick queued a dream in CI at one in the morning
	// and the test saw two jobs where it expected one.
	configuration.Agent.Features.Dreaming = new(bool)
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: model.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatalf("llm.Open: %s", err)
	}
	store, err := storage.Open(&storage.Settings{Directory: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.Open: %s", err)
	}
	worker := agent.New(&agent.Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	// Writing the note is a turn of its own, and a turn acts as the person.
	worker.SetOperationsFactory(func(context.Context, *models.User) (agent.Operations, error) {
		return &fakeOperations{permissions: models.NewEffectivePermissions(nil)}, nil
	})

	var owner *models.User
	var found *models.Agent
	var conversation *models.AgentConversation
	filler := strings.Repeat("The plumber's invoice, the mooring fee, the regatta on the 21st. ", 60)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if found, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: found.ID, Kind: models.AgentConversationMain, LastAt: time.Now()}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
		// Thirty exchanges of a few thousand characters each: well past
		// what a round carries.
		for turn := 1; turn <= 30; turn++ {
			for _, message := range []*models.AgentMessage{
				{ConversationID: conversation.ID, Role: "user", Content: "turn " + strconv.Itoa(turn) + ": " + filler},
				{ConversationID: conversation.ID, Role: "assistant", Content: "reply " + strconv.Itoa(turn) + ": " + filler},
			} {
				if _, err := tx.AppendAgentMessage(message); err != nil {
					t.Fatalf("AppendAgentMessage: %s", err)
				}
			}
		}
	})
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}})}

	ask := func(message string) {
		run, err := worker.Ask(&agent.AskSettings{Agent: found, Owner: owner, Operations: operations, Conversation: conversation, Message: message, Surface: "cli"})
		if err != nil {
			t.Fatalf("Ask: %s", err)
		}
		for _, event := range collect(run) {
			if event.Kind == agent.EventError {
				t.Fatalf("the turn failed: %s", event.Error)
			}
		}
	}
	contents := func(request map[string]any) []string {
		var texts []string
		for _, message := range request["messages"].([]any) {
			texts = append(texts, strings.ToValidUTF8(strings.Join(strings.Fields(strings.TrimSpace(toString(message.(map[string]any)["content"]))), " "), ""))
		}
		return texts
	}
	has := func(texts []string, want string) bool {
		for _, text := range texts {
			if strings.Contains(text, want) {
				return true
			}
		}
		return false
	}
	// The round that carried a question, which is the turn itself rather
	// than one of the calls that wrote the note.
	roundAsking := func(question string) []string {
		for _, request := range requests() {
			if texts := contents(request); has(texts, question) {
				return texts
			}
		}
		t.Fatalf("no round carried %q; %d were asked", question, len(requests()))
		return nil
	}

	ask("and the regatta?")
	first := roundAsking("and the regatta?")
	if !strings.HasPrefix(first[1], "Note on the earlier conversation") {
		t.Fatalf("the round should open with the note after the conduct, got %q", first[1][:min(len(first[1]), 60)])
	}
	if !strings.Contains(first[1], note) {
		t.Fatalf("and carry what the note said, got %q", first[1])
	}
	if !has(first, "reply 30:") || has(first, "turn 3:") {
		t.Fatalf("the recent turns stay verbatim and the old ones go: %d messages", len(first))
	}
	if !has(first, "and the regatta?") {
		t.Fatal("the question itself is missing")
	}

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		compacted, _ := tx.GetAgentConversation(conversation.ID)
		if compacted.CompactedThrough == "" {
			t.Fatal("the conversation should record where the transcript resumes")
		}
		stored, _ := tx.ListAgentMessages(conversation.ID, nil)
		notes := 0
		for _, message := range stored {
			if message.Role == "compaction" {
				notes++
			}
			if message.ID == compacted.CompactedThrough && message.Role == "compaction" {
				t.Fatal("the resume point names the note itself, so the kept tail would be lost")
			}
		}
		if notes != 1 {
			t.Fatalf("one note expected, got %d", notes)
		}
		conversation = compacted
	})

	ask("and the mooring fee?")
	second := roundAsking("and the mooring fee?")
	if !strings.HasPrefix(second[1], "Note on the earlier conversation") {
		t.Fatal("the next turn should open with the note")
	}
	for _, want := range []string{"reply 30:", "and the regatta?", answered, "and the mooring fee?"} {
		if !has(second, want) {
			t.Fatalf("the next turn lost %q", want)
		}
	}
	if has(second, "turn 3:") {
		t.Fatal("the next turn replayed what the note stands in for")
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		stored, _ := tx.ListAgentMessages(conversation.ID, nil)
		notes := 0
		for _, message := range stored {
			if message.Role == "compaction" {
				notes++
			}
		}
		if notes != 1 {
			t.Fatalf("a conversation that fits is not compacted again, got %d notes", notes)
		}
	})
}

// A model that says its window is large carries the same conversation
// whole: the history is measured against the window, not a line drawn for
// a small model.
func TestLargeWindowIsNotCompactedEarly(t *testing.T) {
	t.Parallel()
	const answered = "The regatta is on the 21st."
	ask, requests, notes := longConversation(t, "a note that should not be written", answered, 400000)

	ask("and the regatta?")
	if count := notes(); count != 0 {
		t.Fatalf("a conversation that fits the window is not compacted, got %d notes", count)
	}
	carried := false
	for _, request := range requests() {
		for _, message := range request["messages"].([]any) {
			if strings.Contains(toString(message.(map[string]any)["content"]), "turn 1: ") {
				carried = true
			}
		}
	}
	if !carried {
		t.Fatal("the oldest turn should reach the model verbatim")
	}
}

func toString(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

// The soft limit is a size, whatever the window: a large window compacts at
// it rather than at half of what it holds. The hard limit, where a turn
// compacts before its round, is most of the window. A window nobody knows
// keeps the small line for both.
func TestTheSoftLimitIsASizeAndTheHardLimitMostOfTheWindow(t *testing.T) {
	t.Parallel()
	for _, case_ := range []struct {
		contextLength, soft, hard int
	}{
		{contextLength: 0, soft: 30000, hard: 30000},
		{contextLength: 32000, soft: 30000, hard: 30000},
		{contextLength: 100000, soft: 50000, hard: 80000},
		{contextLength: 272000, soft: 100000, hard: 217600},
		{contextLength: 500000, soft: 100000, hard: 400000},
	} {
		if soft := agent.SoftHistoryLimit(case_.contextLength); soft != case_.soft {
			t.Errorf("the soft limit of a window of %d is %d, not %d", case_.contextLength, soft, case_.soft)
		}
		if hard := agent.HardHistoryLimit(case_.contextLength); hard != case_.hard {
			t.Errorf("the hard limit of a window of %d is %d, not %d", case_.contextLength, hard, case_.hard)
		}
	}
}

// A turn past the soft limit but under the hard one answers without waiting
// on a compaction, and the conversation is compacted once it is quiet: the
// next turn starts from the note.
func TestAQuietConversationIsCompactedAfterTheTurnNotBeforeIt(t *testing.T) {
	previous := agent.SetIdleCompactionDelay(200 * time.Millisecond)
	t.Cleanup(func() { agent.SetIdleCompactionDelay(previous) })
	const note = "The regatta is on the 21st; the plumber's invoice is paid."
	ask, requests, notes := longConversation(t, note, "Noted.", 100000)

	ask("and the regatta?")
	for _, request := range requests() {
		if strings.Contains(lastThingAsked(request), "Write a note that stands in for it") {
			t.Fatal("the turn waited on a compaction it did not need")
		}
	}
	deadline := time.Now().Add(20 * time.Second)
	for notes() == 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if count := notes(); count != 1 {
		t.Fatalf("the quiet conversation is compacted once, got %d notes", count)
	}

	sentBefore := len(requests())
	ask("and the invoice?")
	hasNote, hasOldest := false, false
	for _, request := range requests()[sentBefore:] {
		for _, message := range request["messages"].([]any) {
			content := toString(message.(map[string]any)["content"])
			hasNote = hasNote || strings.Contains(content, note)
			hasOldest = hasOldest || strings.Contains(content, "turn 1: ")
		}
	}
	if !hasNote || hasOldest {
		t.Fatalf("the next turn starts from the note (%v) without the oldest turn (%v)", hasNote, hasOldest)
	}
}

// A compaction of a long conversation reads it in parts, and keeps each
// part's note as it is written: cut short after two parts, by a provider
// that stops answering, it has stored a note and moved the conversation's
// mark past what those parts read, so the next compaction goes on from
// there instead of starting over.
func TestACompactionCutShortKeepsThePartsItRead(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	var notesAsked int
	var mutex sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet && strings.HasSuffix(request.URL.Path, "/models") {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(writer, `{"data":[{"id":"thinker"}]}`)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(request.Body).Decode(&body)
		said := "The answer."
		if strings.Contains(lastThingAsked(body), "Write a note that stands in for it") {
			var asked int
			func() {
				mutex.Lock()
				defer mutex.Unlock()
				notesAsked++
				asked = notesAsked
			}()
			if asked > 2 {
				http.Error(writer, `{"error":{"message":"the provider is down"}}`, http.StatusBadRequest)
				return
			}
			said = "Note after part " + strconv.Itoa(asked) + "."
		}
		content, _ := json.Marshal(said)
		if stream, _ := body["stream"].(bool); !stream {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(writer, `{"id":"d","model":"m","choices":[{"message":{"role":"assistant","content":%s},"finish_reason":"stop"}],"usage":{"prompt_tokens":50,"completion_tokens":10}}`, content)
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(writer, "data: {\"id\":\"s1\",\"model\":\"m\",\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":50,\"completion_tokens\":10}}\n\ndata: [DONE]\n\n", content)
	}))
	defer server.Close()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Features.Dreaming = new(bool)
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: server.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatalf("llm.Open: %s", err)
	}
	store, err := storage.Open(&storage.Settings{Directory: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.Open: %s", err)
	}
	worker := agent.New(&agent.Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	worker.SetOperationsFactory(func(context.Context, *models.User) (agent.Operations, error) {
		return &fakeOperations{permissions: models.NewEffectivePermissions(nil)}, nil
	})
	var owner *models.User
	var found *models.Agent
	var conversation *models.AgentConversation
	filler := strings.Repeat("The plumber's invoice, the mooring fee, the regatta on the 21st. ", 60)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if found, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: found.ID, Kind: models.AgentConversationMain, LastAt: time.Now()}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
		for turn := 1; turn <= 30; turn++ {
			for _, message := range []*models.AgentMessage{
				{ConversationID: conversation.ID, Role: "user", Content: "turn " + strconv.Itoa(turn) + ": " + filler},
				{ConversationID: conversation.ID, Role: "assistant", Content: "reply " + strconv.Itoa(turn) + ": " + filler},
			} {
				if _, err := tx.AppendAgentMessage(message); err != nil {
					t.Fatalf("AppendAgentMessage: %s", err)
				}
			}
		}
	})
	operations := &fakeOperations{permissions: models.NewEffectivePermissions(nil)}
	run, err := worker.Ask(&agent.AskSettings{Agent: found, Owner: owner, Operations: operations, Conversation: conversation, Message: "and the regatta?", Surface: "cli"})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	collect(run)

	var asked int
	func() {
		mutex.Lock()
		defer mutex.Unlock()
		asked = notesAsked
	}()
	if asked < 3 {
		t.Fatalf("the compaction asked for %d notes; the conversation is meant to need more than two parts", asked)
	}
	kept := dbtest.QueryString(t, database, `SELECT coalesce(string_agg("content", '|' ORDER BY "created_at"), '') FROM "agent_message" WHERE "conversation_id" = '`+conversation.ID+`' AND "role" = 'compaction'`)
	if !strings.Contains(kept, "Note after part 2.") {
		t.Fatalf("the parts read before the provider stopped left no note: %q", kept)
	}
	through := dbtest.QueryString(t, database, `SELECT coalesce("compacted_through", '') FROM "agent_conversation" WHERE "id" = '`+conversation.ID+`'`)
	if through == "" {
		t.Fatal("the conversation's mark did not move")
	}
}
