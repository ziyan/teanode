package computer

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const grokPermissionScreen = `Run this command?
date
❯ 1. Yes, allow once
  2. No, reject (type to add feedback)
     Enable always-approve mode`

func TestGrokPermissionReviewAndTurnEnd(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	herdr := NewHerdr(home)
	directory := filepath.Join(home, ".grok", "sessions", "orchard", "plum")
	eventsPath := filepath.Join(directory, "events.jsonl")
	fake.setAgent("w1:p1", CodingAgentKindGrok, "idle", "plum", "")
	writeFile(t, eventsPath, "{\"type\":\"turn_started\",\"turn_number\":3}\n")
	check := func(want string, hasQuestion bool) {
		t.Helper()
		session := listForTest(t, herdr)[0]
		if session.HerdrSessionState != want || (session.Question != nil) != hasQuestion {
			t.Errorf("got %s, question %v, want %s, question %v", session.HerdrSessionState, session.Question, want, hasQuestion)
		}
	}
	check(HerdrSessionStateWorking, false)
	writeFile(t, filepath.Join(directory, "updates.jsonl"), "")
	fake.setAgent("w1:p1", CodingAgentKindGrok, "blocked", "plum", grokPermissionScreen)
	request := func(at time.Time) string {
		return fmt.Sprintf(`{"type":"phase_changed","phase":"permission_prompt","ts":%q}
{"type":"permission_requested","ts":%q}
`, at.Format(time.RFC3339Nano), at.Format(time.RFC3339Nano))
	}
	writeFile(t, eventsPath, request(time.Now()))
	check(HerdrSessionStateWorking, false)
	pending := request(time.Now().Add(-time.Minute))
	writeFile(t, eventsPath, pending)
	check(HerdrSessionStateAsking, true)
	question := listForTest(t, herdr)[0].Question
	if question == nil {
		t.Fatal("missing pending permission")
	}
	fingerprint := question.QuestionFingerprint
	fake.setAgent("w1:p1", CodingAgentKindGrok, "working", "plum", grokPermissionScreen)
	resolved := pending + `{"type":"permission_resolved","decision":"allow","wait_ms":4000}` + "\n"
	writeFile(t, eventsPath, resolved)
	check(HerdrSessionStateWorking, false)
	_, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{PaneID: "w1:p1", QuestionFingerprint: fingerprint, OptionNumbers: []int{1}})
	if pressed, _, _ := fake.recorded(); err == nil || len(pressed) > 0 {
		t.Fatalf("late answer pressed %v: %v", pressed, err)
	}
	writeFile(t, eventsPath, resolved+`{"type":"turn_ended"}`+"\n")
	check(HerdrSessionStateIdle, false)
}

func TestGrokPhasesAndPartialEvent(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	path := filepath.Join(home, ".grok", "sessions", "orchard", "plum", "events.jsonl")
	now := time.Now()
	phase := fmt.Sprintf(`{"type":"phase_changed","phase":"permission_prompt","ts":%q}`, now.Format(time.RFC3339Nano))
	writeFile(t, path, phase+"\n"+`{"type":`)
	if readGrokActivity(home, "plum", "", now, now.Add(9*time.Second)) != grokReviewing || readGrokActivity(home, "plum", "", now, now.Add(10*time.Second)) != grokWaiting {
		t.Error("partial event should not hide the permission phase")
	}
	writeFile(t, path, phase+"\n"+strings.Replace(phase, "permission_prompt", "tool_execution", 1))
	if readGrokActivity(home, "plum", "", now, now.Add(time.Minute)) != grokWorking {
		t.Error("tool execution should end the wait")
	}
}

func TestGrokPermissionAnswer(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindGrok, "blocked", "", grokPermissionScreen)
	fake.afterKeys = func(paneId string, keys []string) { fake.screens[paneId] = "" }
	herdr := NewHerdr(home)
	question := listForTest(t, herdr)[0].Question
	if question == nil || len(question.Options) != 2 || question.HerdrQuestionKind != HerdrQuestionKindToolApproval {
		t.Fatalf("expected only numbered choices, got %+v", question)
	}
	_, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{PaneID: "w1:p1", QuestionFingerprint: question.QuestionFingerprint, OptionNumbers: []int{2}})
	if pressed, _, _ := fake.recorded(); err != nil || !slices.Equal(pressed, []string{"2"}) {
		t.Errorf("pressed %v: %v", pressed, err)
	}
}

func TestAgentBlockedWithoutRecognizedOptions(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindAntigravity, "blocked", "", "")
	session := listForTest(t, NewHerdr(home))[0]
	if session.HerdrSessionState != HerdrSessionStateAsking || session.Question != nil {
		t.Fatalf("unexpected blocked session %+v", session)
	}
}

func TestAgentTrustAnswers(t *testing.T) {
	t.Parallel()
	for _, each := range []struct{ kind, screen, keys string }{
		{CodingAgentKindAntigravity, `Accessing workspace:

/example/orchard

Do you trust the contents of this project?

Antigravity CLI requires permission to read, edit, and execute files here.

> Yes, I trust this folder
  No, exit

  ↑/↓ navigate · enter confirm
  auto · low`, "down enter"},
		{CodingAgentKindGrok, `Do you trust the contents of this directory?
/example/orchard
Grok Build may run or modify contents in this directory, posing security risks.
Yes, proceed    y
No, quit        n
Grok Build`, "n"},
	} {
		home := t.TempDir()
		fake := startFakeHerdr(t, home)
		fake.setAgent("w1:p1", each.kind, "blocked", "", each.screen)
		fake.afterKeys = func(paneId string, keys []string) { fake.screens[paneId] = "" }
		herdr := NewHerdr(home)
		question := listForTest(t, herdr)[0].Question
		if question == nil || !strings.Contains(question.QuestionText, "/example/orchard") {
			t.Errorf("%s missing folder in %v", each.kind, question)
			continue
		}
		_, err := RunHerdr(context.Background(), herdr, "herdr_answer", &HerdrArguments{PaneID: "w1:p1", QuestionFingerprint: question.QuestionFingerprint, OptionNumbers: []int{2}})
		if pressed, _, _ := fake.recorded(); err != nil || !slices.Equal(pressed, []string{each.keys}) {
			t.Errorf("%s pressed %v: %v", each.kind, pressed, err)
		}
	}
}

func TestAgentInputPreventsSending(t *testing.T) {
	t.Parallel()
	for kind, screen := range map[string]string{
		CodingAgentKindAntigravity: testRule + "> pick pears\n" + testRule,
		CodingAgentKindGrok:        "╭────╮\n│ ❯ pick pears │\n╰────╯",
	} {
		home := t.TempDir()
		fake := startFakeHerdr(t, home)
		fake.setAgent("w1:p1", kind, "idle", "", screen)
		fake.coloredScreens["w1:p1"] = screen
		_, err := RunHerdr(context.Background(), NewHerdr(home), "herdr_send", &HerdrArguments{PaneID: "w1:p1", Text: "next", ShouldKeepDraft: true})
		if pressed, typed, prompted := fake.recorded(); err == nil || !strings.Contains(err.Error(), "unfinished") || len(pressed)+len(typed)+len(prompted) != 0 {
			t.Errorf("%s sent into a draft: %v %v %v %v", kind, pressed, typed, prompted, err)
		}
	}
}

func TestAgentInputBoxes(t *testing.T) {
	t.Parallel()
	for _, each := range []struct{ kind, screen, want string }{
		{CodingAgentKindAntigravity, testRule + "> pick pears\n  tomorrow\n" + testRule, "pick pears\ntomorrow"},
		{CodingAgentKindAntigravity, testRule + "> earlier\n\nDone\n" + testRule + ">\n" + testRule, ""},
		{CodingAgentKindGrok, "│ ❯ pick pears │", "pick pears"},
		{CodingAgentKindGrok, "╭────╮\n│ ❯ pick pears │\n│   tomorrow │\n╰────╯", "pick pears\ntomorrow"},
		{CodingAgentKindGrok, "╭────╮\n│ ❯ \x1b[2mhint\x1b[0m │\n╰────╯", ""},
	} {
		if got, _ := unsentText(each.kind, each.screen); got != each.want {
			t.Errorf("%s draft %q, want %q", each.kind, got, each.want)
		}
	}
}

func TestGrokResumeIgnoresThePreviousProcess(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	startedAt := time.Now().Add(-time.Minute)
	startCodexAt(t, startedAt)
	fake.setAgent("w1:p1", CodingAgentKindGrok, "idle", "", "")
	fake.processes = map[string][]map[string]any{"w1:p1": {{"pid": 300, "name": "grok"}}}
	writeFile(t, filepath.Join(home, ".grok", "active_sessions.json"), `[{"session_id":"plum","pid":300}]`)
	eventsPath := filepath.Join(home, ".grok", "sessions", "orchard", "plum", "events.jsonl")
	herdr := NewHerdr(home)
	for _, each := range []struct {
		eventType string
		offset    time.Duration
		want      string
	}{
		{"turn_started", -time.Second, HerdrSessionStateIdle},
		{"permission_requested", -time.Second, HerdrSessionStateIdle},
		{"turn_started", time.Second, HerdrSessionStateWorking},
		{"permission_requested", time.Second, HerdrSessionStateAsking},
	} {
		writeFile(t, eventsPath, fmt.Sprintf(`{"type":%q,"ts":%q}`, each.eventType, startedAt.Add(each.offset).Format(time.RFC3339Nano)))
		session := listForTest(t, herdr)[0]
		if session.CodingSessionID != "plum" || session.HerdrSessionState != each.want {
			t.Errorf("%s at %s from start: session %q is %s, want %s", each.eventType, each.offset, session.CodingSessionID, session.HerdrSessionState, each.want)
		}
	}
}
