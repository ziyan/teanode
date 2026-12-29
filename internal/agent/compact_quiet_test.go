package agent_test

import (
	"context"
	"strconv"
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

// The sweep compacts a conversation that has grown past the soft limit and
// gone quiet with no turn asking for it, as one does when the compaction
// after its last turn failed. It leaves alone one still in use and one that
// is small enough, and asks the model for nothing about either.
func TestTheSweepCompactsAQuietConversationNoTurnAskedAbout(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	const note = "The regatta is on the 21st; the plumber's invoice is paid."
	model, _ := compactingModel(note, "Noted.", 0)
	defer model.Close()
	configuration := config.Default()
	configuration.Agent.Enabled = true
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
	worker.SetOperationsFactory(func(context.Context, *models.User) (agent.Operations, error) {
		return &fakeOperations{permissions: models.NewEffectivePermissions(nil)}, nil
	})

	now := time.Now()
	filler := strings.Repeat("The plumber's invoice, the mooring fee, the regatta on the 21st. ", 60)
	conversationIds := map[string]string{}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, err := tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		found, err := tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"})
		if err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		for _, shape := range []struct {
			name      string
			kind      models.AgentConversationKind
			turnCount int
			lastAt    time.Time
		}{
			{name: "quiet and long", kind: models.AgentConversationMain, turnCount: 30, lastAt: now.Add(-time.Hour)},
			{name: "in use and long", kind: models.AgentConversationNamed, turnCount: 30, lastAt: now.Add(-time.Minute)},
			{name: "quiet and short", kind: models.AgentConversationNamed, turnCount: 2, lastAt: now.Add(-time.Hour)},
		} {
			conversation, err := tx.CreateAgentConversation(&models.AgentConversation{AgentID: found.ID, Kind: shape.kind, Title: shape.name, LastAt: shape.lastAt})
			if err != nil {
				t.Fatalf("CreateAgentConversation: %s", err)
			}
			for turn := 1; turn <= shape.turnCount; turn++ {
				for _, message := range []*models.AgentMessage{
					{ConversationID: conversation.ID, Role: "user", Content: "turn " + strconv.Itoa(turn) + ": " + filler},
					{ConversationID: conversation.ID, Role: "assistant", Content: "reply " + strconv.Itoa(turn) + ": " + filler},
				} {
					if _, err := tx.AppendAgentMessage(message); err != nil {
						t.Fatalf("AppendAgentMessage: %s", err)
					}
				}
			}
			if _, err := tx.UpdateAgentConversation(conversation.ID, func(stored *models.AgentConversation) error {
				stored.LastAt = shape.lastAt
				return nil
			}); err != nil {
				t.Fatalf("UpdateAgentConversation: %s", err)
			}
			conversationIds[shape.name] = conversation.ID
		}
		// One whose history is all its last turn: past the limit, with
		// nothing older to fold into a note.
		longTurn, err := tx.CreateAgentConversation(&models.AgentConversation{AgentID: found.ID, Kind: models.AgentConversationNamed, Title: "one long turn", LastAt: now.Add(-time.Hour)})
		if err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
		for _, message := range []*models.AgentMessage{
			{ConversationID: longTurn.ID, Role: "user", Content: "Read me everything about the mooring."},
			{ConversationID: longTurn.ID, Role: "assistant", Content: strings.Repeat(filler, 60)},
		} {
			if _, err := tx.AppendAgentMessage(message); err != nil {
				t.Fatalf("AppendAgentMessage: %s", err)
			}
		}
		if _, err := tx.UpdateAgentConversation(longTurn.ID, func(stored *models.AgentConversation) error {
			stored.LastAt = now.Add(-time.Hour)
			return nil
		}); err != nil {
			t.Fatalf("UpdateAgentConversation: %s", err)
		}
		conversationIds["one long turn"] = longTurn.ID
	})

	worker.CompactQuietConversations(context.Background(), now)

	notesOf := func(name string) string {
		return dbtest.QueryString(t, database, `SELECT count(*)::text FROM "agent_message" WHERE "conversation_id" = '`+conversationIds[name]+`' AND "role" = 'compaction'`)
	}
	if count := notesOf("quiet and long"); count != "1" {
		t.Fatalf("the quiet conversation past the soft limit has %s notes, not 1", count)
	}
	through := dbtest.QueryString(t, database, `SELECT coalesce("compacted_through", '') FROM "agent_conversation" WHERE "id" = '`+conversationIds["quiet and long"]+`'`)
	if through == "" {
		t.Fatal("the quiet conversation's mark did not move")
	}
	for _, name := range []string{"in use and long", "quiet and short", "one long turn"} {
		if count := notesOf(name); count != "0" {
			t.Fatalf("the conversation %q was compacted (%s notes)", name, count)
		}
	}
	// Ten minutes on, the conversation that was in use has gone quiet and is
	// compacted in turn; the one compacted already is not read again.
	worker.CompactQuietConversations(context.Background(), now.Add(11*time.Minute))
	if count := notesOf("in use and long"); count != "1" {
		t.Fatalf("the conversation that went quiet has %s notes, not 1", count)
	}
	if count := notesOf("quiet and long"); count != "1" {
		t.Fatalf("the compacted conversation has %s notes, not 1", count)
	}
	if again := dbtest.QueryString(t, database, `SELECT coalesce("compacted_through", '') FROM "agent_conversation" WHERE "id" = '`+conversationIds["quiet and long"]+`'`); again != through {
		t.Fatal("the compacted conversation was compacted again")
	}
}
