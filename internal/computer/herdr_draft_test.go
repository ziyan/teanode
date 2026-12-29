package computer

import (
	"strings"
	"testing"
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
		codingAgentKind, screen string
		hasUnsentText           bool
	}{
		"claude, empty":        {CodingAgentKindClaude, claude("❯\u00a0"), false},
		"claude, a suggestion": {CodingAgentKindClaude, claude("❯\u00a0\x1b[7mw\x1b[27m\x1b[2mater the beds\x1b[22m"), false},
		"claude, begun":        {CodingAgentKindClaude, claude("❯\u00a0water the be"), true},
		"claude, second line":  {CodingAgentKindClaude, claude("❯\u00a0\r\n  water the be"), true},
		"claude, a color":      {CodingAgentKindClaude, claude("❯\u00a0\x1b[38;2;2;2;7m/goal\x1b[39m"), true},
		"claude, shell mode":   {CodingAgentKindClaude, claude("!\u00a0"), true},
		"codex, a suggestion":  {CodingAgentKindCodex, codex("\x1b[0m\x1b[2m\x1b[38;2;255;255;255mAsk for anything"), false},
		"codex, begun":         {CodingAgentKindCodex, codex("\x1b[38;5;2mwater the be"), true},
		"no input":             {CodingAgentKindClaude, "● Working\r\n", false},
	} {
		if found := hasUnsentText(each.codingAgentKind, each.screen); found != each.hasUnsentText {
			t.Errorf("%s: %t", name, found)
		}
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
