package hook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/cmd/cmdtest"
)

func TestAntigravityHookInstallAndRemoval(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cmdtest.UseTemporaryProfiles(t)
	profiles, err := cmd.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	profiles.Set(&cmd.Profile{Name: "orchard", URL: "https://example.com", Token: "sample"})
	if err := profiles.Save(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, ".gemini", "config", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"notes":{"SessionStart":[{"command":"keep"}]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"install", "install", "uninstall"} {
		root := &cli.Command{Name: "teanode", Writer: io.Discard, Commands: []*cli.Command{NewCommand()}}
		if err := root.Run(t.Context(), []string{"teanode", "hook", action, "antigravity"}); err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var definitions map[string]map[string][]struct{ Command string }
		if err := json.Unmarshal(content, &definitions); err != nil {
			t.Fatal(err)
		}
		if len(definitions["notes"]["SessionStart"]) != 1 || definitions["notes"]["SessionStart"][0].Command != "keep" {
			t.Fatal("unrelated hook changed")
		}
		if action == "uninstall" {
			if len(definitions) != 1 {
				t.Fatalf("left hooks %s", content)
			}
			continue
		}
		for _, event := range []string{"SessionStart", "PreInvocation"} {
			hooks := definitions["teanode-memory"][event]
			if len(hooks) != 1 || !strings.Contains(hooks[0].Command, "--profile orchard hook antigravity") {
				t.Fatalf("wrong %s handler: %s", event, content)
			}
		}
	}
}

func TestAntigravityReceivesMemoryOncePerPrompt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	cmdtest.UseTemporaryProfiles(t)
	calls := make(chan string, 6)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		var query struct {
			Query     string
			Variables struct {
				Directory, Prompt string
				ShownPaths        []string
			}
		}
		if err := json.NewDecoder(request.Body).Decode(&query); err != nil {
			t.Error(err)
			return
		}
		if query.Variables.Directory != home {
			t.Errorf("wrong directory %q", query.Variables.Directory)
		}
		operation := "ReadAgentCodingContext"
		if strings.Contains(query.Query, "RecallAgentCodingMemory") {
			operation = "RecallAgentCodingMemory"
			if len(query.Variables.ShownPaths) != 1 || query.Variables.Prompt != "count the pears" {
				t.Errorf("wrong recall: %+v", query.Variables)
			}
		}
		calls <- operation
		response.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(response, `{"data":{%q:{"text":%q,"shownPaths":["fruit"]}}}`, operation, operation)
	}))
	defer server.Close()
	profiles, err := cmd.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	profiles.Set(&cmd.Profile{Name: "orchard", URL: server.URL, Token: "sample"})
	if err := profiles.Save(); err != nil {
		t.Fatal(err)
	}
	command := &cli.Command{Flags: []cli.Flag{&cli.StringFlag{Name: "profile", Value: "orchard"}}}
	for index, eventName := range []string{"SessionStart", "PreInvocation", "PreInvocation"} {
		input := fmt.Sprintf(`{"conversationId":"orchard","hookEventName":%q,"workspacePaths":[%q],"lastUserInput":"count the pears","invocationNum":%d}`, eventName, home, index)
		var output bytes.Buffer
		if err := answerHook(t.Context(), command, "antigravity", strings.NewReader(input), &output); err != nil {
			t.Fatal(err)
		}
		if index == 2 {
			if output.Len() != 0 || len(calls) != 0 {
				t.Error("same prompt recalled twice")
			}
			continue
		}
		var answer struct {
			InjectSteps []struct {
				SystemMessage struct{ SystemMessage string }
			}
		}
		if err := json.Unmarshal(output.Bytes(), &answer); err != nil || len(answer.InjectSteps) != 1 || len(calls) != 1 {
			t.Fatalf("missing memory: %s (%v)", output.String(), err)
		}
		if got := answer.InjectSteps[0].SystemMessage.SystemMessage; got != <-calls {
			t.Errorf("unexpected memory %q", got)
		}
	}
}

func TestAntigravityDoesNotRetryFailedRecallOnEveryInvocation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	cmdtest.UseTemporaryProfiles(t)
	var requestCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requestCount.Add(1)
		http.Error(response, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	profiles, err := cmd.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	profiles.Set(&cmd.Profile{Name: "orchard", URL: server.URL, Token: "sample"})
	if err := profiles.Save(); err != nil {
		t.Fatal(err)
	}
	command := &cli.Command{Flags: []cli.Flag{&cli.StringFlag{Name: "profile", Value: "orchard"}}}
	for index, prompt := range []string{"count the pears", "count the pears", "count the plums"} {
		input := fmt.Sprintf(`{"conversationId":"orchard","hookEventName":"PreInvocation","cwd":%q,"lastUserInput":%q}`, home, prompt)
		err := answerHook(t.Context(), command, "antigravity", strings.NewReader(input), io.Discard)
		if (err == nil) != (index == 1) {
			t.Errorf("invocation %d: %v", index, err)
		}
	}
	if got := requestCount.Load(); got != 2 {
		t.Errorf("got %d attempts for two prompts", got)
	}
}
