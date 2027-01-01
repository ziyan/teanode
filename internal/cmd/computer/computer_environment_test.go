package computer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/computer"
)

func TestComputerDropsTheStartingSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	variables := []string{
		"HERDR_PANE_ID", "HERDR_TAB_ID", "HERDR_WORKSPACE_ID", "HERDR_SOCKET",
		"CODEX_SESSION_ID", "CODEX_THREAD_ID", "CLAUDE_CODE_SESSION_ID", "CLAUDECODE",
		"GROK_SESSION_ID", "GROK_CONVERSATION_ID", "AGY_SESSION_ID", "AGY_CONVERSATION_ID",
		"ANTIGRAVITY_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID", "GEMINI_SESSION_ID",
	}
	inheritSession := func(t *testing.T) {
		for _, entry := range os.Environ() {
			if strings.HasPrefix(entry, "HERDR_") {
				name, setting, _ := strings.Cut(entry, "=")
				t.Setenv(name, setting)
			}
		}
		for _, name := range variables {
			t.Setenv(name, "inherited")
		}
	}
	t.Run("start", func(t *testing.T) {
		inheritSession(t)
		// Stop at profile validation, before spawning a detached child.
		root := &cli.Command{Name: "fixture", Flags: []cli.Flag{&cli.StringFlag{Name: "profile", Value: cmd.LocalProfileName}}, Commands: []*cli.Command{NewCommand()}}
		if err := root.Run(t.Context(), []string{"fixture", "computer", "start"}); err == nil || !strings.Contains(err.Error(), "signs in as you") {
			t.Fatalf("unexpected startup result: %v", err)
		}
		for _, name := range variables {
			if _, ok := os.LookupEnv(name); ok {
				t.Errorf("kept %s", name)
			}
		}
	})
	inheritSession(t)
	connections := make(chan *websocket.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		var upgrader websocket.Upgrader
		connection, err := upgrader.Upgrade(response, request, nil)
		if err != nil {
			t.Error(err)
			return
		}
		connections <- connection
	}))
	defer server.Close()
	root := &cli.Command{Name: "fixture", Flags: []cli.Flag{&cli.StringFlag{Name: "url", Value: server.URL}, &cli.StringFlag{Name: "token", Value: "fixture-token"}}, Commands: []*cli.Command{NewCommand()}}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	stopped := make(chan error, 1)
	go func() { stopped <- root.Run(ctx, []string{"fixture", "computer", "daemon"}) }()
	var connection *websocket.Conn
	select {
	case connection = <-connections:
	case err := <-stopped:
		cancel()
		t.Fatalf("daemon stopped: %v", err)
	case <-ctx.Done():
		cancel()
		t.Fatal("daemon did not connect")
	}
	defer func() {
		cancel()
		_ = connection.Close()
		if err := <-stopped; err != nil {
			t.Error(err)
		}
	}()
	if err := connection.SetReadDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var hello struct{ Home string }
	if err := connection.ReadJSON(&hello); err != nil || hello.Home != home {
		t.Fatalf("daemon home: %q %v", hello.Home, err)
	}
	if err := connection.WriteJSON(map[string]any{"type": "welcome", "protocol": computer.Protocol}); err != nil {
		t.Fatal(err)
	}
	probe := "for name in " + strings.Join(variables, " ") + "; do if printenv \"$name\" >/dev/null; then echo \"$name\"; fi; done; echo done"
	for index, expectedType := range []string{"result", "background"} {
		arguments := computer.ShellArguments{Command: probe, IsBackground: expectedType == "background"}
		if err := connection.WriteJSON(map[string]any{"type": "act", "id": index + 1, "action": "shell", "args": arguments}); err != nil {
			t.Fatal(err)
		}
		for {
			var reply struct {
				Type  string
				Error string
				Data  computer.ShellResult
			}
			if err := connection.ReadJSON(&reply); err != nil {
				t.Fatal(err)
			}
			if reply.Error != "" {
				t.Fatal(reply.Error)
			}
			if reply.Type != expectedType {
				continue
			}
			if reply.Data.Stdout != "done\n" || reply.Data.Stderr != "" || reply.Data.ExitCode != 0 {
				t.Errorf("%s: %+v", expectedType, reply.Data)
			}
			break
		}
	}
}
