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
	fake.setAgent("w1:p1", CodingAgentKindGrok, "working", "plum", "")
	resolved := pending + `{"type":"permission_resolved","decision":"allow","wait_ms":4000}` + "\n"
	writeFile(t, eventsPath, resolved)
	check(HerdrSessionStateWorking, false)
	writeFile(t, eventsPath, resolved+`{"type":"turn_ended"}`+"\n")
	check(HerdrSessionStateIdle, false)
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

func TestAgentInputBoxes(t *testing.T) {
	t.Parallel()
	for _, each := range []struct{ kind, screen, want string }{
		{CodingAgentKindAntigravity, testRule + "> pick pears\n  tomorrow\n" + testRule, "pick pears\ntomorrow"},
		{CodingAgentKindAntigravity, testRule + "> earlier\n\nDone\n" + testRule + ">\n" + testRule, ""},
		{CodingAgentKindGrok, "╭────╮\n│ ❯ pick pears │\n│   tomorrow │\n╰────╯", "pick pears\ntomorrow"},
		{CodingAgentKindGrok, "╭────╮\n│ ❯ \x1b[2mhint\x1b[0m │\n╰────╯", ""},
	} {
		if got, _ := unsentText(each.kind, each.screen); got != each.want {
			t.Errorf("%s draft %q, want %q", each.kind, got, each.want)
		}
	}
}
