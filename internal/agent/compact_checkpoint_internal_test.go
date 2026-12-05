package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

// A checkpoint is not made where a tool call's answers are split: the
// answers left behind would be dropped as orphans when the history loads.
func TestCheckpointThroughKeepsToolCallsWithTheirAnswers(t *testing.T) {
	part := []llm.ChatMessage{
		{Role: llm.RoleUser, SourceID: "m1"},
		{Role: llm.RoleAssistant, SourceID: "m2", ToolCalls: []llm.ToolCall{{ID: "call-1"}, {ID: "call-2"}}},
		{Role: llm.RoleTool, SourceID: "m3", ToolCallID: "call-1"},
	}
	if through := checkpointThrough(part, []llm.ChatMessage{{Role: llm.RoleTool, SourceID: "m4", ToolCallID: "call-2"}}); through != "" {
		t.Fatalf("a checkpoint before a tool's answer would orphan it, got %q", through)
	}
	if through := checkpointThrough(part, []llm.ChatMessage{{Role: llm.RoleAssistant, SourceID: "m4"}}); through != "m3" {
		t.Fatalf("a checkpoint between whole exchanges stands in through the last message, got %q", through)
	}
	if through := checkpointThrough(part, []llm.ChatMessage{{Role: llm.RoleTool, SourceID: "m3"}}); through != "" {
		t.Fatalf("a message read in parts is kept only once its last part is in, got %q", through)
	}
}

// Every stored checkpoint carries the notice for shared words read so far,
// and a notice the note has is not added twice.
func TestWithSharedNoticesAddsEachNoticeOnce(t *testing.T) {
	read := []llm.ChatMessage{{Role: llm.RoleTool, Content: tools.SharedPageMarker + "\nwords"}}
	noted := withSharedNotices("A note.", read)
	if !strings.Contains(noted, tools.SharedPageMarker) || strings.Contains(noted, tools.SharedRecordingMarker) {
		t.Fatalf("only the notice for what was read is added: %q", noted)
	}
	if again := withSharedNotices(noted, read); again != noted {
		t.Fatalf("a notice the note already carries is added again: %q", again)
	}
	if plain := withSharedNotices("A note.", nil); plain != "A note." {
		t.Fatalf("nothing read adds nothing: %q", plain)
	}
}

// A turn cut short while its compaction had stored a note ends on that
// note, which is progress and not an answer.
func TestACompactionRowIsTurnProgress(t *testing.T) {
	if !isTurnProgressNote(&models.AgentMessage{Role: roleCompaction, CreatedAt: time.Now()}) {
		t.Fatal("a compaction's stored note is not the end of a turn")
	}
	if isTurnProgressNote(&models.AgentMessage{Role: "assistant"}) {
		t.Fatal("an answer is not progress")
	}
}

// A compaction that began before another one moved the conversation's mark
// stores nothing: its note is older than the one kept, and moving the mark
// to its message would put it under the newer note.
func TestAnOlderCompactionDoesNotMoveTheMarkPastANewerNote(t *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	var conversation *models.AgentConversation
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, err := tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		found, err := tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"})
		if err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: found.ID, Kind: models.AgentConversationMain, LastAt: time.Now()}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
	})
	newer := &AskRun{agent: &Agent{settings: &Settings{Database: database}}, settings: &AskSettings{Conversation: &models.AgentConversation{ID: conversation.ID}}}
	older := &AskRun{agent: newer.agent, settings: &AskSettings{Conversation: &models.AgentConversation{ID: conversation.ID}}}
	ctx := context.Background()

	newerNoteId := ""
	if err := newer.keepCompaction(ctx, &newerNoteId, "Newer note.", "message-9"); err != nil {
		t.Fatalf("keepCompaction: %s", err)
	}
	olderNoteId := ""
	if err := older.keepCompaction(ctx, &olderNoteId, "Older note.", "message-5"); !errors.Is(err, errCompactionSuperseded) {
		t.Fatalf("the older compaction must be refused, got %v", err)
	}
	if olderNoteId != "" {
		t.Fatalf("the refused compaction stored a note: %q", olderNoteId)
	}
	through := dbtest.QueryString(t, database, `SELECT coalesce("compacted_through", '') FROM "agent_conversation" WHERE "id" = '`+conversation.ID+`'`)
	kept := dbtest.QueryString(t, database, `SELECT coalesce(string_agg("content", '|'), '') FROM "agent_message" WHERE "conversation_id" = '`+conversation.ID+`' AND "role" = 'compaction'`)
	if through != "message-9" || kept != "Newer note." {
		t.Fatalf("the newer note and mark must stay: through %q, notes %q", through, kept)
	}

	// The newer one goes on from its own mark.
	if err := newer.keepCompaction(ctx, &newerNoteId, "Newer note, further.", "message-12"); err != nil {
		t.Fatalf("keepCompaction: %s", err)
	}
}
