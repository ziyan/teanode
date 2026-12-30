package agent

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/llm"
)

// A part is as large as the model's window allows, within bounds: each part
// writes the whole note again.
func TestAPartOfAConversationFollowsTheWindow(t *testing.T) {
	t.Parallel()
	for contextLength, wanted := range map[int]int{0: 12000, 32000: 12000, 120000: 20000, 1000000: 60000} {
		if limit := compactChunkLimit(contextLength); limit != wanted {
			t.Errorf("a window of %d reads %d tokens at a time, not %d", contextLength, limit, wanted)
		}
	}
}

// The tail kept word for word never starts after the message the turn
// began with, however much the turn has gathered since: a long check-in
// followed by long tool results used to be cut past, and the model,
// left with tool results and no request, ended the turn with nothing.
func TestTheCutKeepsTheTurnsOwnMessage(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a fact drafted for the check, at length. ", 400)
	history := []llm.ChatMessage{
		{Role: llm.RoleUser, Content: "An earlier question."},
		{Role: llm.RoleAssistant, Content: "An earlier answer."},
		{Role: llm.RoleUser, Content: "[speaking first] It is time for a memory check. " + long},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "call_1", Name: "memory_check", Arguments: `{"action":"draft"}`}}},
		{Role: llm.RoleTool, ToolCallID: "call_1", Content: long},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "call_2", Name: "ask_user", Arguments: `{"question":"Right?"}`}}},
		{Role: llm.RoleTool, ToolCallID: "call_2", Content: `{"answer":"Not sure"}`},
	}
	if cut := compactCut(history, 40, false); cut > 2 {
		t.Fatalf("the cut is at %d, past the turn's own message at 2", cut)
	}
	// With nothing but the turn itself, nothing is cut at all.
	if cut := compactCut(history[2:], 40, false); cut != 0 {
		t.Fatalf("the turn alone is kept whole, not cut at %d", cut)
	}
	// Once the turn is over nobody works from it, and it is folded like the
	// rest: all but its last messages, a call kept with its answer.
	if cut := compactCut(history, 2, true); cut != 5 {
		t.Fatalf("a finished turn is cut at %d, not before its last call at 5", cut)
	}
}

func TestALargeFileStaysThroughCompactionOnlyWhileTheTurnRuns(t *testing.T) {
	t.Parallel()
	history := []llm.ChatMessage{
		{Role: llm.RoleUser, SourceID: "old", Content: "Previous turn."},
		{Role: llm.RoleAssistant, SourceID: "reply", Content: "Done."},
		{Role: llm.RoleUser, SourceID: "start", Content: "Read the attachment."},
		{Role: llm.RoleUser, SourceID: "steered", Content: "Check it twice."},
	}
	turn := &AskRun{turnStartId: "start"}
	turn.keepTurnFiles("start", llm.ChatMessage{Role: llm.RoleUser, Content: strings.Repeat("red box ", askSoftHistoryTokens)})
	if llm.EstimateTokens(renderHistory(turn.withTurnFiles(history))) <= softHistoryLimit(0) {
		t.Fatal("fixture below the soft limit")
	}
	cut := turn.turnCut(history, 1)
	if cut != 2 || !strings.Contains(renderHistory(turn.withTurnFiles(history[cut:])), "red box") {
		t.Fatal("compaction lost the active file")
	}
	if llm.EstimateTokens(renderHistory(history)) >= softHistoryLimit(0) || strings.Contains(renderHistory(history), "red box") {
		t.Fatal("idle compaction saw file contents")
	}
}
