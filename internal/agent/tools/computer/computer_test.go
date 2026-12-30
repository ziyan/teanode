package computer

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// noConversation is a fakeRun with no conversation at all.
const noConversation models.AgentConversationKind = "(none)"

// fakeRun is a turn with the person present and a computer attached, or
// not; only what the tools ask of it is there.
type fakeRun struct {
	tools.Run
	headless bool
	// conversationKind is the kind of the run's conversation: the main one
	// when empty, a run's own transcript, which nothing wakes, or
	// noConversation for a call from a harness or the command line.
	conversationKind models.AgentConversationKind
	computer         tools.Computer
	config           *config.Configuration
	// resultCharacters is what the run keeps of a result, as a caller over
	// MCP keeps less; zero is the usual bound.
	resultCharacters int
}

type severalComputersRun struct {
	*fakeRun
	attached []tools.Computer
}

func (self *severalComputersRun) AttachedComputers() []tools.Computer { return self.attached }

func TestComputerNameSelectsExactAndRefusesAmbiguity(test *testing.T) {
	configuration := config.Default()
	configuration.Agent.Enabled = true
	first := &fakeComputer{name: "Atlas"}
	second := &fakeComputer{name: "atlas"}
	run := &severalComputersRun{fakeRun: &fakeRun{config: configuration}, attached: []tools.Computer{first, second}}
	for _, selection := range []struct {
		name string
		want tools.Computer
	}{{"Atlas", first}, {"atlas", second}} {
		chosen, err := Of(run, selection.name)
		if err != nil || chosen != selection.want {
			test.Errorf("Of(%q) = %v, %v; want %v", selection.name, chosen, err, selection.want)
		}
	}
	if chosen, err := Of(run, "ATLAS"); chosen != nil || err == nil {
		test.Errorf("ambiguous computer selected %v, error %v", chosen, err)
	}
	if chosen, err := ForReach(run, "ATLAS"); chosen != nil || err == nil {
		test.Errorf("ambiguous reach selected %v, error %v", chosen, err)
	}
}

func (self *fakeRun) ResultCharacters() int { return self.resultCharacters }

func (self *fakeRun) AttachedComputers() []tools.Computer {
	if self.computer == nil {
		return nil
	}
	return []tools.Computer{self.computer}
}

func (self *fakeRun) Headless() bool                       { return self.headless }
func (self *fakeRun) CanAsk() bool                         { return !self.Headless() }
func (self *fakeRun) Configuration() *config.Configuration { return self.config }
func (self *fakeRun) ComputersAllowed() bool               { return true }
func (self *fakeRun) Offered() []*tools.Tool               { return nil }
func (self *fakeRun) Agent() *models.Agent                 { return &models.Agent{ID: "agent01"} }
func (self *fakeRun) Conversation() *models.AgentConversation {
	conversationKind := self.conversationKind
	if conversationKind == noConversation {
		return nil
	}
	if conversationKind == "" {
		conversationKind = models.AgentConversationMain
	}
	return &models.AgentConversation{ID: "c1", Kind: conversationKind}
}

// Database is none: these tests are about the computer, and a reach is read
// only to mention it.
func (self *fakeRun) Database() db.Database { return nil }

type fakeComputer struct {
	asked       []string
	name        string
	description string
	// answers are what an action answers, when a test says.
	answers map[string]string
}

func (self *fakeComputer) Ask(_ context.Context, action string, arguments any, _ time.Duration) (json.RawMessage, error) {
	encoded, _ := json.Marshal(arguments)
	self.asked = append(self.asked, action+" "+string(encoded))
	if answer, found := self.answers[action]; found {
		return json.RawMessage(answer), nil
	}
	if action == "shell" {
		return json.RawMessage(`{"stdout":"hi\n","stderr":"","exitCode":0}`), nil
	}
	return json.RawMessage(`{"entries":[{"name":"notes.txt","size":12}]}`), nil
}
func (self *fakeComputer) Name() string {
	if self.name == "" {
		return "laptop"
	}
	return self.name
}
func (self *fakeComputer) System() string      { return "linux" }
func (self *fakeComputer) Home() string        { return "/home/alice" }
func (self *fakeComputer) Description() string { return self.description }

func find(t *testing.T, name string) *tools.Tool {
	t.Helper()
	for _, tool := range tools.Build().All() {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("no tool %q", name)
	return nil
}

func TestShellReachesTheComputerAndRunsWhatItIsGiven(t *testing.T) {
	configuration := config.Default()
	configuration.Agent.Enabled = true
	shell := find(t, "shell")
	attached := &fakeComputer{}
	run := &fakeRun{computer: attached, config: configuration}
	ctx := tools.WithRun(context.Background(), run)

	result, err := shell.Run(ctx, &tools.Call{Arguments: json.RawMessage(`{"command":"echo hi"}`)})
	if err != nil || !strings.Contains(result.Content, "hi") || !result.Untrusted {
		t.Fatalf("echo: %+v %v", result, err)
	}
	if len(attached.asked) != 1 || !strings.HasPrefix(attached.asked[0], "shell ") {
		t.Fatalf("asked %v", attached.asked)
	}
	// No call is judged by what the command looks like: every command is
	// a write, and only reading about background commands is a read.
	for _, command := range []string{"ls", "rm -rf ~", "cat notes.txt"} {
		if risk := shell.RiskFor(json.RawMessage(`{"command":"` + command + `"}`)); risk != tools.RiskWrite {
			t.Fatalf("%s is judged %s: a command is not classified by its shape", command, risk)
		}
	}
	for action, want := range map[string]tools.Risk{"read": tools.RiskRead, "list": tools.RiskRead, "stop": tools.RiskWrite, "run": tools.RiskWrite} {
		if risk := shell.RiskFor(json.RawMessage(`{"action":"` + action + `","id":"x"}`)); risk != want {
			t.Fatalf("%s is judged %s, want %s", action, risk, want)
		}
	}
	if preview := shell.Preview(json.RawMessage(`{"command":"apt-get install jq"}`)); !strings.Contains(preview, "apt-get install jq") {
		t.Fatalf("the card says what will run: %s", preview)
	}

	// Nothing attached: said, not tried.
	if _, err := shell.Run(tools.WithRun(context.Background(), &fakeRun{config: configuration}), &tools.Call{Arguments: json.RawMessage(`{"command":"ls"}`)}); err == nil || !strings.Contains(err.Error(), "teanode computer start") {
		t.Fatalf("none attached: %v", err)
	}
	// A run with nobody present -- a schedule, a goal, a night -- reaches
	// the machine as any turn does, and the overlay tells it which machine
	// it has.
	unattended := tools.WithRun(context.Background(), &fakeRun{headless: true, computer: attached, config: configuration})
	if result, err := shell.Run(unattended, &tools.Call{Arguments: json.RawMessage(`{"command":"echo hi"}`)}); err != nil || !strings.Contains(result.Content, "hi") {
		t.Fatalf("a run with nobody present reaches it: %+v %v", result, err)
	}
	if overlay := shell.Overlay(unattended); !strings.Contains(overlay, `"laptop" (linux)`) {
		t.Fatalf("and is told what is attached: %q", overlay)
	}
	if overlay := shell.Overlay(ctx); !strings.Contains(overlay, `"laptop" (linux)`) || !strings.Contains(overlay, "/home/alice") {
		t.Fatalf("overlay %q", overlay)
	}
}

func TestFilesystemRisksByAction(t *testing.T) {
	configuration := config.Default()
	configuration.Agent.Enabled = true
	filesystem := find(t, "filesystem")
	for action, want := range map[string]tools.Risk{"read": tools.RiskRead, "list": tools.RiskRead, "search": tools.RiskRead, "grep": tools.RiskRead, "write": tools.RiskWrite, "edit": tools.RiskWrite, "append": tools.RiskWrite, "copy": tools.RiskWrite, "mkdir": tools.RiskWrite, "move": tools.RiskDestructive, "delete": tools.RiskDestructive} {
		if got := filesystem.RiskOf(json.RawMessage(`{"action":"` + action + `","path":"x"}`)); got != want {
			t.Errorf("%s: %s, want %s", action, got, want)
		}
	}
	// The action decides, and the path never does. A list of paths worth
	// asking about was tried and removed: naming some of the dangerous
	// places reads as though it names them all.
	for _, path := range []string{"~/.bashrc", "~/.ssh/authorized_keys", "/etc/passwd"} {
		if got := filesystem.RiskOf(json.RawMessage(`{"action":"write","path":"` + path + `"}`)); got != tools.RiskWrite {
			t.Errorf("writing %s is an ordinary write, got %s", path, got)
		}
	}
	attached := &fakeComputer{}
	ctx := tools.WithRun(context.Background(), &fakeRun{computer: attached, config: configuration})
	result, err := filesystem.Run(ctx, &tools.Call{Arguments: json.RawMessage(`{"action":"list","path":"~/Documents"}`)})
	if err != nil || !strings.Contains(result.Content, "notes.txt") {
		t.Fatalf("list: %+v %v", result, err)
	}
	if _, err := filesystem.Run(ctx, &tools.Call{Arguments: json.RawMessage(`{"action":"move","path":"a"}`)}); err == nil {
		t.Fatal("a move needs a destination")
	}
	if _, err := filesystem.Run(ctx, &tools.Call{Arguments: json.RawMessage(`{"action":"burn","path":"a"}`)}); err == nil {
		t.Fatal("an unknown action is refused")
	}
}

// Several computers are named with what each is for, when the person said.
//
// A caller asking without naming one is told which are attached; told only
// two host names, it still had to guess which was the one it wanted.
func TestSeveralComputersAreNamedWithWhatEachIsFor(t *testing.T) {
	listed := names([]tools.Computer{
		&fakeComputer{name: "desk", description: "the computer at home, with the family photos"},
		&fakeComputer{name: "travel"},
	})
	if listed != "desk, the computer at home, with the family photos; travel" {
		t.Errorf("listed as %q", listed)
	}
}

// A read that finds a file that is not text says how to get the file.
func TestABinaryReadSaysHowToGetTheFile(t *testing.T) {
	binary := withBinaryHint(&tools.Result{Content: `{"path":"/tmp/shot.png","bytes":5000,"binary":true}`}, "desk", "/tmp/shot.png")
	if !strings.Contains(binary.Content, "share_file") || !strings.Contains(binary.Content, `\"desk\"`) {
		t.Errorf("a binary read answered %s", binary.Content)
	}
	text := withBinaryHint(&tools.Result{Content: `{"path":"/tmp/notes.txt","content":"hello"}`}, "desk", "/tmp/notes.txt")
	if strings.Contains(text.Content, "share_file") {
		t.Errorf("a text read was given the hint: %s", text.Content)
	}
}

// backgroundComputer is a computer whose program keeps background commands.
type backgroundComputer struct {
	fakeComputer
}

func (self *backgroundComputer) HasBackground() bool { return true }

// A command past its wait goes on in the background where the program can
// keep it, and the answer says so; a program that cannot is asked for
// nothing it does not know.
func TestACommandPastItsWaitGoesOnWhereTheProgramCanKeepIt(t *testing.T) {
	configuration := config.Default()
	configuration.Agent.Enabled = true
	shell := find(t, "shell")

	attached := &backgroundComputer{fakeComputer{answers: map[string]string{
		"shell": `{"stdout":"compiling\n","stderr":"","exitCode":0,"seconds":120,"backgroundId":"01BUILD"}`,
	}}}
	run := &fakeRun{computer: attached, config: configuration}
	result, err := shell.Run(tools.WithRun(context.Background(), run), &tools.Call{Arguments: json.RawMessage(`{"command":"make"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(attached.asked[0], `"shouldKeepOnTimeout":true`) || !strings.Contains(attached.asked[0], `"origin":`) {
		t.Fatalf("the program is asked to keep it past its wait, and told whom to tell: %v", attached.asked)
	}
	if !strings.Contains(result.Content, "goes on in the background") || !strings.Contains(result.Content, "01BUILD") || strings.Contains(result.Content, "exitCode") {
		t.Fatalf("the answer says it is still running, without an exit code it does not have: %s", result.Content)
	}

	// Nobody present, in a conversation that can be woken -- a schedule's,
	// a goal's: kept past its wait like any other.
	scheduled := &fakeRun{headless: true, computer: attached, config: configuration}
	if _, err := shell.Run(tools.WithRun(context.Background(), scheduled), &tools.Call{Arguments: json.RawMessage(`{"command":"make"}`)}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(attached.asked[1], `"shouldKeepOnTimeout":true`) || strings.Contains(attached.asked[1], "isUnwakeable") {
		t.Fatalf("a scheduled turn leaves a command running, to be woken: %s", attached.asked[1])
	}
	// A run that is a transcript of its own, such as a night's, has nothing
	// to wake: past its wait it is killed, and it starts nothing in the
	// background.
	night := &fakeRun{headless: true, conversationKind: models.AgentConversationRun, computer: attached, config: configuration}
	if _, err := shell.Run(tools.WithRun(context.Background(), night), &tools.Call{Arguments: json.RawMessage(`{"command":"make"}`)}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(attached.asked[2], "shouldKeepOnTimeout") || !strings.Contains(attached.asked[2], `"isUnwakeable":true`) {
		t.Fatalf("a run of its own does not leave a command running: %s", attached.asked[2])
	}
	if _, err := shell.Run(tools.WithRun(context.Background(), night), &tools.Call{Arguments: json.RawMessage(`{"command":"make","isBackground":true}`)}); err == nil || !strings.Contains(err.Error(), "no conversation to be woken") {
		t.Fatalf("nor start one in the background: %v", err)
	}
	// A call from the command line has no conversation and somebody there:
	// it keeps the command and reads it itself, as it always could.
	direct := &fakeRun{conversationKind: noConversation, computer: attached, config: configuration}
	if _, err := shell.Run(tools.WithRun(context.Background(), direct), &tools.Call{Arguments: json.RawMessage(`{"command":"make","isBackground":true}`)}); err != nil {
		t.Fatalf("a call with no conversation may start one in the background: %v", err)
	}

	// A program that predates background commands is asked for none.
	old := &fakeComputer{}
	oldRun := tools.WithRun(context.Background(), &fakeRun{computer: old, config: configuration})
	if _, err := shell.Run(oldRun, &tools.Call{Arguments: json.RawMessage(`{"command":"make"}`)}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(old.asked[0], "shouldKeepOnTimeout") || strings.Contains(old.asked[0], "origin") {
		t.Fatalf("an old program is sent what it always was: %s", old.asked[0])
	}
	if _, err := shell.Run(oldRun, &tools.Call{Arguments: json.RawMessage(`{"command":"make","isBackground":true}`)}); err == nil || !strings.Contains(err.Error(), "update") {
		t.Fatalf("and asking it for the background says to update it: %v", err)
	}
}

// The agent stopping its own command is not woken to hear that it ended.
func TestStoppingACommandAcknowledgesItsEnding(t *testing.T) {
	configuration := config.Default()
	configuration.Agent.Enabled = true
	shell := find(t, "shell")
	attached := &backgroundComputer{fakeComputer{answers: map[string]string{
		"background_stop": `{"id":"01LOOP","isRunning":false,"stopReason":"stopped","origin":{"agentId":"a"}}`,
		"background_list": `[{"id":"01LOOP","command":"sleep 60","isRunning":true,"origin":{"conversationId":"c1"}}]`,
	}}}
	ctx := tools.WithRun(context.Background(), &fakeRun{computer: attached, config: configuration})
	result, err := shell.Run(ctx, &tools.Call{Arguments: json.RawMessage(`{"action":"stop","id":"01LOOP"}`)})
	if err != nil || !strings.Contains(attached.asked[0], `"isAcknowledged":true`) || strings.Contains(result.Content, "origin") {
		t.Fatalf("stop: %v %v %+v", attached.asked, err, result)
	}
	if _, err := shell.Run(ctx, &tools.Call{Arguments: json.RawMessage(`{"action":"read"}`)}); err == nil {
		t.Fatal("read needs an id")
	}
	result, err = shell.Run(ctx, &tools.Call{Arguments: json.RawMessage(`{"action":"list"}`)})
	if err != nil || !strings.Contains(result.Content, "01LOOP") || strings.Contains(result.Content, "origin") || !result.Untrusted {
		t.Fatalf("list: %+v %v", result, err)
	}
}

// A command that printed more than an answer holds still says it is running
// and under which id: the cut is made after the note, not before it.
func TestALongOutputKeepsTheBackgroundID(t *testing.T) {
	configuration := config.Default()
	configuration.Agent.Enabled = true
	shell := find(t, "shell")
	long := strings.Repeat("compiling a file\n", 5000)
	encoded, _ := json.Marshal(map[string]any{"stdout": long, "stderr": "", "exitCode": 0, "seconds": 120, "backgroundId": "01LONG"})
	attached := &backgroundComputer{fakeComputer{answers: map[string]string{"shell": string(encoded)}}}
	result, err := shell.Run(tools.WithRun(context.Background(), &fakeRun{computer: attached, config: configuration}), &tools.Call{Arguments: json.RawMessage(`{"command":"make"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) > tools.ResultCharacters+100 || !strings.Contains(result.Content, "01LONG") || !strings.Contains(result.Content, "woken when it ends") {
		t.Fatalf("the id and the note survive the cut: %d characters, %q", len(result.Content), result.Content[:200])
	}
}

// A file read longer than the run keeps comes back as fewer whole lines, still
// JSON, with lines, offset and more as the computer gave them and nextOffset
// saying where to read on. Cutting the encoded answer instead took exactly
// those fields, which come after content.
func TestALongReadGivesFewerLinesAndSaysWhereToReadOn(t *testing.T) {
	configuration := config.Default()
	configuration.Agent.Enabled = true
	filesystem := find(t, "filesystem")
	var lines []string
	for lineNumber := 0; lineNumber < 600; lineNumber++ {
		lines = append(lines, "a line of the file <with> markup & such "+strings.Repeat("é", lineNumber%7))
	}
	encoded, _ := json.Marshal(map[string]any{"path": "/tmp/example.txt", "lines": 1200, "offset": 300, "content": strings.Join(lines, "\n"), "more": true})
	for _, budget := range []int{0, 7744} {
		attached := &fakeComputer{answers: map[string]string{"filesystem": string(encoded)}}
		run := &fakeRun{computer: attached, config: configuration, resultCharacters: budget}
		result, err := filesystem.Run(tools.WithRun(context.Background(), run), &tools.Call{Arguments: json.RawMessage(`{"action":"read","path":"example.txt","offset":300}`)})
		if err != nil {
			t.Fatal(err)
		}
		if limit := tools.ResultCharactersOf(run); len(result.Content) > limit {
			t.Fatalf("budget %d: the answer is %d characters", limit, len(result.Content))
		}
		var answer struct {
			Content    string `json:"content"`
			Lines      int    `json:"lines"`
			Offset     int    `json:"offset"`
			More       bool   `json:"more"`
			NextOffset int    `json:"nextOffset"`
			CutNote    string `json:"cutNote"`
		}
		if err := json.Unmarshal([]byte(result.Content), &answer); err != nil {
			t.Fatalf("budget %d: the answer is not JSON: %s", budget, err)
		}
		shownCount := len(strings.Split(answer.Content, "\n"))
		if answer.Lines != 1200 || answer.Offset != 300 || !answer.More || answer.NextOffset != 300+shownCount {
			t.Fatalf("budget %d: lines %d, offset %d, more %v, nextOffset %d after %d lines shown",
				budget, answer.Lines, answer.Offset, answer.More, answer.NextOffset, shownCount)
		}
		if answer.Content != strings.Join(lines[:shownCount], "\n") {
			t.Fatalf("budget %d: the lines shown are not the first %d whole", budget, shownCount)
		}
		if !strings.Contains(answer.CutNote, "read on with offset") {
			t.Fatalf("budget %d: the note does not say how to read on: %q", budget, answer.CutNote)
		}
	}
}

// A page of markup is measured as it is sent: json.Marshal writes each <, >
// and & as six bytes, and a page measured with it came out half the size it
// had room for.
func TestAReadOfMarkupFillsItsBudget(t *testing.T) {
	lines := make([]string, 2000)
	for index := range lines {
		lines[index] = "<p>one & two</p>"
	}
	encoded, _ := json.Marshal(map[string]any{"path": "/tmp/example.html", "lines": 2000, "offset": 0, "content": strings.Join(lines, "\n"), "more": false})
	fitted := fitRead(encoded, 8000)
	if len(fitted) > 8000 || len(fitted) < 8000-40 {
		t.Fatalf("a page with room for 8000 bytes came out as %d", len(fitted))
	}
	if !json.Valid(fitted) {
		t.Fatal("the page is not JSON")
	}
}

// One line longer than a whole answer is cut, the answer stays JSON, and
// reading on starts at the line after it.
func TestALineLongerThanAnAnswerIsCutAndReadingOnSkipsIt(t *testing.T) {
	encoded, _ := json.Marshal(map[string]any{"path": "/tmp/example.min.js", "lines": 2, "offset": 0, "content": strings.Repeat("x", 20000) + "\nend", "more": false})
	fitted := fitRead(encoded, 8000)
	if len(fitted) > 8000 {
		t.Fatalf("the answer is %d characters", len(fitted))
	}
	var answer map[string]any
	if err := json.Unmarshal(fitted, &answer); err != nil {
		t.Fatalf("not JSON: %s", err)
	}
	note, _ := answer["cutNote"].(string)
	if answer["nextOffset"] != float64(1) || answer["more"] != true || !strings.Contains(note, "longer than one answer holds") {
		t.Fatalf("nextOffset %v, more %v, note %q", answer["nextOffset"], answer["more"], note)
	}
}
