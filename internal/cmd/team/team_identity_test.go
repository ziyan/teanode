package team

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/cmd"
)

func TestTeamCommandsIdentifyTheCallerSeparatelyFromTheTarget(t *testing.T) {
	t.Setenv("TEANODE_COMPUTER_NAME", "orchard")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	t.Setenv(cmd.GrokSessionVariable, "")
	t.Setenv("CODEX_SESSION_ID", "conversation-1")
	t.Setenv("CODEX_THREAD_ID", "child-thread")
	t.Setenv("HERDR_PANE_ID", "w1:p2")
	const runUrl = "https://github.com/example/garden/actions/runs/3"
	for _, arguments := range [][]string{{"ready", "--text", "tests passed", "https://github.com/example/garden/pull/1"}, {"tell", "--urgent", "report"}, {"inbox"}, {"progress", "0.4", "checking"}, {"ask", "Which path?"}, {"report", "checking"}, {"watch", "--computer", "garden", "tree"}, {"watch", "--stop", runUrl}} {
		t.Run(arguments[0], func(t *testing.T) {
			requests := make(chan map[string]any, 1)
			server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
				var document struct{ Variables map[string]any }
				if err := json.NewDecoder(request.Body).Decode(&document); err != nil {
					t.Error(err)
				}
				requests <- document.Variables
				http.Error(response, "stop after recording the request", http.StatusBadRequest)
			}))
			defer server.Close()
			root := &cli.Command{Name: "fixture", Flags: []cli.Flag{&cli.StringFlag{Name: "url", Value: server.URL}, &cli.StringFlag{Name: "token", Value: "fixture-token"}}, Commands: []*cli.Command{NewCommand()}}
			err := root.Run(t.Context(), append([]string{"fixture", "team"}, arguments...))
			select {
			case variables := <-requests:
				if variables["computer"] != "orchard" || variables["codingSessionId"] != "conversation-1" || variables["pane"] != "" {
					t.Errorf("caller computer %q, conversation %q, pane %q", variables["computer"], variables["codingSessionId"], variables["pane"])
				}
				if arguments[0] == "watch" && arguments[1] == "--stop" {
					if variables["changeUrl"] != runUrl || variables["isStopped"] != true || variables["targetPane"] != "" {
						t.Errorf("stop run: %+v", variables)
					}
				} else if arguments[0] == "watch" && variables["targetComputer"] != "garden" {
					t.Errorf("target computer %q", variables["targetComputer"])
				}
			default:
				t.Fatalf("no request: %v", err)
			}
		})
	}
}

func TestTeamCallerRefusesAnInheritedPaneAndConflictingIDs(t *testing.T) {
	for _, name := range []string{"CODEX_SESSION_ID", "CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID", cmd.GrokSessionVariable} {
		t.Setenv(name, "")
	}
	t.Setenv("HERDR_PANE_ID", "w1:p1")
	root := &cli.Command{Name: "fixture", Commands: []*cli.Command{NewCommand()}}
	if err := root.Run(t.Context(), []string{"fixture", "team", "progress", "0.4", "checking"}); err == nil || err.Error() != "cannot tell which session this is, so use --session or the team tool" {
		t.Errorf("progress: %v", err)
	}
	command := &cli.Command{}
	if _, _, _, err := teamCaller(command); err == nil {
		t.Error("used an inherited pane without a conversation")
	}
	t.Setenv("CODEX_SESSION_ID", "conversation-a")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "conversation-b")
	if _, _, _, err := teamCaller(command); err == nil {
		t.Error("guessed between different conversations")
	}
}
