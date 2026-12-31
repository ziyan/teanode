package computer

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func writeClaudeProcessForTest(t *testing.T, home string, processId int, codingSessionId, kind string) {
	t.Helper()
	directory := filepath.Join(home, ".claude", "sessions")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	record := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"kind":%q}`, processId, codingSessionId, kind)
	if err := os.WriteFile(filepath.Join(directory, fmt.Sprintf("%d.json", processId)), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Herdr still names the conversation from before /clear: the pane is followed
// to the one its process is in.
func TestAClaudePaneFollowsItsProcessToANewConversation(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "session-before", "")
	fake.processes = map[string][]map[string]any{"w1:p1": {{"pid": 199, "name": "node"}, {"pid": 200, "name": "claude"}}}
	herdr := NewHerdr(home)
	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-before" {
		t.Fatalf("without a record the pane has %q", got)
	}

	writeClaudeProcessForTest(t, home, 200, "session-before", "interactive")
	herdr = NewHerdr(home)
	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-before" {
		t.Fatalf("before /clear the pane has %q", got)
	}
	writeClaudeProcessForTest(t, home, 200, "session-after", "interactive")
	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-after" {
		t.Fatalf("after /clear the pane has %q", got)
	}
}

// A record that is not of a person's session, or not of this process, says
// nothing about the pane.
func TestAnUnusableClaudeRecordSaysNothing(t *testing.T) {
	for name, write := range map[string]func(home string){
		"a run of a program": func(home string) { writeClaudeProcessForTest(t, home, 200, "session-other", "print") },
		"a bad identifier":   func(home string) { writeClaudeProcessForTest(t, home, 200, "../elsewhere", "interactive") },
		"another process": func(home string) {
			writeClaudeProcessForTest(t, home, 300, "session-other", "interactive")
			_ = os.Rename(filepath.Join(home, ".claude", "sessions", "300.json"), filepath.Join(home, ".claude", "sessions", "200.json"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			fake := startFakeHerdr(t, home)
			fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "session-before", "")
			fake.processes = map[string][]map[string]any{"w1:p1": {{"pid": 200, "name": "claude"}}}
			write(home)
			if got := sessionOfPaneForTest(t, NewHerdr(home), "w1:p1"); got != "session-before" {
				t.Errorf("the pane has %q", got)
			}
		})
	}
}
