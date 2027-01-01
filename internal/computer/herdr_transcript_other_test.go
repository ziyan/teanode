package computer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const antigravityHistory = `{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-05-01T10:00:00Z","content":"<USER_REQUEST>\nCount the plums.\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nThe current local time is noon.\n</ADDITIONAL_METADATA>"}
{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-05-01T10:00:01Z","content":"Looking in both baskets.","thinking":"Two baskets.","tool_calls":[{"name":"read_file","args":{"Path":"/srv/fruit/first.txt"}},{"name":"run_command","args":{"CommandLine":"wc -l second.txt"}}]}
{"step_index":2,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-05-01T10:00:02Z","content":"Created At: 2026-05-01T10:00:02Z\nCompleted At: 2026-05-01T10:00:02Z\nthree plums"}
{"step_index":3,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-05-01T10:00:02Z","content":"Created At: 2026-05-01T10:00:02Z\nCompleted At: 2026-05-01T10:00:02Z\n4 second.txt"}
{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-05-01T10:00:03Z","content":"Seven plums."}
`

const grokHistory = `{"timestamp_us":1777629600000000,"method":"_x.ai/session/update","params":{"update":{"sessionUpdate":"hook_execution","event_name":"session_start"}}}
{"timestamp_us":1777629600000000,"method":"session/update","params":{"update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"Count the plums."}}}}
{"timestamp_us":1777629601000000,"method":"session/update","params":{"update":{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"Two baskets."}}}}
{"timestamp_us":1777629601000000,"method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Looking in both baskets."}}}}
{"timestamp_us":1777629601000000,"method":"session/update","params":{"update":{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"read_file","rawInput":{"target_file":"/srv/fruit/first.txt"}}}}
{"timestamp_us":1777629601000000,"method":"session/update","params":{"update":{"sessionUpdate":"tool_call","toolCallId":"call-2","title":"run_command","rawInput":{"command":"wc -l second.txt"}}}}
{"timestamp_us":1777629601000000,"method":"session/update","params":{"update":{"sessionUpdate":"tool_call_update","toolCallId":"call-2","kind":"execute","title":"wc"}}}
{"timestamp_us":1777629602000000,"method":"session/update","params":{"update":{"sessionUpdate":"tool_call_update","toolCallId":"call-2","status":"completed","rawOutput":{"output":"4 second.txt"}}}}
{"timestamp_us":1777629602000000,"method":"session/update","params":{"update":{"sessionUpdate":"tool_call_update","toolCallId":"call-1","status":"completed","content":[{"type":"content","content":{"type":"text","text":"three plums"}}]}}}
{"timestamp_us":1777629603000000,"method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Seven plums."}}}}
`

func TestTheHistoryOfEachOtherCodingAgentIsReadAsTurns(t *testing.T) {
	want := []string{
		"person: Count the plums.", "agent: Looking in both baskets.",
		"tool: read_file: /srv/fruit/first.txt", "tool: run_command: wc -l second.txt", "agent: Seven plums.",
	}
	for kind, history := range map[string]string{CodingAgentKindAntigravity: antigravityHistory, CodingAgentKindGrok: grokHistory} {
		turns, isTruncated, err := readTurnsFrom(strings.NewReader(history), int64(len(history)), kind, 20, 0)
		if err != nil || isTruncated || len(turns) != len(want) {
			t.Fatalf("%s: %d turns, truncated %v, error %v", kind, len(turns), isTruncated, err)
		}
		for index, turn := range turns {
			if said := turn.HerdrTurnRole + ": " + turn.TurnText; said != want[index] || turn.TurnAt == nil {
				t.Errorf("%s: turn %d is %q at %v, want %q", kind, index, said, turn.TurnAt, want[index])
			}
		}
		if turns[2].ToolResultText != "three plums" || !strings.Contains(turns[3].ToolResultText, "4 second.txt") {
			t.Errorf("%s: results %q and %q", kind, turns[2].ToolResultText, turns[3].ToolResultText)
		}
	}
}

func TestAPaneIsInTheConversationItsProcessHasOpen(t *testing.T) {
	home, processId := t.TempDir(), os.Getpid()
	writeForTest := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeForTest(filepath.Join(home, ".grok", "active_sessions.json"), fmt.Sprintf(
		`[{"session_id":"plum-2","pid":%d,"opened_at":"2026-05-01T11:00:00Z"},{"session_id":"plum-1","pid":%d,"opened_at":"2026-05-01T10:00:00Z"},{"session_id":"pear","pid":%d,"opened_at":"2026-05-01T12:00:00Z"}]`,
		processId, processId, processId+1))
	if found := readGrokProcessSession(home, processId); found != "plum-2" {
		t.Errorf("Grok is in %q", found)
	}
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		t.Skip("no /proc here")
	}
	lock := filepath.Join(home, ".gemini", "antigravity-cli", "presence", "plum-3.lock")
	writeForTest(lock, "")
	if found := readAntigravityProcessSession(home, processId); found != "" {
		t.Errorf("a lock nobody holds open gave %q", found)
	}
	file, err := os.Open(lock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if found := readAntigravityProcessSession(home, processId); found != "plum-3" {
		t.Errorf("Antigravity is in %q", found)
	}
}

func TestCodingToolsShowFilesFromArgumentsAndResults(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	writeFile(t, filepath.Join(project, "first.txt"), "three plums")
	writeFile(t, filepath.Join(project, "basket.pdf"), "%PDF-1.7")
	for kind, history := range map[string]string{CodingAgentKindAntigravity: antigravityHistory, CodingAgentKindGrok: grokHistory} {
		history = strings.ReplaceAll(history, "/srv/fruit/first.txt", "first.txt")
		history = strings.ReplaceAll(history, "three plums", "wrote basket.pdf")
		turns, _, err := readTurnsFrom(strings.NewReader(history), int64(len(history)), kind, 20, 0)
		if err != nil || len(turns) != 5 {
			t.Fatalf("%s: %d turns, error %v", kind, len(turns), err)
		}
		NewHerdr(project).placeTurnFiles(&HerdrSession{WorkingDirectory: project}, turns)
		files := turns[2].TurnFiles
		if len(files) != 2 || files[0].FileName != "first.txt" || files[1].FileName != "basket.pdf" {
			t.Errorf("%s: expected both files on the read call, got %v", kind, files)
		}
	}
}
