package cmd

import (
	"context"
	"testing"

	"github.com/urfave/cli/v3"
)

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
		if named := ownSession(); named != each.named {
			t.Errorf("%s: %q, want %q", name, named, each.named)
		}
	}
}

func TestAHookOfCodexNamesItsSessionAndNotThePaneOfTheSharedProcess(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	for tool, named := range map[string]string{"codex": "session-1", "claude-code": "w1:p1"} {
		event := &hookEvent{SessionID: "session-1", Directory: t.TempDir()}
		event.namePane(tool)
		if place := codingPlaceOf(context.Background(), &cli.Command{}, event); place.PaneID != named || place.SessionID != "session-1" {
			t.Errorf("%s: %+v", tool, place)
		}
	}
	t.Setenv("HERDR_PANE_ID", "")
	event := &hookEvent{SessionID: "session-1"}
	if event.namePane("codex"); event.paneID != "" {
		t.Errorf("outside herdr: %q", event.paneID)
	}
}
