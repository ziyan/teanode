package computer

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHerdrCodexSubagentsReportsCurrentAndRunningEarlierAgents(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	const rootID = "11111111-1111-4111-8111-111111111111"
	const earlierDoneID = "22222222-2222-4222-8222-222222222222"
	const earlierRunningID = "33333333-3333-4333-8333-333333333333"
	const currentID = "44444444-4444-4444-8444-444444444444"
	const nestedID = "55555555-5555-4555-8555-555555555555"
	const currentWithoutHistoryID = "66666666-6666-4666-8666-666666666666"

	writeCodexHistory(t, home, rootID, `{"timestamp":"2030-01-02T11:48:00Z","type":"session_meta","payload":{"id":"`+rootID+`","session_id":"`+rootID+`","source":"cli"}}
{"timestamp":"2030-01-02T11:49:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-earlier","root_turn_id":"turn-earlier"}}
{"timestamp":"2030-01-02T11:49:01Z","type":"turn_context","payload":{"turn_id":"turn-earlier","model":"example-old-model"}}
{"timestamp":"2030-01-02T11:49:05Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-earlier","item":{"type":"SubAgentActivity","id":"call-earlier-done","kind":"started","agent_thread_id":"`+earlierDoneID+`","agent_path":"/earlier-done","model":"example-worker"}}}
{"timestamp":"2030-01-02T11:49:06Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-earlier","item":{"type":"SubAgentActivity","id":"call-earlier-running","kind":"started","agent_thread_id":"`+earlierRunningID+`","agent_path":"/earlier-running","model":"example-worker"}}}
{"timestamp":"2030-01-02T11:50:00Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-earlier","item":{"type":"SubAgentActivity","id":"done-earlier","kind":"completed","agent_thread_id":"`+earlierDoneID+`","agent_path":"/earlier-done","model":null}}}
{"timestamp":"2030-01-02T11:50:01Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn-earlier","root_turn_id":"turn-earlier"}}
{"timestamp":"2030-01-02T11:51:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-current","root_turn_id":"turn-current"}}
{"timestamp":"2030-01-02T11:51:01Z","type":"turn_context","payload":{"turn_id":"turn-current","model":"example-main-model"}}
{"timestamp":"2030-01-02T11:51:02Z","type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"call-without-history","arguments":"{\"task_name\":\"quick-check\",\"message\":\"Check the table headings\"}"}}
{"timestamp":"2030-01-02T11:51:03Z","type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"call-current","arguments":"{\"task_name\":\"check-report\",\"message\":\"Check the draft report\",\"model\":\"example-requested-model\"}"}}
{"timestamp":"2030-01-02T11:51:04Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-current","item":{"type":"SubAgentActivity","id":"call-current","kind":"started","agent_thread_id":"`+currentID+`","agent_path":"/check-report","model":"example-effective-model","reasoning_effort":"low"}}}
{"timestamp":"2030-01-02T11:51:05Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-current","item":{"type":"SubAgentActivity","id":"call-without-history","kind":"started","agent_thread_id":"`+currentWithoutHistoryID+`","agent_path":"/quick-check","model":"example-worker"}}}
{"timestamp":"2030-01-02T11:52:10Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-current","item":{"type":"SubAgentActivity","id":"done-report","kind":"completed","agent_thread_id":"`+currentID+`","agent_path":"/check-report","model":null}}}
{"timestamp":"2030-01-02T11:52:12Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-current","item":{"type":"SubAgentActivity","id":"stop-check","kind":"interrupted","agent_thread_id":"`+currentWithoutHistoryID+`","agent_path":"/quick-check","model":null}}}
`)
	writeCodexHistory(t, home, earlierRunningID, `{"timestamp":"2030-01-02T11:49:06Z","type":"session_meta","payload":{"id":"`+earlierRunningID+`","session_id":"`+rootID+`","parent_thread_id":"`+rootID+`","source":{"subagent":{"thread_spawn":{"parent_thread_id":"`+rootID+`","depth":1,"agent_path":"/earlier-running"}}}}}
{"timestamp":"2030-01-02T11:49:07Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-long-job","root_turn_id":"turn-earlier"}}
`)
	writeCodexHistory(t, home, currentID, `{"timestamp":"2030-01-02T11:51:04Z","type":"session_meta","payload":{"id":"`+currentID+`","session_id":"`+rootID+`","parent_thread_id":"`+rootID+`","source":{"subagent":{"thread_spawn":{"parent_thread_id":"`+rootID+`","depth":1,"agent_path":"/check-report","agent_nickname":"Quill","agent_role":"reviewer"}}}}}
{"timestamp":"2030-01-02T11:51:05Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-review","root_turn_id":"turn-current"}}
{"timestamp":"2030-01-02T11:51:06Z","type":"turn_context","payload":{"turn_id":"turn-review","root_turn_id":"turn-current","model":"example-effective-model"}}
{"timestamp":"2030-01-02T11:51:07Z","type":"response_item","payload":{"type":"function_call","name":"read_file","call_id":"call-read","arguments":"{}"}}
{"timestamp":"2030-01-02T11:51:08Z","type":"response_item","payload":{"type":"function_call_output","call_id":"call-read","output":"example text"}}
{"timestamp":"2030-01-02T11:51:09Z","type":"response_item","payload":{"type":"function_call","name":"read_file","call_id":"call-read-again","arguments":"{}"}}
{"timestamp":"2030-01-02T11:51:10Z","type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"call-nested","arguments":"{\"task_name\":\"check-title\",\"message\":\"Check the title\"}"}}
{"timestamp":"2030-01-02T11:51:11Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+currentID+`","turn_id":"turn-review","item":{"type":"SubAgentActivity","id":"call-nested","kind":"started","agent_thread_id":"`+nestedID+`","agent_path":"/check-report/check-title","model":"example-worker"}}}
{"timestamp":"2030-01-02T11:51:12Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+currentID+`","turn_id":"turn-review","item":{"type":"SubAgentActivity","id":"call-peer","kind":"interacted","agent_thread_id":"`+earlierDoneID+`","agent_path":"/earlier-done"}}}
{"timestamp":"2030-01-02T11:52:08Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+currentID+`","turn_id":"turn-review","item":{"type":"SubAgentActivity","id":"done-title","kind":"completed","agent_thread_id":"`+nestedID+`","agent_path":"/check-report/check-title","model":null}}}
{"timestamp":"2030-01-02T11:52:09Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn-review","root_turn_id":"turn-current"}}
`)
	writeCodexHistory(t, home, nestedID, `{"timestamp":"2030-01-02T11:51:11Z","type":"session_meta","payload":{"id":"`+nestedID+`","session_id":"`+rootID+`","source":{"subagent":{"thread_spawn":{"parent_thread_id":"`+currentID+`","depth":2,"agent_path":"/check-report/check-title","agent_nickname":"Reed","agent_role":"reader"}}}}}
{"timestamp":"2030-01-02T11:51:12Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-title","root_turn_id":"turn-current"}}
{"timestamp":"2030-01-02T11:52:07Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn-title","root_turn_id":"turn-current"}}
`)

	fake.setAgent("w1:p1", CodingAgentKindCodex, "working", rootID, readHerdrFixture(t, "codex-idle"))
	answer, err := RunHerdr(context.Background(), NewHerdr(home), "herdr_subagents", &HerdrArguments{PaneID: "w1:p1"})
	if err != nil {
		t.Fatal(err)
	}
	result := answer.(*HerdrSubagentsResult)
	wantStartedAt := time.Date(2030, 1, 2, 11, 51, 0, 0, time.UTC)
	if result.HerdrSession.PaneID != "w1:p1" || result.SessionModelName != "example-main-model" || result.RequestStartedAt == nil || !result.RequestStartedAt.Equal(wantStartedAt) {
		t.Errorf("wrong session or request metadata: %+v", result)
	}
	if len(result.Subagents) != 4 || subagentByID(result, earlierDoneID) != nil {
		t.Fatalf("wrong agents for this request: %+v", result.Subagents)
	}
	earlierRunning := subagentByID(result, earlierRunningID)
	if earlierRunning == nil || earlierRunning.SubagentState != HerdrSubagentStateRunning || earlierRunning.EndedAt != nil {
		t.Errorf("wrong agent for work still running from the earlier turn: %+v", earlierRunning)
	}
	current := subagentByID(result, currentID)
	if current == nil || current.SubagentState != HerdrSubagentStateDone || current.EndedAt == nil || current.ParentSubagentID != "" || current.SpawnDepth != 1 ||
		current.TaskText != "Check the draft report" || current.ModelName != "example-effective-model" || current.SubagentType != "reviewer" ||
		current.ToolCallCount != 3 || !slices.Equal(current.ToolNames, []string{"read_file", "spawn_agent"}) {
		t.Errorf("wrong report agent: %+v", current)
	}
	nested := subagentByID(result, nestedID)
	if nested == nil || nested.SubagentState != HerdrSubagentStateDone || nested.ParentSubagentID != currentID || nested.SpawnDepth != 2 ||
		nested.TaskText != "Check the title" || nested.SubagentType != "reader" {
		t.Errorf("wrong nested agent: %+v", nested)
	}
	currentWithoutHistory := subagentByID(result, currentWithoutHistoryID)
	if currentWithoutHistory == nil || currentWithoutHistory.SubagentState != HerdrSubagentStateStopped || currentWithoutHistory.EndedAt == nil ||
		currentWithoutHistory.TaskText != "Check the table headings" || currentWithoutHistory.ToolCallCount != 0 {
		t.Errorf("wrong agent without a child history: %+v", currentWithoutHistory)
	}
}

func TestHerdrCodexSubagentsContinuesAnIncompleteAppend(t *testing.T) {
	home := t.TempDir()
	transcriptPath := writeCodexHistory(t, home, "session-root", `{"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"call-spawn","arguments":"{\"message\":\"Read the report\"}"}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"SubAgentActivity","id":"call-spawn","kind":"started","agent_thread_id":"session-child"}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"SubAgentActivity","kind":"comp`)
	ctx := context.Background()
	earlier, err := readCodexSubagentHistory(ctx, transcriptPath, "session-root", nil)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(transcriptPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(`leted","agent_thread_id":"session-child"}}}` + "\n")
	closeError := file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeError != nil {
		t.Fatal(closeError)
	}
	later, err := readCodexSubagentHistory(ctx, transcriptPath, "session-root", nil)
	if err != nil {
		t.Fatal(err)
	}
	if earlier.children["session-child"].subagent.SubagentState != HerdrSubagentStateRunning ||
		later.children["session-child"].subagent.SubagentState != HerdrSubagentStateDone ||
		later.children["session-child"].subagent.TaskText != "Read the report" ||
		later.toolCallCounts["spawn_agent"] != 1 {
		t.Fatalf("earlier agent %+v, later agent %+v", earlier.children["session-child"], later.children["session-child"])
	}
}

func TestHerdrCodexSubagentsReadsLegacyCollaborationItems(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	const rootID = "77777777-7777-4777-8777-777777777777"
	const childID = "88888888-8888-4888-8888-888888888888"
	writeCodexHistory(t, home, rootID, `{"timestamp":"2030-01-02T11:51:00Z","type":"session_meta","payload":{"id":"`+rootID+`","source":"cli"}}
{"timestamp":"2030-01-02T11:51:01Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-legacy"}}
{"timestamp":"2030-01-02T11:51:02Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-legacy","item":{"type":"CollabAgentToolCall","id":"call-spawn","tool":"spawn_agent","status":"completed","sender_thread_id":"`+rootID+`","receiver_thread_ids":["`+childID+`"],"receiver_agents":[{"thread_id":"`+childID+`","agent_nickname":"Fern","agent_role":"reader"}],"prompt":"Check the figure caption","model":"example-legacy-model","agents_states":{"`+childID+`":"running"}}}}
{"timestamp":"2030-01-02T11:51:03Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"`+rootID+`","turn_id":"turn-legacy","item":{"type":"CollabAgentToolCall","id":"call-wait","tool":"wait","status":"completed","sender_thread_id":"`+rootID+`","receiver_thread_ids":["`+childID+`"],"agents_states":{"`+childID+`":{"completed":"Checked the caption"}}}}}
`)

	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", rootID, readHerdrFixture(t, "codex-idle"))
	answer, err := RunHerdr(context.Background(), NewHerdr(home), "herdr_subagents", &HerdrArguments{PaneID: "w1:p1"})
	if err != nil {
		t.Fatal(err)
	}
	result := answer.(*HerdrSubagentsResult)
	if len(result.Subagents) != 1 {
		t.Fatalf("got %d agents, want 1", len(result.Subagents))
	}
	child := subagentByID(result, childID)
	if child == nil || child.SubagentState != HerdrSubagentStateDone || child.EndedAt == nil || child.ModelName != "example-legacy-model" ||
		child.TaskText != "Check the figure caption" || child.SubagentType != "reader" || child.SubagentName != "Fern" {
		t.Errorf("wrong legacy agent: %+v", child)
	}
}

func TestHerdrCodexSubagentsKeepsCurrentWorkFromEarlierAgents(t *testing.T) {
	home := t.TempDir()
	const rootID = "session-root"
	const finishingID = "session-finishing"
	const parentID = "session-parent"
	const descendantID = "session-descendant"
	transcriptPath := writeCodexHistory(t, home, rootID, `{"timestamp":"2030-01-02T11:48:00Z","type":"session_meta","payload":{"id":"session-root","source":"cli"}}
{"timestamp":"2030-01-02T11:49:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-earlier"}}
{"timestamp":"2030-01-02T11:49:01Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"session-root","item":{"type":"SubAgentActivity","kind":"started","agent_thread_id":"session-finishing"}}}
{"timestamp":"2030-01-02T11:49:02Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"session-root","item":{"type":"SubAgentActivity","kind":"started","agent_thread_id":"session-parent"}}}
{"timestamp":"2030-01-02T11:50:00Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"session-root","item":{"type":"SubAgentActivity","kind":"completed","agent_thread_id":"session-parent"}}}
{"timestamp":"2030-01-02T11:51:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-current"}}
{"timestamp":"2030-01-02T11:51:01Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"session-root","item":{"type":"SubAgentActivity","kind":"completed","agent_thread_id":"session-finishing"}}}
`)
	writeCodexHistory(t, home, parentID, `{"timestamp":"2030-01-02T11:49:02Z","type":"session_meta","payload":{"id":"session-parent","timestamp":"2030-01-02T11:49:02Z","source":{"subagent":{"thread_spawn":{"parent_thread_id":"session-root","depth":1}}}}}
{"timestamp":"2030-01-02T11:49:03Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-parent"}}
{"timestamp":"2030-01-02T11:49:04Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"session-parent","item":{"type":"SubAgentActivity","kind":"started","agent_thread_id":"session-descendant"}}}
{"timestamp":"2030-01-02T11:49:59Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn-parent"}}
`)

	subagents, err := readCodexSubagents(context.Background(), home, transcriptPath, rootID, 0)
	if err != nil {
		t.Fatal(err)
	}
	finishing := subagentByID(subagents, finishingID)
	if finishing == nil || finishing.SubagentState != HerdrSubagentStateDone || finishing.EndedAt == nil {
		t.Errorf("agent that finished during the current request = %+v", finishing)
	}
	parent := subagentByID(subagents, parentID)
	if parent == nil || parent.SubagentState != HerdrSubagentStateDone {
		t.Errorf("parent of the still running descendant = %+v", parent)
	}
	descendant := subagentByID(subagents, descendantID)
	if descendant == nil || descendant.ParentSubagentID != parentID || descendant.SpawnDepth != 2 || descendant.SubagentState != HerdrSubagentStateRunning {
		t.Errorf("running descendant = %+v", descendant)
	}
}

func TestHerdrCodexSubagentsReadsLegacyActivityForReusedAgents(t *testing.T) {
	home := t.TempDir()
	const rootID = "session-root"
	const childID = "session-child"
	transcriptPath := writeCodexHistory(t, home, rootID, `{"timestamp":"2030-01-02T11:48:00Z","type":"session_meta","payload":{"id":"session-root","source":"cli"}}
{"timestamp":"2030-01-02T11:49:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-earlier"}}
{"timestamp":"2030-01-02T11:49:01Z","type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"spawn-child","arguments":"{\"task_name\":\"reviewer\",\"message\":\"Review the outline\"}"}}
{"timestamp":"2030-01-02T11:49:02Z","type":"event_msg","payload":{"type":"sub_agent_activity","event_id":"spawn-child","agent_thread_id":"session-child","agent_path":"/root/reviewer","kind":"started"}}
{"timestamp":"2030-01-02T11:51:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-current"}}
{"timestamp":"2030-01-02T11:51:01Z","type":"event_msg","payload":{"type":"sub_agent_activity","event_id":"reuse-child","agent_thread_id":"session-child","agent_path":"/root/reviewer","kind":"interacted"}}
`)
	writeCodexHistory(t, home, childID, `{"timestamp":"2030-01-02T11:49:02Z","type":"session_meta","payload":{"id":"session-child","timestamp":"2030-01-02T11:49:02Z","source":{"subagent":{"thread_spawn":{"parent_thread_id":"session-root","depth":1}}}}}
{"timestamp":"2030-01-02T11:49:03Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-child"}}
{"timestamp":"2030-01-02T11:50:00Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn-child"}}
`)

	subagents, err := readCodexSubagents(context.Background(), home, transcriptPath, rootID, 0)
	if err != nil {
		t.Fatal(err)
	}
	child := subagentByID(subagents, childID)
	if child == nil || child.SubagentName != "reviewer" || child.TaskText != "Review the outline" || child.SubagentState != HerdrSubagentStateDone {
		t.Errorf("reused agent from legacy activity = %+v", child)
	}
}

func TestAnEncryptedTaskIsNotShown(t *testing.T) {
	for message, taskText := range map[string]string{
		"gAAAA" + strings.Repeat("Bq_9-x", 60) + "==": "",
		"gAAAA is how such a token begins":            "gAAAA is how such a token begins",
	} {
		activity := &codexSubagentActivity{}
		activity.started(nil, codexSpawnArguments{Message: firstCharacters(message, subagentsTaskCharacters)}, "")
		if activity.subagent.TaskText != taskText {
			t.Errorf("shown as %q instead of %q", activity.subagent.TaskText, taskText)
		}
	}
}
