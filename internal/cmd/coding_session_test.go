package cmd

import "testing"

func TestACommandNamesTheCodingSessionItRunsIn(t *testing.T) {
	for name, each := range map[string]struct{ codexSession, codexThread, pane, named string }{
		"claude in a pane":              {"", "", "w1:p1", "w1:p1"},
		"codex, with another's pane":    {"session-1", "session-1", "w1:p1", "session-1"},
		"a subagent of codex":           {"session-1", "thread-2", "w1:p1", "session-1"},
		"codex that tells the thread":   {"", "thread-2", "w1:p1", "thread-2"},
		"a terminal of no session here": {"", "", "", ""},
	} {
		t.Setenv("CODEX_SESSION_ID", each.codexSession)
		t.Setenv("CODEX_THREAD_ID", each.codexThread)
		t.Setenv("HERDR_PANE_ID", each.pane)
		if named := OwnSession(); named != each.named {
			t.Errorf("%s: %q, want %q", name, named, each.named)
		}
	}
}
