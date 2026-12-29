package agent

import (
	"context"
	"errors"
	"strconv"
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
// answers left behind would be dropped as orphans when the history loads. It
// is made before the call instead.
func TestCheckpointThroughsKeepToolCallsWithTheirAnswers(t *testing.T) {
	t.Parallel()
	part := []llm.ChatMessage{
		{Role: llm.RoleUser, SourceID: "m1"},
		{Role: llm.RoleAssistant, SourceID: "m2", ToolCalls: []llm.ToolCall{{ID: "call-1"}, {ID: "call-2"}}},
		{Role: llm.RoleTool, SourceID: "m3", ToolCallID: "call-1"},
	}
	next := []llm.ChatMessage{{Role: llm.RoleTool, SourceID: "m4", ToolCallID: "call-2"}}
	if throughs := checkpointThroughs([][]llm.ChatMessage{part, next}); throughs[0] != "m1" {
		t.Fatalf("a checkpoint before a tool's answer would orphan it; it goes before the call, got %q", throughs[0])
	}
	if throughs := checkpointThroughs([][]llm.ChatMessage{part, {{Role: llm.RoleAssistant, SourceID: "m4"}}}); throughs[0] != "m3" {
		t.Fatalf("a checkpoint between whole exchanges stands in through the last message, got %q", throughs[0])
	}
	if throughs := checkpointThroughs([][]llm.ChatMessage{part, {{Role: llm.RoleTool, SourceID: "m3"}}}); throughs[0] != "m1" {
		t.Fatalf("a message read in parts is kept only once its last part is in, got %q", throughs[0])
	}
}

// A part of a conversation of tool calls usually ends on a call whose long
// answer did not fit, opening the next part. The checkpoint is then the end
// of the last whole exchange in the part, not none at all, so a compaction
// cut short still keeps what it read.
func TestCheckpointThroughsStopBeforeACallAnsweredInTheNextPart(t *testing.T) {
	t.Parallel()
	chunks := [][]llm.ChatMessage{
		{
			{Role: llm.RoleUser, SourceID: "m1"},
			{Role: llm.RoleAssistant, SourceID: "m2", ToolCalls: []llm.ToolCall{{ID: "call-1"}}},
			{Role: llm.RoleTool, SourceID: "m3", ToolCallID: "call-1"},
			{Role: llm.RoleAssistant, SourceID: "m4", ToolCalls: []llm.ToolCall{{ID: "call-2"}}},
		},
		{
			{Role: llm.RoleTool, SourceID: "m5", ToolCallID: "call-2"},
			{Role: llm.RoleAssistant, SourceID: "m6", ToolCalls: []llm.ToolCall{{ID: "call-3"}}},
		},
		{
			{Role: llm.RoleTool, SourceID: "m7", ToolCallID: "call-3"},
		},
	}
	throughs := checkpointThroughs(chunks)
	if throughs[0] != "m3" || throughs[1] != "m5" || throughs[2] != "" {
		t.Fatalf("each checkpoint is the last whole exchange read, got %q", throughs)
	}
}

// In a group chat other people's messages can come between a tool call and
// its answer, so the part after a checkpoint need not open with the answer.
func TestCheckpointThroughsRefuseAnAnswerAfterOtherMessages(t *testing.T) {
	t.Parallel()
	chunks := [][]llm.ChatMessage{
		{
			{Role: llm.RoleUser, SourceID: "m1"},
			{Role: llm.RoleAssistant, SourceID: "m2", ToolCalls: []llm.ToolCall{{ID: "call-1"}}},
		},
		{
			{Role: llm.RoleUser, SourceID: "m3"},
			{Role: llm.RoleTool, SourceID: "m4", ToolCallID: "call-1"},
		},
		{
			{Role: llm.RoleAssistant, SourceID: "m5", ToolCalls: []llm.ToolCall{{ID: "call-never-answered"}}},
		},
		{
			{Role: llm.RoleUser, SourceID: "m6"},
		},
	}
	throughs := checkpointThroughs(chunks)
	if throughs[0] != "m1" {
		t.Fatalf("a call answered two messages later holds the checkpoint back to before it, got %q", throughs[0])
	}
	if throughs[1] != "m4" {
		t.Fatalf("once the answer is in the checkpoint may be made, got %q", throughs[1])
	}
	if throughs[2] != "m5" {
		t.Fatalf("a call nothing answers does not hold a checkpoint back, got %q", throughs[2])
	}
}

func newCheckpointTestRun(t *testing.T, database db.Database, quiet bool) (*AskRun, *models.AgentConversation) {
	t.Helper()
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
	run := &AskRun{agent: &Agent{settings: &Settings{Database: database}}, settings: &AskSettings{Conversation: &models.AgentConversation{ID: conversation.ID}}, isQuietCompaction: quiet}
	return run, conversation
}

// A turn that waits on its compaction, and finds another compaction moved
// the mark first, is given the history from the stored mark, with the
// notice it holds that was never stored, not the history that was too long.
func TestASupersededForegroundCompactionReloadsFromTheStoredMark(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	run, conversation := newCheckpointTestRun(t, database, false)

	var first, last *models.AgentMessage
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var stored []*models.AgentMessage
		for _, text := range []string{"first question", "first answer", "second question"} {
			role := "user"
			if strings.HasSuffix(text, "answer") {
				role = "assistant"
			}
			message, err := tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: role, Content: text})
			if err != nil {
				t.Fatalf("AppendAgentMessage: %s", err)
			}
			stored = append(stored, message)
		}
		first, last = stored[0], stored[2]
		if _, err := tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: roleCompaction, Content: "Note on the first exchange."}); err != nil {
			t.Fatalf("AppendAgentMessage: %s", err)
		}
		if _, err := tx.UpdateAgentConversation(conversation.ID, func(row *models.AgentConversation) error {
			row.CompactedThrough = stored[1].ID
			return nil
		}); err != nil {
			t.Fatalf("UpdateAgentConversation: %s", err)
		}
	})
	stale := []llm.ChatMessage{
		{Role: llm.RoleUser, Content: "first question", SourceID: first.ID},
		{Role: llm.RoleAssistant, Content: "first answer", SourceID: "unused"},
		{Role: llm.RoleUser, Content: "second question", SourceID: last.ID},
		{Role: llm.RoleUser, Content: "Keep going."},
	}
	reloaded, err := run.historyAfterSupersede(context.Background(), stale)
	if err != nil {
		t.Fatalf("historyAfterSupersede: %s", err)
	}
	if len(reloaded) != 3 || !strings.Contains(reloaded[0].Content, "Note on the first exchange.") || reloaded[1].Content != "second question" || reloaded[2].Content != "Keep going." {
		t.Fatalf("the history must be the note, the stored rest and the unstored notice, got %+v", reloaded)
	}
	if run.settings.Conversation.CompactedThrough == "" {
		t.Fatal("the run did not take the stored mark")
	}

	quiet := &AskRun{agent: run.agent, settings: &AskSettings{Conversation: &models.AgentConversation{ID: conversation.ID}}, isQuietCompaction: true}
	if kept, err := quiet.historyAfterSupersede(context.Background(), stale); err != nil || len(kept) != len(stale) {
		t.Fatalf("a quiet compaction returns quietly, got %d messages, %v", len(kept), err)
	}
}

// A later attempt that reads the history it had before an earlier part of
// the same run moved the mark does not read the summarized messages again and
// does not write a checkpoint before the stored mark.
func TestACompactionStartsFromTheStoredMark(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	run, conversation := newCheckpointTestRun(t, database, true)

	var history []llm.ChatMessage
	var markId string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for index := 0; index < 8; index++ {
			role := "user"
			if index%2 == 1 {
				role = "assistant"
			}
			message, err := tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: role, Content: "message " + strconv.Itoa(index)})
			if err != nil {
				t.Fatalf("AppendAgentMessage: %s", err)
			}
			history = append(history, llm.ChatMessage{Role: llm.Role(role), Content: message.Content, SourceID: message.ID})
			if index == 5 {
				markId = message.ID
			}
		}
		if _, err := tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: roleCompaction, Content: "Note through the sixth message."}); err != nil {
			t.Fatalf("AppendAgentMessage: %s", err)
		}
		if _, err := tx.UpdateAgentConversation(conversation.ID, func(row *models.AgentConversation) error {
			row.CompactedThrough = markId
			return nil
		}); err != nil {
			t.Fatalf("UpdateAgentConversation: %s", err)
		}
	})
	run.settings.Conversation.CompactedThrough = markId

	// The tail the retry keeps starts before the mark: everything it would
	// read is in the stored note, so no model is asked and the mark stays.
	compacted, err := run.compact(context.Background(), nil, "", "", history, 4)
	if err != nil {
		t.Fatalf("compact: %s", err)
	}
	if len(compacted) != 3 || !strings.Contains(compacted[0].Content, "Note through the sixth message.") || compacted[1].Content != "message 6" {
		t.Fatalf("the stored note and what follows the mark are what is left, got %+v", compacted)
	}
	through := dbtest.QueryString(t, database, `SELECT coalesce("compacted_through", '') FROM "agent_conversation" WHERE "id" = '`+conversation.ID+`'`)
	if through != markId {
		t.Fatalf("the mark moved backward or at all: %q, want %q", through, markId)
	}
}

// Every stored checkpoint carries the notice for shared words read so far,
// and a notice the note has is not added twice.
func TestWithSharedNoticesAddsEachNoticeOnce(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
