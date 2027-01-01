package computer

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// fakeHerdr answers herdr's socket from what a test sets, and records what
// it was asked to press and type.
type fakeHerdr struct {
	mutex      sync.Mutex
	agents     []map[string]any
	workspaces []map[string]any
	tabs       []map[string]any
	screens    map[string]string
	// coloredScreens are the screens as a read asking for colors sees them.
	coloredScreens map[string]string
	pressed        []string
	typed          []string
	prompted       []string
	// created is what was opened, started and closed, in order.
	created []string
	// startRefusals are the codes agent.start is refused with, one a call,
	// before it starts the agent.
	startRefusals []string
	// afterKeys, when set, changes the screens once keys are pressed.
	afterKeys func(paneId string, keys []string)
	// afterText, when set, changes the screens after a paste.
	afterText func(paneId, pastedText string)
	// stateChangeCount is herdr's state_change_seq, moved by every setAgent.
	stateChangeCount int
	// readCounts are how many times each pane's screen was read.
	readCounts map[string]int
	// processes are what runs in the foreground of each pane.
	processes map[string][]map[string]any
}

func startFakeHerdr(t *testing.T, home string) *fakeHerdr {
	t.Helper()
	fake := &fakeHerdr{screens: map[string]string{}, coloredScreens: map[string]string{}, readCounts: map[string]int{}}
	path := filepath.Join(home, ".config", "herdr", "herdr.sock")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go fake.serve(connection)
		}
	}()
	return fake
}

func (self *fakeHerdr) serve(connection net.Conn) {
	defer func() { _ = connection.Close() }()
	line, err := bufio.NewReader(connection).ReadBytes('\n')
	if err != nil {
		return
	}
	var request struct {
		ID         string         `json:"id"`
		Method     string         `json:"method"`
		Parameters map[string]any `json:"params"`
	}
	_ = json.Unmarshal(line, &request)
	var result any = map[string]any{"type": "ok"}
	var failure map[string]any
	var refusal map[string]any
	target, _ := request.Parameters["target"].(string)
	func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		switch request.Method {
		case "agent.list":
			result = map[string]any{"type": "agent_list", "agents": self.agents}
		case "workspace.list":
			result = map[string]any{"type": "workspace_list", "workspaces": self.workspaces}
		case "tab.list":
			result = map[string]any{"type": "tab_list", "tabs": self.tabs}
		case "agent.read":
			self.readCounts[target]++
			text := self.screens[target]
			if request.Parameters["format"] == "ansi" && request.Parameters["strip_ansi"] == false {
				text = self.coloredScreens[target]
			}
			result = map[string]any{"type": "pane_read", "read": map[string]any{"pane_id": target, "text": text}}
		case "agent.send_keys":
			var keys []string
			for _, key := range request.Parameters["keys"].([]any) {
				keys = append(keys, key.(string))
			}
			self.pressed = append(self.pressed, strings.Join(keys, " "))
			if self.afterKeys != nil {
				self.afterKeys(target, keys)
			}
		case "workspace.create", "tab.create":
			entry := request.Method + " " + fmt.Sprint(request.Parameters["cwd"]) + " " + fmt.Sprint(request.Parameters["label"])
			if workspaceId, ok := request.Parameters["workspace_id"].(string); ok {
				entry += " in " + workspaceId
			}
			self.created = append(self.created, entry)
			result = map[string]any{"root_pane": map[string]any{"pane_id": "w9:p1"}}
		case "agent.start":
			if len(self.startRefusals) > 0 {
				self.created = append(self.created, "refused "+self.startRefusals[0])
				refusal = map[string]any{"id": request.ID, "error": map[string]any{"code": self.startRefusals[0], "message": "refused"}}
				self.startRefusals = self.startRefusals[1:]
				return
			}
			self.created = append(self.created, "start "+fmt.Sprint(request.Parameters["kind"])+" "+fmt.Sprint(request.Parameters["name"]))
			self.agents = append(self.agents, map[string]any{"pane_id": "w9:p1", "agent": request.Parameters["kind"], "agent_status": "idle", "name": request.Parameters["name"]})
			self.screens["w9:p1"] = ""
		case "agent.focus":
			self.created = append(self.created, "focus "+target)
			// Herdr shows the agent's tab, in its workspace.
			for _, agent := range self.agents {
				if agent["pane_id"] != target {
					continue
				}
				for _, workspace := range self.workspaces {
					workspace["focused"] = workspace["workspace_id"] == agent["workspace_id"]
					if workspace["focused"] == true {
						workspace["active_tab_id"] = agent["tab_id"]
					}
				}
				for _, tab := range self.tabs {
					tab["focused"] = tab["tab_id"] == agent["tab_id"]
				}
			}
		case "pane.close":
			self.created = append(self.created, "close "+fmt.Sprint(request.Parameters["pane_id"]))
			self.agents = slices.DeleteFunc(self.agents, func(each map[string]any) bool { return each["pane_id"] == request.Parameters["pane_id"] })
		case "pane.process_info":
			paneId, _ := request.Parameters["pane_id"].(string)
			result = map[string]any{"type": "pane_process_info", "process_info": map[string]any{"pane_id": paneId, "foreground_processes": self.processes[paneId]}}
		case "pane.send_text":
			pastedText := request.Parameters["text"].(string)
			self.typed = append(self.typed, pastedText)
			if self.afterText != nil {
				self.afterText(request.Parameters["pane_id"].(string), pastedText)
			}
		case "agent.prompt":
			self.prompted = append(self.prompted, request.Parameters["text"].(string))
		default:
			failure = map[string]any{"code": "invalid_request", "message": "unknown variant " + request.Method}
		}
	}()
	if refusal != nil {
		data, _ := json.Marshal(refusal)
		_, _ = connection.Write(append(data, '\n'))
		return
	}
	answer := map[string]any{"id": request.ID, "result": result}
	if failure != nil {
		// As herdr refuses a request it cannot read: without its id.
		answer = map[string]any{"id": "", "error": failure}
	}
	data, _ := json.Marshal(answer)
	_, _ = connection.Write(append(data, '\n'))
}

// setAgentDirectory says which directory herdr reports a pane's agent in.
func (self *fakeHerdr) setAgentDirectory(paneId, directory string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	for _, agent := range self.agents {
		if agent["pane_id"] == paneId {
			agent["cwd"] = directory
		}
	}
}

func (self *fakeHerdr) setAgent(paneId, codingAgentKind, herdrStatus, codingSessionId, screen string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.stateChangeCount++
	agent := map[string]any{"pane_id": paneId, "agent": codingAgentKind, "agent_status": herdrStatus,
		"cwd": "~/src/example", "terminal_title_stripped": "Example work", "state_change_seq": self.stateChangeCount}
	if codingSessionId != "" {
		agent["agent_session"] = map[string]any{"value": codingSessionId}
	}
	self.agents = slices.DeleteFunc(self.agents, func(each map[string]any) bool { return each["pane_id"] == paneId })
	self.agents = append(self.agents, agent)
	self.screens[paneId] = screen
}

func (self *fakeHerdr) recorded() (pressed, typed, prompted []string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return slices.Clone(self.pressed), slices.Clone(self.typed), slices.Clone(self.prompted)
}

func listForTest(t *testing.T, herdr *Herdr) []*HerdrSession {
	t.Helper()
	listed, err := RunHerdr(context.Background(), herdr, "herdr_list", &HerdrArguments{})
	if err != nil {
		t.Fatal(err)
	}
	return listed.([]*HerdrSession)
}

func TestAClaudeQuestionHerdrCallsIdleIsAsking(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-single"))
	fake.setAgent("w1:p2", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	fake.setAgent("w1:p3", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-working"))
	sessions := listForTest(t, NewHerdr(home))
	if len(sessions) != 3 {
		t.Fatalf("listed %d", len(sessions))
	}
	if sessions[0].HerdrSessionState != HerdrSessionStateAsking || sessions[0].Question == nil || sessions[0].HerdrAgentStatus != "idle" {
		t.Errorf("the pane with a form: %+v", sessions[0])
	}
	if sessions[1].HerdrSessionState != HerdrSessionStateIdle || sessions[1].Question != nil {
		t.Errorf("the idle pane: %+v", sessions[1])
	}
	if sessions[2].HerdrSessionState != HerdrSessionStateWorking {
		t.Errorf("the pane that says esc to interrupt: %+v", sessions[2])
	}
}

const codexHistoryAsking = `{"type":"event_msg","payload":{"type":"task_started"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>cwd</environment_context>"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Pick a fruit for the example."}]}}
{"type":"response_item","payload":{"type":"function_call","name":"request_user_input","call_id":"call-1","arguments":"{\"questions\":[{\"title\":\"Which fruit should we pick?\",\"options\":[\"Apple\",\"Banana\"]}]}"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"call-1","output":"{\"accepted\":true}"}}
{"type":"event_msg","payload":{"type":"task_complete"}}
`

func writeCodexHistory(t *testing.T, home, codingSessionId, text string) string {
	t.Helper()
	path := filepath.Join(home, ".codex", "sessions", "2026", "01", "02", "rollout-2026-01-02T03-04-05-"+codingSessionId+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestACodexQuestionIsReadFromItsHistoryAndAnsweredByTyping(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	writeCodexHistory(t, home, "0000-aaaa", codexHistoryAsking)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "0000-aaaa", readHerdrFixture(t, "codex-idle"))
	herdr := NewHerdr(home)
	session := listForTest(t, herdr)[0]
	if session.HerdrSessionState != HerdrSessionStateAsking || session.Question == nil || !session.Question.IsFromTranscript {
		t.Fatalf("%+v", session)
	}
	if got := strings.Join(optionLabels(session.Question), "|"); got != "Apple|Banana|Type something" {
		t.Errorf("options %s", got)
	}
	answer, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{
		PaneID: "w1:p1", QuestionFingerprint: session.Question.QuestionFingerprint, OptionNumbers: []int{2},
	})
	if err != nil {
		t.Fatal(err)
	}
	pressed, typed, _ := fake.recorded()
	if !slices.Equal(typed, []string{"Banana"}) || !slices.Equal(pressed, []string{"enter"}) {
		t.Errorf("typed %v, pressed %v", typed, pressed)
	}
	if answer.(*HerdrAnswerResult).AnsweredWith != "2. Banana" {
		t.Errorf("%+v", answer)
	}
}

func TestACodexQuestionTheyAnsweredIsNoLongerWaiting(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	writeCodexHistory(t, home, "0000-bbbb", codexHistoryAsking+
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Banana"}]}}`+"\n")
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "0000-bbbb", readHerdrFixture(t, "codex-idle"))
	if session := listForTest(t, NewHerdr(home))[0]; session.Question != nil || session.HerdrSessionState != HerdrSessionStateIdle {
		t.Errorf("%+v", session)
	}
}

func TestACodexQuestionItsToolRefusedIsNotWaiting(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	writeCodexHistory(t, home, "0000-cccc", strings.Replace(codexHistoryAsking, `"output":"{\"accepted\":true}"`, `"output":"request_user_input is unavailable in this mode"`, 1))
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "0000-cccc", readHerdrFixture(t, "codex-idle"))
	if session := listForTest(t, NewHerdr(home))[0]; session.Question != nil {
		t.Errorf("%+v", session.Question)
	}
}

func TestSendIsRefusedWhileAskingAndReachesASessionAtWork(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-single"))
	fake.setAgent("w1:p2", CodingAgentKindClaude, "working", "", readHerdrFixture(t, "claude-working"))
	fake.setAgent("w1:p3", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	herdr := NewHerdr(home)
	ctx := context.Background()
	if _, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p1", Text: "go on"}); err == nil || !strings.Contains(err.Error(), "asking a question") {
		t.Errorf("asking: %v", err)
	}
	// A session at work reads it in its turn.
	if _, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p2", Text: "and then this"}); err != nil {
		t.Errorf("working: %v", err)
	}
	if _, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p3", Text: "go on"}); err != nil {
		t.Errorf("idle: %v", err)
	}
	if _, _, prompted := fake.recorded(); !slices.Equal(prompted, []string{"and then this", "go on"}) {
		t.Errorf("prompted %v", prompted)
	}
}

func TestFilesSentWithTextAreWrittenAndNamedTheWayEachAgentOpensThem(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	fake.setAgent("w1:p2", CodingAgentKindCodex, "idle", "", readHerdrFixture(t, "codex-idle"))
	fake.setAgent("w1:p3", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-single"))
	herdr := NewHerdr(home)
	ctx := context.Background()
	// A send of an earlier week, long since read.
	stale := filepath.Join(home, herdrSentFilesPath, "20000101-000000-abcdef")
	if err := os.MkdirAll(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(stale, time.Now().Add(-8*24*time.Hour), time.Now().Add(-8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	// Claude Code asks before it reads a path outside its directory, but
	// not one named with @; a space in a name would end the path. The names
	// go before the words, since a prompt that ends with one leaves Claude
	// Code's list of files open and the enter picks from it.
	sent, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p1", Text: "what is wrong here?",
		HerdrFiles: []*HerdrFile{{FileName: "error screen.png", FileContent: []byte("picture")}, {FileName: "../notes.txt", FileContent: []byte("notes")}}})
	if err != nil {
		t.Fatal(err)
	}
	filePaths := sent.(*HerdrSendResult).FilePaths
	if len(filePaths) != 2 || filepath.Base(filePaths[0]) != "error_screen.png" || filepath.Base(filePaths[1]) != "notes.txt" ||
		filepath.Dir(filePaths[0]) != filepath.Dir(filePaths[1]) || !strings.HasPrefix(filePaths[0], filepath.Join(home, herdrSentFilesPath)+"/") {
		t.Fatalf("written at %v", filePaths)
	}
	if content, err := os.ReadFile(filePaths[0]); err != nil || string(content) != "picture" {
		t.Errorf("%q, %v", content, err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the old send is kept: %v", err)
	}
	// Codex reads a path as it is; the file alone is a send too.
	sent, err = RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p2", HerdrFiles: []*HerdrFile{{FileName: "", FileContent: []byte("x")}}})
	if err != nil {
		t.Fatal(err)
	}
	codexPath := sent.(*HerdrSendResult).FilePaths[0]
	if filepath.Base(codexPath) != "file-1" {
		t.Errorf("unnamed file written as %s", codexPath)
	}
	// Pictures alone go as their paths, which Claude Code attaches; an @
	// picture at the end never finishes pasting.
	sent, err = RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p1",
		HerdrFiles: []*HerdrFile{{FileName: "before.png", FileContent: []byte("x")}, {FileName: "after.JPG", FileContent: []byte("y")}}})
	if err != nil {
		t.Fatal(err)
	}
	picturePaths := sent.(*HerdrSendResult).FilePaths
	// Other files alone end with an @ name, so enter is pressed again; the
	// pictures among them go first.
	sent, err = RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p1",
		HerdrFiles: []*HerdrFile{{FileName: "notes.txt", FileContent: []byte("x")}, {FileName: "screen.png", FileContent: []byte("y")}}})
	if err != nil {
		t.Fatal(err)
	}
	mixedPaths := sent.(*HerdrSendResult).FilePaths
	pressed, _, prompted := fake.recorded()
	if want := []string{
		"@" + filePaths[0] + " @" + filePaths[1] + " what is wrong here?",
		codexPath,
		picturePaths[0] + " " + picturePaths[1],
		"@" + mixedPaths[1] + " @" + mixedPaths[0],
	}; !slices.Equal(prompted, want) {
		t.Errorf("prompted %q, want %q", prompted, want)
	}
	if !slices.Equal(pressed, []string{"enter"}) {
		t.Errorf("pressed %q, want one enter after the files sent alone", pressed)
	}
	// Nothing is written for a session that asks.
	before, _ := os.ReadDir(filepath.Join(home, herdrSentFilesPath))
	if _, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p3", HerdrFiles: []*HerdrFile{{FileName: "a.png", FileContent: []byte("x")}}}); err == nil {
		t.Error("a session that asks took the files")
	}
	if after, _ := os.ReadDir(filepath.Join(home, herdrSentFilesPath)); len(after) != len(before) {
		t.Errorf("%d sends written, then %d", len(before), len(after))
	}
	if _, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p1"}); err == nil {
		t.Error("a send of nothing was typed")
	}
}

func TestAnAnswerToAQuestionThatChangedPressesNothing(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-single"))
	herdr := NewHerdr(home)
	stale := listForTest(t, herdr)[0].Question.QuestionFingerprint
	// Answered at the keyboard, and a second question came.
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-multi"))
	_, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{PaneID: "w1:p1", QuestionFingerprint: stale, OptionNumbers: []int{1}})
	if err == nil || !strings.Contains(err.Error(), "already answered or has changed") {
		t.Errorf("%v", err)
	}
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	if _, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{PaneID: "w1:p1", QuestionFingerprint: stale, OptionNumbers: []int{1}}); err == nil {
		t.Error("an answer to nothing was taken")
	}
	if pressed, typed, _ := fake.recorded(); len(pressed)+len(typed) != 0 {
		t.Errorf("pressed %v, typed %v", pressed, typed)
	}
}

func TestAnAnswerPressesTheOptionsNumberAndTheQuestionGoes(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-tool"))
	idle := readHerdrFixture(t, "claude-idle")
	fake.afterKeys = func(paneId string, keys []string) { fake.screens[paneId] = idle }
	herdr := NewHerdr(home)
	question := listForTest(t, herdr)[0].Question
	answer, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{PaneID: "w1:p1", QuestionFingerprint: question.QuestionFingerprint, OptionNumbers: []int{4}})
	if err != nil {
		t.Fatal(err)
	}
	if pressed, _, _ := fake.recorded(); !slices.Equal(pressed, []string{"4"}) {
		t.Errorf("pressed %v", pressed)
	}
	if result := answer.(*HerdrAnswerResult); !result.IsAnswerAccepted || result.AnsweredWith != "4. No" {
		t.Errorf("%+v", result)
	}
}

func TestTheKeysThatAnswerEachKindOfQuestion(t *testing.T) {
	single := recognizeQuestion(CodingAgentKindClaude, readHerdrFixture(t, "claude-single"))
	several := recognizeQuestion(CodingAgentKindClaude, readHerdrFixture(t, "claude-multi"))
	describe := func(steps []herdrStep) string {
		var said []string
		for _, step := range steps {
			if step.text != "" {
				said = append(said, "type:"+step.text)
			} else {
				said = append(said, strings.Join(step.keys, "+"))
			}
		}
		return strings.Join(said, " ")
	}
	if hasControlCharacters("one\ntwo", true) || !hasControlCharacters("one\ntwo", false) || !hasControlCharacters("go\x1b[A", true) {
		t.Error("control characters are told apart wrongly")
	}
	cases := []struct {
		question      *HerdrQuestion
		optionNumbers []int
		freeText      string
		want          string
	}{
		{single, []int{2}, "", "2"},
		{single, nil, "a pear", "4 type:a pear enter"},
		{single, []int{4}, "a pear", "4 type:a pear enter"},
		{several, []int{1, 3}, "", "1 3 right"},
	}
	for _, each := range cases {
		steps, _, err := answerSteps(each.question, each.optionNumbers, each.freeText)
		if err != nil {
			t.Errorf("%v: %v", each.optionNumbers, err)
			continue
		}
		if got := describe(steps); got != each.want {
			t.Errorf("%v %q: got %q, want %q", each.optionNumbers, each.freeText, got, each.want)
		}
	}
	for _, refused := range []struct {
		optionNumbers []int
		freeText      string
	}{{nil, ""}, {[]int{9}, ""}, {[]int{1, 2}, ""}, {[]int{4}, ""}} {
		if _, _, err := answerSteps(single, refused.optionNumbers, refused.freeText); err == nil {
			t.Errorf("%v %q was taken", refused.optionNumbers, refused.freeText)
		}
	}
}

// countingReader counts the bytes read through it.
type countingReader struct {
	reader    io.ReaderAt
	byteCount int64
}

func (self *countingReader) ReadAt(data []byte, offset int64) (int, error) {
	count, err := self.reader.ReadAt(data, offset)
	self.byteCount += int64(count)
	return count, err
}

func TestALargeHistoryIsReadFromItsEndOnly(t *testing.T) {
	var history strings.Builder
	output := strings.Repeat("x", 4000)
	for history.Len() < 20<<20 {
		fmt.Fprintf(&history, `{"type":"user","message":{"content":[{"type":"tool_result","content":%q}]}}`+"\n", output)
	}
	history.WriteString(`{"type":"user","message":{"content":"Add a test for the empty case."}}` + "\n")
	history.WriteString(`{"type":"assistant","message":{"content":[{"type":"text","text":"Adding it."},{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}` + "\n")
	history.WriteString(`{"type":"user","message":{"content":"<system-reminder>injected</system-reminder>"}}` + "\n")
	data := []byte(history.String())
	reader := &countingReader{reader: strings.NewReader(string(data))}
	turns, isTruncated, err := readTurnsFrom(reader, int64(len(data)), CodingAgentKindClaude, 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	if reader.byteCount > 4*transcriptFirstChunkBytes {
		t.Errorf("read %d bytes of %d", reader.byteCount, len(data))
	}
	var said []string
	for _, turn := range turns {
		said = append(said, turn.HerdrTurnRole+": "+turn.TurnText)
	}
	if got := strings.Join(said, " | "); got != "person: Add a test for the empty case. | agent: Adding it. | tool: Bash: go test ./..." || !isTruncated {
		t.Errorf("%s (truncated %v)", got, isTruncated)
	}
}

// A turn is kept whole, and the older turns are read with an offset.
func TestTurnsAreWholeAndReadOnWithAnOffset(t *testing.T) {
	long := strings.Repeat("word ", 5000)
	var history strings.Builder
	for index := 0; index < 6; index++ {
		fmt.Fprintf(&history, `{"type":"user","message":{"content":"question %d"}}`+"\n", index)
	}
	fmt.Fprintf(&history, `{"type":"assistant","message":{"content":[{"type":"text","text":%q}]}}`+"\n", long)
	data := []byte(history.String())
	reader := strings.NewReader(string(data))

	turns, isTruncated, err := readTurnsFrom(reader, int64(len(data)), CodingAgentKindClaude, 2, 0)
	if err != nil || !isTruncated || len(turns) != 2 || turns[1].TurnText != strings.TrimSpace(long) {
		t.Fatalf("the newest turn is whole: %d turns, truncated %v, %v", len(turns), isTruncated, err)
	}
	turns, isTruncated, err = readTurnsFrom(reader, int64(len(data)), CodingAgentKindClaude, 2, 2)
	if err != nil || !isTruncated || len(turns) != 2 || turns[0].TurnText != "question 3" || turns[1].TurnText != "question 4" {
		t.Fatalf("the two before them: %+v, truncated %v, %v", turns, isTruncated, err)
	}
	turns, isTruncated, err = readTurnsFrom(reader, int64(len(data)), CodingAgentKindClaude, 5, 4)
	if err != nil || isTruncated || len(turns) != 3 || turns[0].TurnText != "question 0" {
		t.Fatalf("the rest, with nothing before it: %+v, truncated %v, %v", turns, isTruncated, err)
	}
}

func TestWithoutHerdrRunningTheActionsSaySo(t *testing.T) {
	_, err := RunHerdr(context.Background(), NewHerdr(t.TempDir()), "herdr_list", &HerdrArguments{})
	if !errors.Is(err, errHerdrNotRunning) {
		t.Errorf("%v", err)
	}
}

func TestAQuestionIsToldWhenItComesAndGoesAndAgainUntilAcknowledged(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	herdr := NewHerdr(home)
	var mutex sync.Mutex
	var told []*HerdrEvent
	stop := herdr.listen(func(event *HerdrEvent) {
		func() {
			mutex.Lock()
			defer mutex.Unlock()
			told = append(told, event)
		}()
	})
	listForTest(t, herdr)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-single"))
	listForTest(t, herdr)
	listForTest(t, herdr)
	// Gone for one look is not yet answered: the form may be redrawing.
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	listForTest(t, herdr)
	func() {
		mutex.Lock()
		defer mutex.Unlock()
		if len(told) != 1 {
			t.Errorf("one look without the form told %d events", len(told))
		}
	}()
	listForTest(t, herdr)
	stop()
	var answeredId string
	func() {
		mutex.Lock()
		defer mutex.Unlock()
		if len(told) != 2 || told[0].HerdrEventKind != HerdrEventKindAsking || told[1].HerdrEventKind != HerdrEventKindAnswered ||
			told[1].HerdrSession.Question.QuestionFingerprint != told[0].HerdrSession.Question.QuestionFingerprint {
			t.Fatalf("told %+v", told)
		}
		answeredId = told[1].HerdrEventID
		told = nil
	}()

	// A reconnect hears again what was not acknowledged, but not a question
	// that was answered while nobody listened; once acknowledged, nothing.
	again := []string{}
	herdr.listen(func(event *HerdrEvent) { again = append(again, event.HerdrEventKind) })()
	if !slices.Equal(again, []string{HerdrEventKindAnswered}) {
		t.Errorf("said again %v", again)
	}
	herdr.acknowledge([]string{answeredId})
	again = []string{}
	herdr.listen(func(event *HerdrEvent) { again = append(again, event.HerdrEventKind) })()
	if len(again) != 0 {
		t.Errorf("after the acknowledgement %v", again)
	}
}

func TestAnUnacknowledgedQuestionIsSaidAgainOnReconnect(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-single"))
	herdr := NewHerdr(home)
	listForTest(t, herdr)
	again := []string{}
	herdr.listen(func(event *HerdrEvent) { again = append(again, event.HerdrEventKind) })()
	if !slices.Equal(again, []string{HerdrEventKindAsking}) {
		t.Errorf("said again %v", again)
	}
}

func TestAQuestionToldBeforeARestartIsNotToldAgain(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-tool"))
	before := NewHerdr(home)
	var told []*HerdrEvent
	stop := before.listen(func(event *HerdrEvent) { told = append(told, event) })
	first := listForTest(t, before)[0].Question.QuestionFingerprint
	stop()
	before.acknowledge([]string{told[0].HerdrEventID})

	after := NewHerdr(home)
	var toldAfter []string
	defer after.listen(func(event *HerdrEvent) { toldAfter = append(toldAfter, event.HerdrEventKind) })()
	if again := listForTest(t, after)[0].Question.QuestionFingerprint; again != first {
		t.Errorf("the fingerprint changed across a restart")
	}
	if len(toldAfter) != 0 {
		t.Errorf("told again after a restart: %v", toldAfter)
	}
}

func TestAScreenThatCouldNotBeReadKeepsItsQuestion(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-tool"))
	herdr := NewHerdr(home)
	var told []string
	defer herdr.listen(func(event *HerdrEvent) { told = append(told, event.HerdrEventKind) })()
	first := listForTest(t, herdr)[0].Question.QuestionFingerprint
	// A screen that fails to read, then one read mid-redraw with no form.
	var unread *HerdrSession
	func() {
		herdr.mutex.Lock()
		defer herdr.mutex.Unlock()
		unread = &HerdrSession{PaneID: "w1:p1", CodingAgentKind: CodingAgentKindClaude, isScreenUnread: true}
		var events []*HerdrEvent
		herdr.recordLocked(unread, &events)
	}()
	if unread.Question == nil || unread.Question.QuestionFingerprint != first {
		t.Errorf("an unread screen lost its question: %+v", unread.Question)
	}
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	if missed := listForTest(t, herdr)[0]; missed.Question == nil || missed.HerdrSessionState != HerdrSessionStateAsking {
		t.Errorf("a form missed for one look was no longer asking: %+v", missed)
	}
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-tool"))
	if again := listForTest(t, herdr)[0].Question.QuestionFingerprint; again != first {
		t.Error("a form missed for one look came back as another question")
	}
	// Asked once, and never said to be answered.
	if !slices.Equal(told, []string{HerdrEventKindAsking}) {
		t.Errorf("told %v", told)
	}
}

func TestTheSameQuestionAskedAgainIsAnotherQuestion(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-tool"))
	herdr := NewHerdr(home)
	first := listForTest(t, herdr)[0].Question.QuestionFingerprint
	if again := listForTest(t, herdr)[0].Question.QuestionFingerprint; again != first {
		t.Fatal("a question still waiting changed its fingerprint")
	}
	// Answered, and gone for two looks, then asked again.
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	listForTest(t, herdr)
	listForTest(t, herdr)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-tool"))
	second := listForTest(t, herdr)[0].Question.QuestionFingerprint
	if second == first {
		t.Fatal("the same approval asked again kept the first one's fingerprint")
	}
	_, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{PaneID: "w1:p1", QuestionFingerprint: first, OptionNumbers: []int{1}})
	if err == nil {
		t.Error("an answer to the first approval was pressed into the second")
	}
	if pressed, _, _ := fake.recorded(); len(pressed) != 0 {
		t.Errorf("pressed %v", pressed)
	}
}

func TestAWatchedSessionIsToldOnceWhenItStopsWorking(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "working", "", readHerdrFixture(t, "claude-working"))
	herdr := NewHerdr(home)
	var told []*HerdrEvent
	defer herdr.listen(func(event *HerdrEvent) { told = append(told, event) })()
	origin := json.RawMessage(`{"conversationId":"c1"}`)
	if _, err := RunHerdr(context.Background(), herdr, "herdr_watch", &HerdrArguments{PaneID: "w1:p1", Origin: origin}); err != nil {
		t.Fatal(err)
	}
	if session := listForTest(t, herdr)[0]; !session.IsWatched {
		t.Errorf("%+v", session)
	}
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	listForTest(t, herdr)
	listForTest(t, herdr)
	if len(told) != 1 || told[0].HerdrEventKind != HerdrEventKindSettled || string(told[0].Origin) != string(origin) {
		t.Errorf("told %+v", told)
	}
}

func TestSetupAddsItsHooksBesideOthersAndRemovalPutsThingsBack(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		t.Fatal(err)
	}
	original := `{
  "model": "example",
  "hooks": {
    "SessionStart": [
      {
        "matcher": "*",
        "hooks": [
          {
            "type": "command",
            "command": "bash '~/example/state-hook' session",
            "timeout": 10
          }
        ]
      }
    ]
  },
  "theme": "dark"
}
`
	if err := os.WriteFile(settingsPath, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := setUpHooks(home, false)
	if err != nil {
		t.Fatal(err)
	}
	installed, _ := os.ReadFile(settingsPath)
	text := string(installed)
	if !result.IsInstalled || !strings.Contains(text, "state-hook' session") || strings.Count(text, "teanode-herdr-hook") != len(hookEventNames) {
		t.Fatalf("%+v\n%s", result, text)
	}
	if strings.Index(text, `"model"`) > strings.Index(text, `"theme"`) {
		t.Errorf("the keys moved:\n%s", text)
	}
	if backup, _ := os.ReadFile(settingsPath + hookBackupSuffix); string(backup) != original {
		t.Errorf("no copy kept")
	}
	// Twice is the same as once.
	if _, err := setUpHooks(home, false); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(settingsPath); string(again) != text {
		t.Errorf("a second setup changed it")
	}
	if _, err := setUpHooks(home, true); err != nil {
		t.Fatal(err)
	}
	removed, _ := os.ReadFile(settingsPath)
	if string(removed) != original {
		t.Errorf("removal left\n%s", removed)
	}
}

func TestTheHooksReportDecidesWorkingAndIdle(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, hookEventsPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	report := func(eventName, codingSessionId string, at int64) string {
		return fmt.Sprintf(`{"hookEventName":%q,"sessionId":%q,"reportedAt":%d}`+"\n", eventName, codingSessionId, at)
	}
	lines := report("UserPromptSubmit", "one", now) + report("Stop", "two", now) + report("PreToolUse", "one", now) +
		report("UserPromptSubmit", "old", now-int64(hookWorkingFresh.Seconds())-60)
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	reports := readHookReports(home)
	for codingSessionId, want := range map[string]string{"one": hookStateWorking, "two": hookStateIdle, "old": hookStateNone, "none": hookStateNone} {
		if got := hookStateOf(reports, codingSessionId, time.Now()); got != want {
			t.Errorf("%s: %q, want %q", codingSessionId, got, want)
		}
	}
}

func TestTheHookScriptReportsOnlyTheEventAndTheSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is a shell script")
	}
	home := t.TempDir()
	if _, err := setUpHooks(home, false); err != nil {
		t.Fatal(err)
	}
	input := "{\n  \"session_id\": \"0000-dddd\",\n  \"prompt\": \"a secret prompt\",\n  \"tool_input\": {\"session_id\": \"0000-eeee\"}\n}\n"
	command := exec.Command("sh", filepath.Join(home, hookScriptPath), "UserPromptSubmit")
	command.Env = append(os.Environ(), "HOME="+home)
	command.Stdin = strings.NewReader(input)
	if output, err := command.CombinedOutput(); err != nil || len(output) != 0 {
		t.Fatalf("the hook said %q: %v", output, err)
	}
	path := filepath.Join(home, hookEventsPath)
	written, _ := os.ReadFile(path)
	if strings.Contains(string(written), "secret") {
		t.Errorf("the hook kept what it was given: %s", written)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the events file is not the person's alone: %v", info.Mode())
	}
	if got := hookStateOf(readHookReports(home), "0000-dddd", time.Now()); got != hookStateWorking {
		t.Errorf("%q from %s", got, written)
	}
}

func TestARequestHerdrCannotReadIsRefusedInHerdrsWords(t *testing.T) {
	home := t.TempDir()
	startFakeHerdr(t, home)
	err := newHerdrClient(home).call(context.Background(), "agent.unknown", map[string]any{}, nil)
	var refused *herdrError
	if !errors.As(err, &refused) || refused.Code != "invalid_request" {
		t.Errorf("%v", err)
	}
}

func TestAFormThatWaitsForEnterAfterTheNumberGetsIt(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "blocked", "", readHerdrFixture(t, "codex-trust"))
	idle := readHerdrFixture(t, "codex-idle")
	// The number only moves the cursor; enter answers.
	fake.afterKeys = func(paneId string, keys []string) {
		if slices.Equal(keys, []string{"enter"}) {
			fake.screens[paneId] = idle
		}
	}
	herdr := NewHerdr(home)
	question := listForTest(t, herdr)[0].Question
	if question == nil || question.CursorOptionNumber != 1 {
		t.Fatalf("%+v", question)
	}
	answer, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{PaneID: "w1:p1", QuestionFingerprint: question.QuestionFingerprint, OptionNumbers: []int{1}})
	if err != nil {
		t.Fatal(err)
	}
	if pressed, _, _ := fake.recorded(); !slices.Equal(pressed, []string{"1", "enter"}) {
		t.Errorf("pressed %v", pressed)
	}
	if !answer.(*HerdrAnswerResult).IsAnswerAccepted {
		t.Error("not accepted")
	}
}

func TestAWatchOutlivesARestartAndSaysWhenItsSessionFinished(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "working", "", readHerdrFixture(t, "claude-working"))
	before := NewHerdr(home)
	origin := json.RawMessage(`{"conversationId":"c1"}`)
	if _, err := RunHerdr(context.Background(), before, "herdr_watch", &HerdrArguments{PaneID: "w1:p1", Origin: origin}); err != nil {
		t.Fatal(err)
	}
	// The program restarts; the session finished meanwhile.
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	after := NewHerdr(home)
	var told []*HerdrEvent
	defer after.listen(func(event *HerdrEvent) { told = append(told, event) })()
	listForTest(t, after)
	listForTest(t, after)
	if len(told) != 1 || told[0].HerdrEventKind != HerdrEventKindSettled || string(told[0].Origin) != string(origin) {
		t.Errorf("told %+v", told)
	}
	if again := NewHerdr(home); len(again.watches) != 0 {
		t.Errorf("a watch told was kept: %+v", again.watches)
	}
}

func TestAPaneIsNamedAsThePersonFindsItInHerdr(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	place := func(paneId, workspaceId, tabId, codingAgentKind, name string) {
		fake.setAgent(paneId, codingAgentKind, "idle", "", readHerdrFixture(t, "claude-idle"))
		var agent map[string]any
		func() {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			agent = fake.agents[len(fake.agents)-1]
			agent["workspace_id"], agent["tab_id"] = workspaceId, tabId
			if name != "" {
				agent["name"] = name
			}
		}()
	}
	fake.workspaces = []map[string]any{
		{"workspace_id": "w1", "label": "website", "tab_count": 1},
		{"workspace_id": "w2", "label": "parser", "tab_count": 3},
	}
	fake.tabs = []map[string]any{
		{"tab_id": "w1:t1", "workspace_id": "w1", "label": "1"},
		{"tab_id": "w2:t1", "workspace_id": "w2", "label": "1"},
		{"tab_id": "w2:t2", "workspace_id": "w2", "label": "review"},
		{"tab_id": "w2:t3", "workspace_id": "w2", "label": "claude-code-2"},
	}
	place("w1:p1", "w1", "w1:t1", CodingAgentKindClaude, "")
	place("w2:p1", "w2", "w2:t1", CodingAgentKindClaude, "")
	place("w2:p2", "w2", "w2:t2", CodingAgentKindClaude, "")
	place("w2:p3", "w2", "w2:t2", CodingAgentKindCodex, "")
	place("w2:p4", "w2", "w2:t2", CodingAgentKindClaude, "fixer")
	place("w2:p5", "w2", "w2:t3", CodingAgentKindClaude, "claude-code-2")
	herdr := NewHerdr(home)
	names := map[string]string{}
	for _, session := range listForTest(t, herdr) {
		names[session.PaneID] = session.PaneName
	}
	want := map[string]string{
		"w1:p1": "website",
		"w2:p1": "parser › tab 1",
		"w2:p2": "parser › review › Claude Code",
		"w2:p3": "parser › review › Codex",
		"w2:p4": "parser › review › fixer",
		// Opened by TeaNode: the tab and its agent are named alike.
		"w2:p5": "parser › claude-code-2",
	}
	for paneId, name := range want {
		if names[paneId] != name {
			t.Errorf("%s: %q, want %q", paneId, names[paneId], name)
		}
	}
	// Either names a pane.
	if _, err := RunHerdr(context.Background(), herdr, "herdr_screen", &HerdrArguments{PaneID: "Parser › Review › Codex"}); err != nil {
		t.Errorf("by name: %v", err)
	}
	if _, err := RunHerdr(context.Background(), herdr, "herdr_send", &HerdrArguments{PaneID: "website", Text: "go on"}); err != nil {
		t.Errorf("send by name: %v", err)
	}
}

func TestAPaneSaysWhereItIsInHerdr(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w2:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	fake.setAgent("w2:p2", CodingAgentKindCodex, "idle", "", readHerdrFixture(t, "claude-idle"))
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.agents[0]["workspace_id"], fake.agents[0]["tab_id"] = "w2", "w2:t1"
		fake.agents[1]["workspace_id"], fake.agents[1]["tab_id"] = "w2", "w2:t2"
		fake.workspaces = []map[string]any{
			{"workspace_id": "w2", "label": "website", "number": 2, "tab_count": 2, "focused": true, "active_tab_id": "w2:t1"},
		}
		fake.tabs = []map[string]any{
			{"tab_id": "w2:t1", "workspace_id": "w2", "label": "docs", "number": 1, "focused": true},
			{"tab_id": "w2:t2", "workspace_id": "w2", "label": "api", "number": 2, "focused": false},
		}
	}()
	placed := map[string]*HerdrSession{}
	for _, session := range listForTest(t, NewHerdr(home)) {
		placed[session.PaneID] = session
	}
	first, second := placed["w2:p1"], placed["w2:p2"]
	if first.WorkspaceID != "w2" || first.WorkspaceLabel != "website" || first.WorkspaceNumber != 2 ||
		first.TabID != "w2:t1" || first.TabLabel != "docs" || first.TabNumber != 1 || !first.IsTabFocused {
		t.Errorf("the tab on screen: %+v", first)
	}
	if second.TabID != "w2:t2" || second.TabLabel != "api" || second.TabNumber != 2 || second.IsTabFocused {
		t.Errorf("the tab behind it: %+v", second)
	}
	// An older herdr marks the active tab through its workspace only.
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		delete(fake.tabs[0], "focused")
	}()
	for _, session := range listForTest(t, NewHerdr(home)) {
		if session.PaneID == "w2:p1" && !session.IsTabFocused {
			t.Errorf("the workspace's active tab is not marked: %+v", session)
		}
	}
}

func TestFocusBringsASessionsTabForward(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w2:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	fake.setAgent("w2:p2", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.agents[0]["workspace_id"], fake.agents[0]["tab_id"] = "w2", "w2:t1"
		fake.agents[1]["workspace_id"], fake.agents[1]["tab_id"] = "w2", "w2:t2"
		fake.workspaces = []map[string]any{{"workspace_id": "w2", "label": "website", "tab_count": 2, "focused": true, "active_tab_id": "w2:t1"}}
		fake.tabs = []map[string]any{
			{"tab_id": "w2:t1", "workspace_id": "w2", "label": "docs", "number": 1, "focused": true},
			{"tab_id": "w2:t2", "workspace_id": "w2", "label": "api", "number": 2, "focused": false},
		}
	}()
	herdr := NewHerdr(home)
	if _, err := RunHerdr(context.Background(), herdr, "herdr_focus", &HerdrArguments{}); err == nil {
		t.Error("focus without a pane")
	}
	focused, err := RunHerdr(context.Background(), herdr, "herdr_focus", &HerdrArguments{PaneID: "w2:p2"})
	if err != nil {
		t.Fatal(err)
	}
	if session := focused.(*HerdrSession); session.PaneID != "w2:p2" || !session.IsTabFocused {
		t.Errorf("%+v", session)
	}
	var created []string
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		created = slices.Clone(fake.created)
	}()
	if !slices.Equal(created, []string{"focus w2:p2"}) {
		t.Errorf("did %q", created)
	}
}

func TestOpenBesideAPaneUsesItsWorkspaceDirectoryAndAgent(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	directory := filepath.Join(home, "src", "website")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "", readHerdrFixture(t, "claude-idle"))
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.agents[0]["workspace_id"], fake.agents[0]["tab_id"], fake.agents[0]["cwd"] = "w2", "w2:t1", directory
		fake.workspaces = []map[string]any{{"workspace_id": "w2", "label": "unrelated", "tab_count": 1}}
		fake.tabs = []map[string]any{{"tab_id": "w2:t1", "workspace_id": "w2", "label": "1"}}
	}()
	herdr := NewHerdr(home)
	ctx := context.Background()
	if _, err := RunHerdr(ctx, herdr, "herdr_open", &HerdrArguments{PaneID: "w7:p9"}); err == nil || !strings.Contains(errorprefix.ForPerson(err), "open beside which pane? no coding agent") {
		t.Errorf("an unknown pane: %v", err)
	}
	opened, err := RunHerdr(ctx, herdr, "herdr_open", &HerdrArguments{PaneID: "w2:p1"})
	if err != nil {
		t.Fatal(err)
	}
	if session := opened.(*HerdrSession); session.PaneID != "w9:p1" || session.CodingAgentKind != CodingAgentKindCodex {
		t.Errorf("%+v", session)
	}
	if _, err := herdr.open(ctx, &HerdrArguments{PaneID: "w2:p1", Directory: home, CodingAgentKind: "claude"}); err != nil {
		t.Fatal(err)
	}
	var created []string
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		created = slices.Clone(fake.created)
	}()
	want := []string{"tab.create " + directory + " codex in w2", "start codex codex", "tab.create " + home + " claude-code in w2", "start claude claude-code"}
	if !slices.Equal(created, want) {
		t.Errorf("did %q, want %q", created, want)
	}
}

func TestASessionIsOpenedInItsDirectoryAndClosedWhenIdle(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	directory := filepath.Join(home, "src", "Example Repo")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	herdr := NewHerdr(home)
	ctx := context.Background()
	if _, err := RunHerdr(ctx, herdr, "herdr_open", &HerdrArguments{Directory: "~/src/missing", CodingAgentKind: "claude"}); err == nil {
		t.Error("a directory that is not there was opened")
	}
	if _, err := RunHerdr(ctx, herdr, "herdr_open", &HerdrArguments{Directory: directory, CodingAgentKind: "vim"}); err == nil {
		t.Error("a coding agent that is not one was started")
	}
	opened, err := RunHerdr(ctx, herdr, "herdr_open", &HerdrArguments{Directory: "~/src/Example Repo", CodingAgentKind: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if session := opened.(*HerdrSession); session.PaneID != "w9:p1" || session.CodingAgentKind != CodingAgentKindCodex {
		t.Errorf("%+v", session)
	}
	if _, err := RunHerdr(ctx, herdr, "herdr_close", &HerdrArguments{PaneID: "w9:p1"}); err != nil {
		t.Fatal(err)
	}
	var created []string
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		created = slices.Clone(fake.created)
	}()
	want := []string{"workspace.create " + directory + " Example Repo", "start codex example-repo", "close w9:p1"}
	if !slices.Equal(created, want) {
		t.Errorf("did %q, want %q", created, want)
	}
}

func TestEveryCodingAgentHasANameAndItsFlags(t *testing.T) {
	for _, kind := range CodingAgentKinds {
		if name := CodingAgentName(kind); name == "" || name == kind {
			t.Errorf("%s is called %q", kind, name)
		}
		if herdrSkipPermissionsFlags[kind] == "" || herdrResumeArguments[kind] == "" {
			t.Errorf("%s cannot be started without asking, or resumed", kind)
		}
	}
	if name := CodingAgentName("example-agent"); name != "example-agent" {
		t.Errorf("a coding agent TeaNode does not know is called %q", name)
	}
}

func TestASessionAtWorkIsInterruptedOnce(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.agents = []map[string]any{{"pane_id": "w1:p1", "agent": "claude", "agent_status": "idle", "terminal_title_stripped": "Oven", "state_change_seq": 1, "agent_session": map[string]any{"value": "session-1"}}}
	fake.screens["w1:p1"] = "Baking (12s, esc to interrupt)\n> "
	events := filepath.Join(home, hookEventsPath)
	if err := os.MkdirAll(filepath.Dir(events), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(events, fmt.Appendf(nil, `{"hookEventName":"PreToolUse","sessionId":"session-1","reportedAt":%d}`+"\n", time.Now().Unix()), 0o600); err != nil {
		t.Fatal(err)
	}
	herdr := NewHerdr(home)
	fake.afterKeys = func(paneId string, _ []string) { fake.screens[paneId] = "Interrupted. What next?\n> " }
	seen, err := herdr.session(t.Context(), "w1:p1")
	if err != nil || seen.CurrentTurnID == "" {
		t.Fatalf("missing turn: %+v, %v", seen, err)
	}
	stopped, err := RunHerdr(t.Context(), herdr, "herdr_interrupt", &HerdrArguments{PaneID: "w1:p1", ExpectedTurnID: seen.CurrentTurnID})
	if err != nil {
		t.Fatal(err)
	}
	if session := stopped.(*HerdrSession); session.HerdrSessionState != HerdrSessionStateIdle {
		t.Errorf("it stopped, whatever the hook said before: %+v", session)
	}
	if _, err := RunHerdr(t.Context(), herdr, "herdr_interrupt", &HerdrArguments{PaneID: "w1:p1"}); err == nil {
		t.Error("an idle session was interrupted")
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if !slices.Equal(fake.pressed, []string{"esc"}) {
		t.Errorf("pressed %q", fake.pressed)
	}
}

func TestKeysArePressedWhateverTheSessionDoes(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.agents = []map[string]any{{"pane_id": "w1:p1", "agent": "claude", "agent_status": "idle", "terminal_title_stripped": "Oven"}}
	fake.screens["w1:p1"] = "Pick a tray"
	fake.afterKeys = func(paneId string, _ []string) { fake.screens[paneId] = "Tray two" }
	herdr := NewHerdr(home)
	pressed, err := RunHerdr(t.Context(), herdr, "herdr_press", &HerdrArguments{PaneID: "w1:p1", KeyNames: []string{"Down", " Shift-Tab", "Ctrl+C", "A", "-"}})
	if err != nil {
		t.Fatal(err)
	}
	if screen := pressed.(*HerdrScreenResult); screen.ScreenText != "Tray two" {
		t.Errorf("the screen after them: %q", screen.ScreenText)
	}
	for _, refused := range [][]string{nil, slices.Repeat([]string{"up"}, herdrMostKeys+1)} {
		if _, err := RunHerdr(t.Context(), herdr, "herdr_press", &HerdrArguments{PaneID: "w1:p1", KeyNames: refused}); err == nil {
			t.Errorf("%d keys were pressed", len(refused))
		}
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if !slices.Equal(fake.pressed, []string{"down shift+tab ctrl+c A -"}) {
		t.Errorf("pressed %q", fake.pressed)
	}
}

func TestAPaneIsStartedOnceItsShellIsUpAndClosedWhenItNeverIs(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	directory := filepath.Join(home, "src", "example")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	before := herdrStartEvery
	herdrStartEvery = 10 * time.Millisecond
	t.Cleanup(func() { herdrStartEvery = before })
	herdr := NewHerdr(home)
	ctx := context.Background()
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.startRefusals = []string{"agent_pane_busy", "agent_pane_busy"}
	}()
	if _, err := RunHerdr(ctx, herdr, "herdr_open", &HerdrArguments{Directory: directory, CodingAgentKind: "claude"}); err != nil {
		t.Fatal(err)
	}
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.agents = nil
		fake.created = nil
		fake.startRefusals = []string{"agent_missing"}
	}()
	if _, err := RunHerdr(ctx, herdr, "herdr_open", &HerdrArguments{Directory: directory, CodingAgentKind: "claude"}); err == nil {
		t.Error("an agent that was refused was said to be open")
	}
	var created []string
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		created = slices.Clone(fake.created)
	}()
	want := []string{"workspace.create " + directory + " example", "refused agent_missing", "close w9:p1"}
	if !slices.Equal(created, want) {
		t.Errorf("did %q, want %q", created, want)
	}
	// In the directory's workspace, a tab named as its agent is.
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.created = nil
		fake.workspaces = []map[string]any{{"workspace_id": "w9", "label": "example", "tab_count": 1}}
		fake.agents = []map[string]any{{"pane_id": "w9:p0", "agent": "claude", "agent_status": "idle", "name": "claude-code"}}
	}()
	if _, err := RunHerdr(ctx, herdr, "herdr_open", &HerdrArguments{Directory: directory, CodingAgentKind: "claude"}); err != nil {
		t.Fatal(err)
	}
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		created = slices.Clone(fake.created)
	}()
	want = []string{"tab.create " + directory + " claude-code-2 in w9", "start claude claude-code-2"}
	if !slices.Equal(created, want) {
		t.Errorf("did %q, want %q", created, want)
	}
}

// TestEveryHerdrActionReachesHerdr checks that the program hands every herdr
// action the server sends to RunHerdr, rather than refusing one it does not
// list: without herdr watched, each is refused by RunHerdr itself.
func TestEveryHerdrActionReachesHerdr(t *testing.T) {
	for _, action := range []string{"herdr_list", "herdr_read", "herdr_subagents", "herdr_screen", "herdr_send", "herdr_wait", "herdr_answer", "herdr_watch", "herdr_acknowledge", "herdr_setup", "herdr_open", "herdr_close", "herdr_focus"} {
		_, err := handle(context.Background(), &Options{}, action, json.RawMessage(`{}`), nil, nil, nil, nil)
		if err == nil || !strings.Contains(err.Error(), "does not watch herdr") {
			t.Errorf("%s: %v", action, err)
		}
	}
}

// TestAScreenKeepsItsColorsAndNothingElse checks that a screen read with its
// colors keeps the codes that select them, and drops every other escape
// sequence and carriage return.
func TestAScreenKeepsItsColorsAndNothingElse(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.agents = []map[string]any{{"pane_id": "w9:p1", "agent": "claude", "agent_status": "idle", "name": "claude-code"}}
		fake.screens["w9:p1"] = "red\nplain"
		fake.coloredScreens["w9:p1"] = "\x1b[38;2;220;40;40mred\x1b[0m\r\n\x1b]0;a title\x07\x1b[2J\x1b[1;1Hplain\x1b[1m!\x1b[22m"
	}()
	herdr := NewHerdr(home)
	colored, err := RunHerdr(context.Background(), herdr, "herdr_screen", &HerdrArguments{PaneID: "w9:p1", ShouldKeepColor: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := colored.(*HerdrScreenResult).ScreenText, "\x1b[38;2;220;40;40mred\x1b[0m\nplain\x1b[1m!\x1b[22m"; got != want {
		t.Errorf("colored: %q, want %q", got, want)
	}
	plain, err := RunHerdr(context.Background(), herdr, "herdr_screen", &HerdrArguments{PaneID: "w9:p1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := plain.(*HerdrScreenResult).ScreenText; got != "red\nplain" {
		t.Errorf("plain: %q", got)
	}
}

// TestAPromptTypedDuringATurnIsAPersonsTurn checks that a prompt Claude Code
// queued while a turn was running, and recorded only as an attachment, is
// read as what the person said, with a picture noted; and that a task's
// notice queued the same way is not.
func TestAPromptTypedDuringATurnIsAPersonsTurn(t *testing.T) {
	lines := []string{
		`{"type":"attachment","attachment":{"type":"queued_command","humanTurn":true,"commandMode":"prompt","prompt":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AAAA"}},{"type":"text","text":"The page scrolls sideways"}]}}`,
		`{"type":"attachment","attachment":{"type":"queued_command","humanTurn":true,"commandMode":"prompt","prompt":"And the footer is cut off"}}`,
		`{"type":"attachment","attachment":{"type":"queued_command","commandMode":"task-notification","prompt":"<task-notification>done</task-notification>"}}`,
		`{"type":"attachment","attachment":{"type":"edited_text_file","filename":"notes.txt"}}`,
	}
	var said []string
	for _, line := range lines {
		for _, turn := range turnsOfLine(CodingAgentKindClaude, []byte(line)) {
			said = append(said, turn.HerdrTurnRole+": "+turn.TurnText)
		}
	}
	want := []string{"person: (a picture)", "person: The page scrolls sideways", "person: And the footer is cut off"}
	if strings.Join(said, "\n") != strings.Join(want, "\n") {
		t.Errorf("turns:\n%s\nwant:\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
}

// TestAToolCallCarriesItsInputAndWhatItAnswered checks that each tool turn
// is given its whole input and the result a later line holds for it, and
// that the results are not turns of their own.
func TestAToolCallCarriesItsInputAndWhatItAnswered(t *testing.T) {
	claude := strings.Join([]string{
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Running the tests."},{"type":"tool_use","id":"call-1","name":"Bash","input":{"command":"npm test","timeout":60000}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call-1","content":[{"type":"text","text":"4 passed"}]}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"All pass."}]}}`,
	}, "\n")
	turns, _, err := readTurnsFrom(strings.NewReader(claude), int64(len(claude)), CodingAgentKindClaude, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(turns) != 3 || turns[1].HerdrTurnRole != HerdrTurnRoleTool {
		t.Fatalf("turns: %+v", turns)
	}
	if turns[1].ToolInputText != "{\n  \"command\": \"npm test\",\n  \"timeout\": 60000\n}" || turns[1].ToolResultText != "4 passed" {
		t.Errorf("claude tool turn: %q, %q", turns[1].ToolInputText, turns[1].ToolResultText)
	}
	codex := strings.Join([]string{
		`{"type":"response_item","payload":{"type":"function_call","name":"shell","arguments":"{\"command\":[\"ls\"]}","call_id":"call-7"}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"call-7","output":"README.md"}}`,
	}, "\n")
	turns, _, err = readTurnsFrom(strings.NewReader(codex), int64(len(codex)), CodingAgentKindCodex, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(turns) != 1 || turns[0].ToolResultText != "README.md" || !strings.Contains(turns[0].ToolInputText, `"ls"`) {
		t.Errorf("codex: %+v", turns)
	}
}

func TestAPaneThatDidNotChangeIsNotReadAgain(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, "idle", "", readHerdrFixture(t, "claude-idle"))
	herdr := NewHerdr(home)
	listForTest(t, herdr)
	listForTest(t, herdr)
	reads := func() int {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		return fake.readCounts["w1:p1"]
	}
	if reads() != 1 {
		t.Fatalf("an idle pane herdr says nothing new about was read %d times", reads())
	}
	// Keys typed into it are a change herdr does not report.
	if err := herdr.client.sendKeys(context.Background(), "w1:p1", []string{"enter"}); err != nil {
		t.Fatal(err)
	}
	listForTest(t, herdr)
	if reads() != 2 {
		t.Errorf("a pane typed into was read %d times, want 2", reads())
	}
	// And so is a change herdr reports.
	fake.setAgent("w1:p1", CodingAgentKindClaude, "working", "", readHerdrFixture(t, "claude-idle"))
	listForTest(t, herdr)
	if reads() != 3 {
		t.Errorf("a pane herdr says changed was read %d times, want 3", reads())
	}
}

// writeCodexSession writes a session's history as Codex files it: under the
// day it started, with its header first.
func writeCodexSession(t *testing.T, home, codingSessionId string, startedAt time.Time, header map[string]any) {
	t.Helper()
	payload := map[string]any{"id": codingSessionId, "timestamp": startedAt.UTC().Format(time.RFC3339Nano), "cwd": "/work/example", "originator": "codex-tui", "source": "cli"}
	for key, value := range header {
		payload[key] = value
	}
	headerLine, _ := json.Marshal(map[string]any{"timestamp": startedAt.UTC().Format(time.RFC3339Nano), "type": "session_meta", "payload": payload})
	turnLine := `{"timestamp":"` + startedAt.UTC().Format(time.RFC3339Nano) + `","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"answer of ` + codingSessionId + `"}]}}`
	local := startedAt.Local()
	path := filepath.Join(home, ".codex", "sessions", local.Format("2006"), local.Format("01"), local.Format("02"),
		"rollout-"+local.Format("2006-01-02T15-04-05")+"-"+codingSessionId+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(string(headerLine)+"\n"+turnLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// startCodexAt says every process started at startedAt.
func startCodexAt(t *testing.T, startedAt time.Time) {
	t.Helper()
	previous := processStartedAt
	processStartedAt = func(int) (time.Time, error) { return startedAt, nil }
	t.Cleanup(func() { processStartedAt = previous })
}

func codexProcess(processId int, directory string, argv ...string) []map[string]any {
	return []map[string]any{
		{"pid": processId - 1, "name": "node", "argv": append([]any{"node", "codex"}, toAny(argv)...), "cwd": directory},
		{"pid": processId, "name": "codex", "argv": append([]any{"codex"}, toAny(argv)...), "cwd": directory},
	}
}

func toAny(values []string) []any {
	converted := make([]any, 0, len(values))
	for _, value := range values {
		converted = append(converted, value)
	}
	return converted
}

func readTurnsForTest(t *testing.T, herdr *Herdr, paneId string) (*HerdrReadResult, error) {
	t.Helper()
	read, err := RunHerdr(context.Background(), herdr, "herdr_read", &HerdrArguments{PaneID: paneId})
	if err != nil {
		return nil, err
	}
	return read.(*HerdrReadResult), nil
}

func TestAnUnreportedCodexPaneReadsTheSessionItStarted(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "session-held", "")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example"), "w2:p1": codexProcess(300, "/work/example")}
	// One from before this Codex started, one another pane holds, a run of
	// "codex exec", one of the Codex app, an agent a session started and one
	// in another directory: none of them is the pane's.
	writeCodexSession(t, home, "session-before", startedAt.Add(-time.Hour), nil)
	writeCodexSession(t, home, "session-held", startedAt.Add(time.Minute), nil)
	writeCodexSession(t, home, "session-exec", startedAt.Add(2*time.Minute), map[string]any{"originator": "codex_exec", "source": "exec"})
	writeCodexSession(t, home, "session-app", startedAt.Add(3*time.Minute), map[string]any{"originator": "Codex Desktop", "source": "vscode"})
	writeCodexSession(t, home, "session-subagent", startedAt.Add(4*time.Minute), map[string]any{"source": map[string]any{"subagent": "review"}})
	writeCodexSession(t, home, "session-elsewhere", startedAt.Add(5*time.Minute), map[string]any{"cwd": "/work/other"})
	writeCodexSession(t, home, "session-pane", startedAt.Add(time.Second), nil)
	herdr := NewHerdr(home)

	read, err := readTurnsForTest(t, herdr, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	if read.HerdrSession.CodingSessionID != "session-pane" || len(read.Turns) == 0 || read.Turns[len(read.Turns)-1].TurnText != "answer of session-pane" {
		t.Fatalf("the pane read %q: %+v", read.HerdrSession.CodingSessionID, read.Turns)
	}
}

// A directory renamed while Codex runs in it: the process follows the new
// name, and the session it started is written down under the old one, which
// the process's environment still says.
func TestACodexInARenamedDirectoryReadsTheSessionItStarted(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	previous := processLaunchDirectory
	processLaunchDirectory = func(int) string { return "/work/example" }
	t.Cleanup(func() { processLaunchDirectory = previous })
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example-renamed")}
	writeCodexSession(t, home, "session-pane", startedAt.Add(time.Second), nil)
	herdr := NewHerdr(home)

	read, err := readTurnsForTest(t, herdr, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	if read.HerdrSession.CodingSessionID != "session-pane" || len(read.Turns) == 0 {
		t.Fatalf("the pane read %q: %+v", read.HerdrSession.CodingSessionID, read.Turns)
	}
}

// Herdr can file one pane's Codex session under another, when Codex reports
// it from a process it shares between sessions. The session belongs to the
// pane whose directory it started in: that pane reads it, and the pane it was
// filed under is not given it.
func TestACodexSessionHerdrFiledUnderAnotherPaneIsReadByItsOwn(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "session-pane", "")
	fake.setAgentDirectory("w1:p1", "/work/example")
	fake.setAgentDirectory("w2:p1", "/work/other")
	fake.processes = map[string][]map[string]any{
		"w1:p1": codexProcess(200, "/work/example"),
		"w2:p1": codexProcess(300, "/work/other"),
	}
	writeCodexSession(t, home, "session-pane", startedAt.Add(time.Second), nil)
	herdr := NewHerdr(home)

	read, err := readTurnsForTest(t, herdr, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	if read.HerdrSession.CodingSessionID != "session-pane" || len(read.Turns) == 0 {
		t.Fatalf("the pane read %q: %+v", read.HerdrSession.CodingSessionID, read.Turns)
	}
	if other, err := readTurnsForTest(t, herdr, "w2:p1"); err == nil && other.HerdrSession.CodingSessionID == "session-pane" {
		t.Fatal("the pane herdr filed it under still reads it")
	}
}

func TestACodexStartedWithResumeReadsTheSessionItResumed(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example", "resume", "session-resumed")}
	writeCodexSession(t, home, "session-resumed", startedAt.Add(-24*time.Hour), nil)
	writeCodexSession(t, home, "session-newer", startedAt.Add(time.Second), nil)
	herdr := NewHerdr(home)

	read, err := readTurnsForTest(t, herdr, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	if read.HerdrSession.CodingSessionID != "session-resumed" {
		t.Fatalf("the pane read %q", read.HerdrSession.CodingSessionID)
	}
}

func TestACodexResumedFromItsListReadsTheSessionItWrites(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "session-held", "")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example", "--yolo", "resume"), "w2:p1": codexProcess(300, "/work/example")}
	// All started days before this Codex did. One was last written before it
	// started, one another pane holds, one is a "codex exec" run: the pane's
	// is the one written to since.
	writeCodexSession(t, home, "session-untouched", startedAt.Add(-72*time.Hour), nil)
	writeCodexSession(t, home, "session-held", startedAt.Add(-48*time.Hour), nil)
	writeCodexSession(t, home, "session-exec", startedAt.Add(-36*time.Hour), map[string]any{"originator": "codex_exec", "source": "exec"})
	writeCodexSession(t, home, "session-resumed", startedAt.Add(-24*time.Hour), nil)
	for codingSessionId, writtenAt := range map[string]time.Time{
		"session-untouched": startedAt.Add(-time.Hour),
		"session-held":      startedAt.Add(3 * time.Hour),
		"session-exec":      startedAt.Add(2 * time.Hour),
		"session-resumed":   startedAt.Add(time.Hour),
	} {
		paths, _ := filepath.Glob(filepath.Join(home, ".codex", "sessions", "*", "*", "*", "rollout-*-"+codingSessionId+".jsonl"))
		if len(paths) != 1 {
			t.Fatalf("%s: %v", codingSessionId, paths)
		}
		if err := os.Chtimes(paths[0], writtenAt, writtenAt); err != nil {
			t.Fatal(err)
		}
	}
	herdr := NewHerdr(home)

	read, err := readTurnsForTest(t, herdr, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	if read.HerdrSession.CodingSessionID != "session-resumed" {
		t.Fatalf("the pane read %q", read.HerdrSession.CodingSessionID)
	}
}

func TestTwoUnreportedCodexPanesInOneDirectoryGetNone(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "", "")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example"), "w2:p1": codexProcess(300, "/work/example")}
	writeCodexSession(t, home, "session-one", startedAt.Add(time.Second), nil)
	writeCodexSession(t, home, "session-two", startedAt.Add(2*time.Second), nil)
	herdr := NewHerdr(home)

	for _, session := range listForTest(t, herdr) {
		if session.CodingSessionID != "" {
			t.Fatalf("%s was given %q", session.PaneID, session.CodingSessionID)
		}
	}
	if _, err := readTurnsForTest(t, herdr, "w1:p1"); err == nil || !strings.Contains(err.Error(), "no history file") {
		t.Fatalf("read answered %v", err)
	}
}

// noLaunchDirectoryForTest says no process has a launch directory that
// differs from where it runs, so the machine's own processes are not read.
func noLaunchDirectoryForTest(t *testing.T) {
	t.Helper()
	previous := processLaunchDirectory
	processLaunchDirectory = func(int) string { return "" }
	t.Cleanup(func() { processLaunchDirectory = previous })
}

func sessionOfPaneForTest(t *testing.T, herdr *Herdr, paneId string) string {
	t.Helper()
	for _, session := range listForTest(t, herdr) {
		if session.PaneID == paneId {
			return session.CodingSessionID
		}
	}
	t.Fatalf("no pane %s", paneId)
	return ""
}

// Herdr can report a session before Codex has written its history. That is
// not a verdict: once the history is there and says another pane's directory,
// the report is dropped.
func TestAReportedCodexSessionWithoutHistoryYetIsCheckedAgain(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	noLaunchDirectoryForTest(t)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "session-pane", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgentDirectory("w1:p1", "/work/example")
	fake.setAgentDirectory("w2:p1", "/work/other")
	fake.processes = map[string][]map[string]any{
		"w1:p1": codexProcess(200, "/work/example"),
		"w2:p1": codexProcess(300, "/work/other"),
	}
	herdr := NewHerdr(home)

	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-pane" {
		t.Fatalf("before its history exists the pane has %q", got)
	}
	writeCodexSession(t, home, "session-pane", startedAt.Add(time.Second), map[string]any{"cwd": "/work/other"})
	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "" {
		t.Fatalf("after its history says another pane's directory the pane has %q", got)
	}
}

// "codex resume" can pick a session from another directory: nothing says the
// report is wrong, so it stays. It goes only when the command line names a
// different session, which the pane then reads instead.
func TestACodexResumedFromAnotherDirectoryKeepsItsReportedSession(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	noLaunchDirectoryForTest(t)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "session-picked", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "session-other", "")
	fake.setAgentDirectory("w1:p1", "/work/example")
	fake.setAgentDirectory("w2:p1", "/work/example")
	fake.processes = map[string][]map[string]any{
		"w1:p1": codexProcess(200, "/work/example", "resume", "--all"),
		"w2:p1": codexProcess(300, "/work/example", "resume", "session-named"),
	}
	writeCodexSession(t, home, "session-picked", startedAt.Add(-time.Hour), map[string]any{"cwd": "/work/elsewhere"})
	writeCodexSession(t, home, "session-other", startedAt.Add(-time.Hour), map[string]any{"cwd": "/work/elsewhere"})
	herdr := NewHerdr(home)

	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-picked" {
		t.Fatalf("the pane that picked from the list has %q", got)
	}
	if got := sessionOfPaneForTest(t, herdr, "w2:p1"); got != "session-named" {
		t.Fatalf("the pane resuming a named session has %q", got)
	}
}

// Two panes whose Codex runs in different directories but was started in the
// same one would find the same session: neither is given it.
func TestTwoUnreportedCodexPanesStartedInOneDirectoryGetNone(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	previous := processLaunchDirectory
	processLaunchDirectory = func(int) string { return "/work/example" }
	t.Cleanup(func() { processLaunchDirectory = previous })
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgentDirectory("w1:p1", "/work/example-one")
	fake.setAgentDirectory("w2:p1", "/work/example-two")
	fake.processes = map[string][]map[string]any{
		"w1:p1": codexProcess(200, "/work/example-one"),
		"w2:p1": codexProcess(300, "/work/example-two"),
	}
	writeCodexSession(t, home, "session-one", startedAt.Add(time.Second), nil)
	herdr := NewHerdr(home)

	for _, session := range listForTest(t, herdr) {
		if session.CodingSessionID != "" {
			t.Fatalf("%s was given %q", session.PaneID, session.CodingSessionID)
		}
	}
}

// A command line resuming a session other than the reported one settles it
// even when the directories match; one naming the reported session keeps it.
func TestConflictingResumeBeatsDirectoryMatch(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	noLaunchDirectoryForTest(t)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "session-reported", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "session-same", "")
	fake.setAgentDirectory("w1:p1", "/work/example")
	fake.setAgentDirectory("w2:p1", "/work/example")
	fake.processes = map[string][]map[string]any{
		"w1:p1": codexProcess(200, "/work/example", "resume", "session-named"),
		"w2:p1": codexProcess(300, "/work/example", "resume", "session-same"),
	}
	writeCodexSession(t, home, "session-reported", startedAt.Add(-time.Hour), nil)
	writeCodexSession(t, home, "session-same", startedAt.Add(-time.Hour), nil)
	herdr := NewHerdr(home)

	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got == "session-reported" {
		t.Fatalf("the pane resuming another session kept %q", got)
	}
	if got := sessionOfPaneForTest(t, herdr, "w2:p1"); got != "session-same" {
		t.Fatalf("the pane resuming the reported session has %q", got)
	}
}

// Another pane sharing the session's directory is evidence against the report
// only when that pane has no session reported and names no other in its
// command line.
func TestAnotherPaneInTheDirectoryOnlyCountsWhenItHasNoSession(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	noLaunchDirectoryForTest(t)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "session-one", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "session-two", "")
	fake.setAgent("w3:p1", CodingAgentKindCodex, "idle", "session-three", "")
	fake.setAgent("w4:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgentDirectory("w1:p1", "/work/one")
	fake.setAgentDirectory("w2:p1", "/work/shared")
	fake.setAgentDirectory("w3:p1", "/work/three")
	fake.setAgentDirectory("w4:p1", "/work/shared")
	fake.processes = map[string][]map[string]any{
		"w1:p1": codexProcess(200, "/work/one"),
		"w2:p1": codexProcess(300, "/work/shared"),
		"w3:p1": codexProcess(400, "/work/three"),
		"w4:p1": codexProcess(500, "/work/shared", "resume", "session-named"),
	}
	// Pane one's session started in the directory of pane two, which has a
	// session of its own, and of pane four, which names another.
	writeCodexSession(t, home, "session-one", startedAt.Add(time.Second), map[string]any{"cwd": "/work/shared"})
	writeCodexSession(t, home, "session-three", startedAt.Add(time.Second), map[string]any{"cwd": "/work/shared"})
	herdr := NewHerdr(home)

	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-one" {
		t.Fatalf("a pane whose neighbors have sessions or name another has %q", got)
	}
	if got := sessionOfPaneForTest(t, herdr, "w3:p1"); got != "session-three" {
		t.Fatalf("a pane whose neighbors have sessions or name another has %q", got)
	}
}

// The directory a Codex was started in is a hint for a renamed directory:
// the one it runs in is looked in first.
func TestCodexSessionInTheRunningDirectoryWinsOverTheLaunchDirectory(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	startCodexAt(t, startedAt)
	previous := processLaunchDirectory
	processLaunchDirectory = func(int) string { return "/work/launched" }
	t.Cleanup(func() { processLaunchDirectory = previous })
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgentDirectory("w1:p1", "/work/running")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/running")}
	writeCodexSession(t, home, "session-launched", startedAt.Add(2*time.Second), map[string]any{"cwd": "/work/launched"})
	herdr := NewHerdr(home)

	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-launched" {
		t.Fatalf("with nothing in the running directory the pane has %q", got)
	}
	writeCodexSession(t, home, "session-running", startedAt.Add(time.Second), map[string]any{"cwd": "/work/running"})
	herdr = NewHerdr(home)
	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-running" {
		t.Fatalf("with a session in the running directory the pane has %q", got)
	}
}

func TestExplicitCodexResumesInOneDirectoryHaveTheirOwnTurns(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Now()
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "", "")
	fake.processes = map[string][]map[string]any{
		"w1:p1": codexProcess(200, "/work/example", "resume", "session-first"),
		"w2:p1": codexProcess(300, "/work/example", "resume", "session-second"),
	}
	writeCodexSession(t, home, "session-first", startedAt, nil)
	writeCodexSession(t, home, "session-second", startedAt, nil)
	herdr := NewHerdr(home)
	for paneId, expectedTurn := range map[string]string{
		"w1:p1": "answer of session-first",
		"w2:p1": "answer of session-second",
	} {
		read, err := readTurnsForTest(t, herdr, paneId)
		if err != nil || len(read.Turns) != 1 || read.Turns[0].TurnText != expectedTurn {
			t.Errorf("pane %s: %+v, error %v", paneId, read, err)
		}
	}
}

func TestCodexKeepsItsTurnsWhenAnotherPaneOpensInItsDirectory(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Now()
	startCodexAt(t, startedAt)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example")}
	writeCodexSession(t, home, "session-first", startedAt, nil)
	herdr := NewHerdr(home)
	if read, err := readTurnsForTest(t, herdr, "w1:p1"); err != nil || read.HerdrSession.CodingSessionID != "session-first" {
		t.Fatalf("initial session: %+v, error %v", read, err)
	}

	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "", "")
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.processes["w2:p1"] = codexProcess(300, "/work/example")
	}()
	writeCodexSession(t, home, "session-second", startedAt.Add(time.Second), nil)
	if read, err := readTurnsForTest(t, herdr, "w1:p1"); err != nil || read.HerdrSession.CodingSessionID != "session-first" {
		t.Fatalf("original pane lost its session: %+v, error %v", read, err)
	}
	if _, err := readTurnsForTest(t, herdr, "w2:p1"); err == nil {
		t.Fatal("unidentified pane was given a transcript")
	}

	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.processes["w1:p1"] = codexProcess(400, "/work/example")
	}()
	if _, err := readTurnsForTest(t, herdr, "w1:p1"); err == nil {
		t.Fatal("replacement process inherited the original history")
	}
}

func TestAFilteredReadStopsLookingFarBack(t *testing.T) {
	var history strings.Builder
	history.WriteString(`{"type":"user","message":{"content":"An early question."}}` + "\n")
	output := strings.Repeat("x", 4000)
	for history.Len() < 4*transcriptFilteredMostBytes {
		fmt.Fprintf(&history, `{"type":"user","message":{"content":[{"type":"tool_result","content":%q}]}}`+"\n", output)
	}
	data := []byte(history.String())
	reader := &countingReader{reader: strings.NewReader(string(data))}
	conversationOnly := func(turns []*HerdrTurn) []*HerdrTurn {
		var kept []*HerdrTurn
		for _, turn := range turns {
			if turn.HerdrTurnRole == HerdrTurnRolePerson {
				kept = append(kept, turn)
			}
		}
		return kept
	}
	turns, isTruncated, err := readTurnPage(reader, int64(len(data)), CodingAgentKindClaude, 10, 0, nil, conversationOnly)
	if err != nil {
		t.Fatal(err)
	}
	if len(turns) != 0 || !isTruncated {
		t.Fatalf("a read that found nothing near the end should say there is more: %d turns, truncated %v", len(turns), isTruncated)
	}
	if reader.byteCount > 4*transcriptFilteredMostBytes/2+transcriptFirstChunkBytes {
		t.Errorf("read %d bytes of %d", reader.byteCount, len(data))
	}
}

func TestOpenPrefersFolderThenWorkspaceNameThenAnotherClone(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	herdr := NewHerdr(home)
	directory, clone := filepath.Join(home, "source"), filepath.Join(home, "copy")
	for folder, remote := range map[string]string{directory: "https://git.example.com/example/garden.git", clone: "git@git.example.com:example/garden.git"} {
		if err := exec.Command("git", "init", "-q", folder).Run(); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command("git", "-C", folder, "remote", "add", "origin", remote).Run(); err != nil {
			t.Fatal(err)
		}
	}
	fake.workspaces = []map[string]any{{"workspace_id": "named", "label": "source"}}
	agents := []*herdrAgent{{WorkspaceID: "clone", Cwd: clone}, {WorkspaceID: "folder", ForegroundCwd: directory}}
	check := func(agents []*herdrAgent, expected string) {
		t.Helper()
		workspaceId, _, err := herdr.workspaceForOpen(t.Context(), directory, agents)
		if err != nil || workspaceId != expected {
			t.Fatalf("workspace %q, want %q: %v", workspaceId, expected, err)
		}
	}
	check(agents, "folder")
	check(agents[:1], "named")
	func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.workspaces = nil
	}()
	check(agents[:1], "clone")
	check(nil, "")
}

func TestInterruptRefusesTheNextTurn(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", "claude", "working", "session-1", "Baking (esc to interrupt)")
	herdr := NewHerdr(home)
	before, err := herdr.session(t.Context(), "w1:p1")
	if err != nil || before.CurrentTurnID == "" {
		t.Fatalf("missing turn: %+v, %v", before, err)
	}
	fake.setAgent("w1:p1", "claude", "idle", "session-1", "> ")
	fake.setAgent("w1:p1", "claude", "working", "session-1", "Mixing (esc to interrupt)")
	arguments := HerdrArguments{PaneID: before.PaneID, ExpectedTurnID: before.CurrentTurnID}
	if _, err := RunHerdr(t.Context(), herdr, "herdr_interrupt", &arguments); err == nil {
		t.Error("interrupted a later turn")
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if len(fake.pressed) != 0 {
		t.Fatalf("pressed %q", fake.pressed)
	}
}

func TestInterruptChecksTheCodexTurnInTheSamePane(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "working", "0000-aaaa", "Working (esc to interrupt)")
	first := `{"type":"event_msg","payload":{"type":"task_started","turn_id":"first"}}` + "\n"
	writeCodexHistory(t, home, "0000-aaaa", first)
	herdr := NewHerdr(home)
	seen := listForTest(t, herdr)[0]
	if seen.CurrentTurnID == "" {
		t.Fatal("no turn to interrupt")
	}
	writeCodexHistory(t, home, "0000-aaaa", first+`{"type":"event_msg","payload":{"type":"task_complete","turn_id":"first"}}
{"type":"event_msg","payload":{"type":"task_started","turn_id":"second"}}
`)
	if err := herdr.checkInterrupt(t.Context(), seen, seen.CurrentTurnID); err == nil {
		t.Fatal("accepted another turn during the final check")
	}
	if _, err := RunHerdr(t.Context(), herdr, "herdr_interrupt", &HerdrArguments{PaneID: seen.PaneID, ExpectedTurnID: seen.CurrentTurnID}); err == nil {
		t.Fatal("interrupted the next turn")
	}
	if pressed, _, _ := fake.recorded(); len(pressed) > 0 {
		t.Fatalf("pressed %q", pressed)
	}
}

func TestUnverifiedSubagentsAreNotReportedAsAnEmptyList(t *testing.T) {
	for _, kind := range []string{CodingAgentKindAntigravity, CodingAgentKindGrok} {
		_, err := new(Herdr).subagentsOf(t.Context(), &HerdrSession{CodingAgentKind: kind}, 0)
		if err == nil || !strings.Contains(err.Error(), CodingAgentName(kind)+" subagents are not shown") {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestReusingAPaneInvalidatesTheCachedConversation(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example", "resume", "session-new")}
	herdr := NewHerdr(home)
	herdr.foundSessions["w1:p1"] = &herdrFoundSession{processId: 100, codingSessionId: "session-old", lookedAt: time.Now()}
	agents := []*herdrAgent{{PaneID: "w1:p1", Agent: CodingAgentKindCodex}}
	herdr.findCodexSessions(t.Context(), agents)
	if session := agents[0].AgentSession; session == nil || session.Value != "session-new" {
		t.Fatalf("wrong conversation after pane reuse: %+v", session)
	}
}

func TestReusingAPaneInvalidatesAReportedConversation(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "session-old", "")
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example", "resume", "session-new")}
	herdr := NewHerdr(home)
	herdr.checkedSessions["w1:p1"] = &herdrCheckedSession{processId: 100, codingSessionId: "session-old", isPanes: true, isFinal: true}
	agents := []*herdrAgent{{PaneID: "w1:p1", Agent: CodingAgentKindCodex, AgentSession: &herdrAgentSession{Value: "session-old"}}}
	herdr.findCodexSessions(t.Context(), agents)
	if session := agents[0].AgentSession; session == nil || session.Value != "session-new" {
		t.Fatalf("wrong reported conversation after pane reuse: %+v", session)
	}
}
