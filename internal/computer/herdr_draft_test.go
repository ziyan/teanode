package computer

import (
	"strings"
	"testing"
	"time"
)

const testRule = "\x1b[0m\x1b[38;2;136;136;136m──────────────────────────────\x1b[0m\r\n"

func TestAnUnfinishedMessageIsToldFromWhatTheProgramSuggests(t *testing.T) {
	t.Parallel()
	claude := func(input string) string {
		return "❯ an earlier message\r\n\r\n● Done.\r\n\r\n" + testRule + input + "\r\n" + testRule + "  \x1b[0m\x1b[38;2;168;168;168mauto mode on\x1b[0m\r\n"
	}
	codex := func(input string) string {
		return "› an earlier message\r\n\r\n• Done.\r\n\r\n\x1b[0m\x1b[48;2;57;57;57m          \r\n\x1b[0m\x1b[1m\x1b[48;2;57;57;57m›\x1b[0m " + input + "\x1b[0m\r\n\x1b[48;2;57;57;57m        \r\n  \x1b[0mmodel · garden\x1b[0m"
	}
	for name, each := range map[string]struct {
		codingAgentKind, screen, unsent string
		isPrompt                        bool
	}{
		"claude, empty":        {CodingAgentKindClaude, claude("❯\u00a0"), "", true},
		"claude, a suggestion": {CodingAgentKindClaude, claude("❯\u00a0\x1b[7mw\x1b[27m\x1b[2mater the beds\x1b[22m"), "", true},
		"claude, not in focus": {CodingAgentKindClaude, claude("❯\u00a0\x1b[0m\x1b[2mwater the beds\x1b[0m"), "", true},
		"claude, begun":        {CodingAgentKindClaude, claude("❯\u00a0water the be"), "water the be", true},
		"claude, second line":  {CodingAgentKindClaude, claude("❯\u00a0\r\n  water the be"), "water the be", true},
		"claude, a color":      {CodingAgentKindClaude, claude("❯\u00a0\x1b[38;2;2;2;7m/goal\x1b[39m"), "/goal", true},
		"claude, shell mode":   {CodingAgentKindClaude, claude("!\u00a0"), "!", false},
		"codex, a suggestion":  {CodingAgentKindCodex, codex("\x1b[0m\x1b[2m\x1b[38;2;255;255;255mAsk for anything"), "", false},
		"codex, begun":         {CodingAgentKindCodex, codex("\x1b[38;5;2mwater the be"), "water the be", false},
		"codex, a menu":        {CodingAgentKindCodex, "Trust it?\r\n\x1b[1m› 1. Trust\x1b[0m\r\n  2. Not now\r\n", "1. Trust\n2. Not now", false},
		"no input":             {CodingAgentKindClaude, "● Working\r\n", "", false},
	} {
		if text, isPrompt := unsentText(each.codingAgentKind, each.screen); text != each.unsent || isPrompt != each.isPrompt {
			t.Errorf("%s: %q %t", name, text, isPrompt)
		}
	}
}

func TestWordsThatStandStillAreNotWaitedForForever(t *testing.T) {
	t.Parallel()
	herdr := NewHerdr(t.TempDir())
	now := time.Now()
	claude := func(text string) string { return testRule + "❯\u00a0" + text + "\r\n" + testRule }
	for _, step := range []struct {
		text           string
		after          time.Duration
		isBeingWritten bool
	}{
		{"water the be", 0, true}, {"water the be", 9 * time.Minute, true}, {"water the beds", 11 * time.Minute, true},
		{"water the beds", 20 * time.Minute, true}, {"water the beds", 22 * time.Minute, false},
		{"", 23 * time.Minute, false}, {"water the beds", 24 * time.Minute, true},
	} {
		if herdr.isBeingWrittenIn("w1:p1", CodingAgentKindClaude, claude(step.text), now.Add(step.after)) != step.isBeingWritten {
			t.Errorf("%q after %s", step.text, step.after)
		}
	}
	menu := "\x1b[1m› 1. Trust\x1b[0m\r\n"
	if !herdr.isBeingWrittenIn("w1:p2", CodingAgentKindCodex, menu, now) || !herdr.isBeingWrittenIn("w1:p2", CodingAgentKindCodex, menu, now.Add(time.Hour)) {
		t.Error("a menu is never typed into")
	}
}

func TestWhatClaudeCodeSuggestsIsPassedOn(t *testing.T) {
	t.Parallel()
	for name, each := range map[string]struct{ codingAgentKind, input, suggested string }{
		"a suggestion":         {CodingAgentKindClaude, "❯\u00a0\x1b[7mw\x1b[27m\x1b[2mater the beds\x1b[22m", "water the beds"},
		"on two lines":         {CodingAgentKindClaude, "❯\u00a0\x1b[2mwater the beds\x1b[22m\r\n  \x1b[2mand the pots\x1b[22m", "water the beds and the pots"},
		"typed words":          {CodingAgentKindClaude, "❯\u00a0water the beds", ""},
		"a completion":         {CodingAgentKindClaude, "❯\u00a0/wa\x1b[2mter\x1b[22m", ""},
		"empty":                {CodingAgentKindClaude, "❯\u00a0", ""},
		"an example of use":    {CodingAgentKindClaude, "❯\u00a0\x1b[2mTry \"write a test for beds.go\"\x1b[22m", ""},
		"a hint about a key":   {CodingAgentKindClaude, "❯\u00a0\x1b[2mPress up to edit queued messages\x1b[22m", ""},
		"codex's fixed prompt": {CodingAgentKindCodex, "› \x1b[2mAsk for anything\x1b[22m", ""},
	} {
		if text := suggestedText(each.codingAgentKind, testRule+each.input+"\r\n"+testRule); text != each.suggested {
			t.Errorf("%s: %q", name, text)
		}
	}
}

func TestASuggestionIsLookedForOnceForEachScreen(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	show := func(status, plain, colored string) {
		fake.setAgent("w1:p1", CodingAgentKindClaude, status, "", testRule+plain+"\r\n"+testRule)
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.coloredScreens["w1:p1"] = testRule + colored + "\r\n" + testRule
	}
	herdr := NewHerdr(home)
	suggested := func() string { return listForTest(t, herdr)[0].SuggestedText }
	show("idle", "❯\u00a0water the beds", "❯\u00a0\x1b[2mwater the beds\x1b[22m")
	if first, second := suggested(), suggested(); first != "water the beds" || second != first {
		t.Errorf("suggested %q, then %q", first, second)
	}
	readCount := func() int {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		return fake.readCounts["w1:p1"]
	}()
	if readCount != 2 {
		t.Errorf("the pane was read %d times, want its screen once plain and once with colors", readCount)
	}
	show("working", "❯\u00a0water the beds", "❯\u00a0\x1b[2mwater the beds\x1b[22m")
	if text := suggested(); text != "" {
		t.Errorf("a session at work suggested %q", text)
	}
}

func TestALineOfTheTeamsWaitsForAnUnfinishedMessage(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	fake.setAgent("w1:p1", CodingAgentKindClaude, HerdrSessionStateIdle, "", "")
	herdr := NewHerdr(home)
	draw := func(input string) {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.coloredScreens["w1:p1"] = testRule + "❯\u00a0" + input + "\r\n" + testRule
	}
	send := func(shouldKeepDraft bool) error {
		_, err := herdr.send(t.Context(), &HerdrArguments{PaneID: "w1:p1", Text: "The beds are done.", ShouldKeepDraft: shouldKeepDraft})
		return err
	}
	draw("water the be")
	if err := send(true); err == nil || !strings.Contains(err.Error(), "unfinished message") {
		t.Fatalf("an unfinished message is not sent along: %v", err)
	}
	if _, _, prompted := fake.recorded(); len(prompted) != 0 {
		t.Fatalf("something was typed: %q", prompted)
	}
	if err := send(false); err != nil {
		t.Fatalf("what the person sends goes as before: %s", err)
	}
	draw("")
	if err := send(true); err != nil {
		t.Fatalf("typed once the input is empty: %s", err)
	}
}
