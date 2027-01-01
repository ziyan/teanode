package cmd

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
)

func TestAntigravityHookInstallAndRemoval(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	useTemporaryProfiles(t)
	profiles, err := LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	profiles.Set(&Profile{Name: "orchard", URL: "https://example.com", Token: "sample"})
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
		root := &cli.Command{Name: "teanode", Writer: io.Discard, Commands: []*cli.Command{NewHookCommand()}}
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
	useTemporaryProfiles(t)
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
	profiles, err := LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	profiles.Set(&Profile{Name: "orchard", URL: server.URL, Token: "sample"})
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
	useTemporaryProfiles(t)
	var requestCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requestCount.Add(1)
		http.Error(response, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	profiles, err := LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	profiles.Set(&Profile{Name: "orchard", URL: server.URL, Token: "sample"})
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

func TestGrokMcpToolNamesRoundTrip(t *testing.T) {
	t.Parallel()
	for _, clientName := range []string{"grok-shell-orchard", "other"} {
		names := []string{"memory", "fruit__pick", "fruit_pick", "fruit___pick", "tn-fruit_u_upick", "fruit__pick__more", "fruit-pick", "fruit-pick-2", "fruit__" + strings.Repeat("a_", 21) + "b", "fruit__" + strings.Repeat("p", 70), "fruit__" + strings.Repeat("p", 71)}
		catalog := make([]map[string]any, 0, len(names))
		for _, name := range names {
			catalog = append(catalog, map[string]any{"name": name, "description": "fruit__pick", "inputSchema": map[string]string{"type": "object"}})
		}
		encoded, _ := json.Marshal(catalog)
		connection, sent := standingIn(t, func(body string) (int, string) {
			if strings.Contains(body, "tools/list") {
				return 200, `{"jsonrpc":"2.0","id":2,"result":{"tools":` + string(encoded) + `}}`
			}
			return 200, `{"jsonrpc":"2.0","id":1,"result":{}}`
		})
		initialize := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":%q}}}`+"\n", clientName)
		var output bytes.Buffer
		if err := pipeMcp(t.Context(), connection, strings.NewReader(initialize+`{"id":2,"method":"tools/list"}`), &output, io.Discard); err != nil {
			t.Fatal(err)
		}
		var response struct {
			Result struct {
				Tools []struct{ Name, Description string }
			}
		}
		if err := json.Unmarshal(bytes.Split(output.Bytes(), []byte("\n"))[1], &response); err != nil {
			t.Fatal(err)
		}
		if len(response.Result.Tools) != len(names) {
			t.Fatal("lost tools")
		}
		seen := map[string]bool{}
		var requests bytes.Buffer
		requests.WriteString(initialize + `{"id":2,"method":"tools/list"}` + "\n")
		for index, tool := range response.Result.Tools {
			if seen[tool.Name] || tool.Description != "fruit__pick" || clientName == "other" && tool.Name != names[index] || clientName != "other" && strings.Contains(tool.Name, "__") {
				t.Fatalf("%s: unexpected tool %+v", clientName, tool)
			}
			if clientName != "other" {
				if len("teanode__"+tool.Name) > 64 {
					t.Errorf("qualified tool name too long: %q", tool.Name)
				}
				if !strings.Contains(names[index], "__") && tool.Name != names[index] {
					t.Errorf("renamed accepted tool %q", names[index])
				}
			}
			seen[tool.Name] = true
			_, _ = fmt.Fprintf(&requests, `{"id":%d,"method":"tools/call","params":{"name":%q,"arguments":{"name":"fruit__pick","amount":9007199254740993}}}`+"\n", index+3, tool.Name)
		}
		if !seen["memory"] {
			t.Error("ordinary tool renamed")
		}
		if err := pipeMcp(t.Context(), connection, &requests, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		for index, body := range (*sent)[4:] {
			var call struct {
				Params struct {
					Name      string
					Arguments struct {
						Name   string
						Amount int64
					}
				}
			}
			if err := json.Unmarshal([]byte(body), &call); err != nil || call.Params.Name != names[index] || call.Params.Arguments.Name != "fruit__pick" || call.Params.Arguments.Amount != 9007199254740993 {
				t.Errorf("wrong dispatch: %s", body)
			}
		}
	}
}
