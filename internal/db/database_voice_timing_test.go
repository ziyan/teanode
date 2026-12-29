package db_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func waitOfMS(waitMS int) *int { return &waitMS }

// A spoken turn's timing is kept, listed newest first, and let go of after
// thirty days; a wait that is not one is refused.
func TestVoiceTurnTimingsAreKeptAndLetGo(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	var agentId string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, err := tx.CreateUser(&models.User{Username: "alice"})
		if err != nil {
			t.Fatal(err)
		}
		agent, err := tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		agentId = agent.ID
		if err := tx.CreateAgentVoiceTurnTiming(&models.AgentVoiceTurnTiming{AgentID: agent.ID, Surface: "voice", AnswerWaitMS: waitOfMS(-5)}); !errors.Is(err, db.ErrInvalidArguments) {
			t.Fatalf("a negative wait was kept: %v", err)
		}
		if err := tx.CreateAgentVoiceTurnTiming(&models.AgentVoiceTurnTiming{Surface: "voice"}); !errors.Is(err, db.ErrInvalidArguments) {
			t.Fatalf("a timing with no agent was kept: %v", err)
		}
		if err := tx.CreateAgentVoiceTurnTiming(&models.AgentVoiceTurnTiming{AgentID: agent.ID, Surface: "voice", AgentRunID: "run-1", AnswerWaitMS: waitOfMS(1200)}); err != nil {
			t.Fatal(err)
		}
		if err := tx.CreateAgentVoiceTurnTiming(&models.AgentVoiceTurnTiming{AgentID: agent.ID, Surface: "ios_voice", AgentRunID: "run-2", AnswerWaitMS: waitOfMS(900), CueWaitMS: waitOfMS(700)}); err != nil {
			t.Fatal(err)
		}
		timings, err := tx.ListAgentVoiceTurnTimings(agent.ID, 10)
		if err != nil || len(timings) != 2 || timings[0].AgentRunID != "run-2" || *timings[0].CueWaitMS != 700 || timings[1].CueWaitMS != nil {
			t.Fatalf("listed %+v %v", timings, err)
		}
	})
	// One from before the thirty days goes when the next is kept.
	dbtest.Exec(t, database, `UPDATE "agent_voice_turn_timing" SET "created_at" = now() - interval '31 days' WHERE "agent_run_id" = 'run-1'`)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if err := tx.CreateAgentVoiceTurnTiming(&models.AgentVoiceTurnTiming{AgentID: agentId, Surface: "voice", AgentRunID: "run-3", AnswerWaitMS: waitOfMS(1000)}); err != nil {
			t.Fatal(err)
		}
		timings, err := tx.ListAgentVoiceTurnTimings(agentId, 10)
		if err != nil || len(timings) != 2 || timings[0].AgentRunID != "run-3" || timings[1].AgentRunID != "run-2" {
			t.Fatalf("after: %+v %v", timings, err)
		}
	})
}

// A conversation remembers when a turn in it was last spoken.
func TestAConversationRemembersWhenItWasSpokenIn(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, err := tx.CreateUser(&models.User{Username: "alice"})
		if err != nil {
			t.Fatal(err)
		}
		agent, err := tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		conversation, err := tx.CreateAgentConversation(&models.AgentConversation{AgentID: agent.ID, Kind: models.AgentConversationMain})
		if err != nil {
			t.Fatal(err)
		}
		if conversation.LastSpokenAt != nil {
			t.Fatalf("a new conversation was spoken in")
		}
		spokenAt := time.Now().Add(-time.Minute).Truncate(time.Millisecond)
		if err := tx.MarkAgentConversationSpoken(conversation.ID, spokenAt); err != nil {
			t.Fatal(err)
		}
		found, err := tx.GetAgentConversation(conversation.ID)
		if err != nil || found.LastSpokenAt == nil || !found.LastSpokenAt.Equal(spokenAt) {
			t.Fatalf("spoken at %v, want %v (%v)", found.LastSpokenAt, spokenAt, err)
		}
	})
}
