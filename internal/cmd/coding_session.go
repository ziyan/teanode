package cmd

import (
	"cmp"
	"os"
	"strings"
)

// GrokSessionVariable is the session Grok names to every hook it runs.
const GrokSessionVariable = "GROK_SESSION_ID"

// PaneVariable is where herdr tells a program in one of its panes which pane
// that is.
const PaneVariable = "HERDR_PANE_ID"

// OwnSession names the coding session this program was started by, or is "".
// Codex runs the commands of all its sessions in one process, which has the pane
// it was itself started in, so its own name for the session goes first.
func OwnSession() string {
	return cmp.Or(CodexSession(), os.Getenv(PaneVariable))
}

// CodexSession identifies the parent session. A subagent has its own thread within the parent session.
func CodexSession() string {
	return cmp.Or(strings.TrimSpace(os.Getenv("CODEX_SESSION_ID")), strings.TrimSpace(os.Getenv("CODEX_THREAD_ID")))
}
