package computer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readHerdrFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "herdr", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func optionLabels(question *HerdrQuestion) []string {
	labels := []string{}
	for _, option := range question.Options {
		labels = append(labels, option.OptionLabel)
	}
	return labels
}

func TestEveryFormOfBothAgentsIsRecognizedFromTheScreen(t *testing.T) {
	cases := []struct {
		fixture          string
		codingAgentKind  string
		questionKind     string
		isMultipleChoice bool
		labels           []string
		questionHas      string
	}{
		{"claude-single", CodingAgentKindClaude, HerdrQuestionKindQuestion, false,
			[]string{"Apple", "Banana", "Cherry", "Type something", "Chat about this"}, "Which fruit should we pick?"},
		{"claude-multi", CodingAgentKindClaude, HerdrQuestionKindQuestion, true,
			[]string{"Cheese", "Olives", "Basil", "Type something", "Chat about this"}, "Which toppings do you want?"},
		{"claude-multi-review", CodingAgentKindClaude, HerdrQuestionKindQuestion, false,
			[]string{"Submit answers", "Cancel"}, "Ready to submit your answers?"},
		{"claude-tool", CodingAgentKindClaude, HerdrQuestionKindToolApproval, false,
			[]string{"Yes", "Yes, and don’t ask again for: curl -sI https://example.com/", "Yes, and switch to auto mode · auto mode handles these prompts for you", "No"},
			"curl -sI https://example.com/ | head -1"},
		{"claude-edit", CodingAgentKindClaude, HerdrQuestionKindToolApproval, false,
			[]string{"Yes", "Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session (shift+tab)", "No"},
			"Do you want to create hello.txt?"},
		{"claude-plan", CodingAgentKindClaude, HerdrQuestionKindPlanApproval, false,
			[]string{"Yes, and use auto mode", "Yes, manually approve edits", "Tell Claude what to change"}, "Verify with cat hello.txt."},
		{"codex-approval", CodingAgentKindCodex, HerdrQuestionKindToolApproval, false,
			[]string{"Yes, proceed (y)", "Yes, and don't ask again for commands that start with `curl -sI https:// example.com/` (p)", "No, and tell Codex what to do differently (esc)"},
			"$ curl -sI https://example.com/"},
	}
	for _, each := range cases {
		t.Run(each.fixture, func(t *testing.T) {
			question := recognizeQuestion(each.codingAgentKind, readHerdrFixture(t, each.fixture))
			if question == nil {
				t.Fatal("no question recognized")
			}
			if question.HerdrQuestionKind != each.questionKind || question.IsMultipleChoice != each.isMultipleChoice {
				t.Errorf("kind %q, multiple %v", question.HerdrQuestionKind, question.IsMultipleChoice)
			}
			if got := strings.Join(optionLabels(question), " | "); got != strings.Join(each.labels, " | ") {
				t.Errorf("options\n got: %s\nwant: %s", got, strings.Join(each.labels, " | "))
			}
			if !strings.Contains(question.QuestionText, each.questionHas) {
				t.Errorf("question text lacks %q:\n%s", each.questionHas, question.QuestionText)
			}
			if len(question.QuestionFingerprint) != 16 {
				t.Errorf("fingerprint %q", question.QuestionFingerprint)
			}
		})
	}
}

func TestAClaudeQuestionKeepsItsOptionDescriptionsAndKinds(t *testing.T) {
	question := recognizeQuestion(CodingAgentKindClaude, readHerdrFixture(t, "claude-single"))
	if question == nil {
		t.Fatal("no question recognized")
	}
	if question.Options[1].OptionDescription != "Soft and easy to peel, a quick source of energy." {
		t.Errorf("description %q", question.Options[1].OptionDescription)
	}
	if question.Options[3].HerdrOptionKind != HerdrOptionKindFreeText || question.Options[4].HerdrOptionKind != HerdrOptionKindChat {
		t.Errorf("kinds %+v", question.Options)
	}
	if strings.Contains(question.QuestionText, "Fruit") {
		t.Errorf("the form's header is not the question: %q", question.QuestionText)
	}
}

func TestAScreenWithoutAFormHasNoQuestion(t *testing.T) {
	for _, fixture := range []string{"claude-idle", "claude-working", "codex-idle"} {
		kind := CodingAgentKindClaude
		if strings.HasPrefix(fixture, "codex") {
			kind = CodingAgentKindCodex
		}
		if question := recognizeQuestion(kind, readHerdrFixture(t, fixture)); question != nil {
			t.Errorf("%s: recognized %+v", fixture, question)
		}
	}
}

func TestTheSameQuestionHasTheSameFingerprintAndAnotherDoesNot(t *testing.T) {
	first := recognizeQuestion(CodingAgentKindClaude, readHerdrFixture(t, "claude-single"))
	again := recognizeQuestion(CodingAgentKindClaude, "some output above\n"+readHerdrFixture(t, "claude-single"))
	other := recognizeQuestion(CodingAgentKindClaude, readHerdrFixture(t, "claude-multi"))
	if first.QuestionFingerprint != again.QuestionFingerprint {
		t.Error("the same question read twice differs")
	}
	if first.QuestionFingerprint == other.QuestionFingerprint {
		t.Error("two questions share a fingerprint")
	}
}

func TestTypingAnAnswerDoesNotMakeTheQuestionAnother(t *testing.T) {
	cases := []struct {
		fixture, freeTextLine, freeTextLabel string
		freeTextOptionNumber                 int
	}{
		{"claude-single", "4. Type something.", "Type something", 4},
		{"claude-multi", "4. [ ] Type something", "Type something", 4},
		{"claude-plan", "3. Tell Claude what to change", "Tell Claude what to change", 3},
	}
	for _, testCase := range cases {
		screen := readHerdrFixture(t, testCase.fixture)
		if !strings.Contains(screen, testCase.freeTextLine) {
			t.Fatalf("%s: the fixture has no %q", testCase.fixture, testCase.freeTextLine)
		}
		before := recognizeQuestion(CodingAgentKindClaude, screen)
		if before == nil {
			t.Fatalf("%s: no question recognized", testCase.fixture)
		}
		numberPrefix := testCase.freeTextLine[:strings.Index(testCase.freeTextLine, ".")+2]
		for _, typed := range []string{"t", "the left one watches zone 2"} {
			after := recognizeQuestion(CodingAgentKindClaude, strings.Replace(screen, testCase.freeTextLine, numberPrefix+typed, 1))
			if after == nil {
				t.Fatalf("%s %q: no question recognized", testCase.fixture, typed)
			}
			if after.QuestionFingerprint != before.QuestionFingerprint {
				t.Errorf("%s %q: typing made another question", testCase.fixture, typed)
			}
			freeText := after.Options[testCase.freeTextOptionNumber-1]
			if freeText.HerdrOptionKind != HerdrOptionKindFreeText || freeText.OptionLabel != testCase.freeTextLabel {
				t.Errorf("%s %q: the typed-into option is %+v", testCase.fixture, typed, freeText)
			}
		}
	}
}

func TestAFormWithoutNumbersIsAnsweredWithTheArrows(t *testing.T) {
	question := recognizeQuestion(CodingAgentKindClaude, readHerdrFixture(t, "claude-trust"))
	if question == nil {
		t.Fatal("no question recognized")
	}
	if got := strings.Join(optionLabels(question), " | "); got != "No, exit | Yes, I trust this folder" || question.CursorOptionNumber != 1 || !question.IsNumberless {
		t.Fatalf("%s, cursor on %d", got, question.CursorOptionNumber)
	}
	if !strings.Contains(question.QuestionText, "Is this a project you created or one you trust?") {
		t.Errorf("question text %q", question.QuestionText)
	}
	steps, answeredWith, err := answerSteps(question, []int{2}, "")
	if err != nil || len(steps) != 1 || strings.Join(steps[0].keys, " ") != "down enter" || answeredWith != "2. Yes, I trust this folder" {
		t.Errorf("%+v %q %v", steps, answeredWith, err)
	}
}

// Claude Code holds a message another session sent when the two run with
// different permissions, and asks whether to deliver it: a form without
// numbers, whose footer names the key that always delivers rather than
// Enter. Unrecognized, the phone showed the screen with nothing to answer.
func TestAHeldMessageFromAnotherSessionIsAQuestion(t *testing.T) {
	question := recognizeQuestion(CodingAgentKindClaude, readHerdrFixture(t, "claude-held-message"))
	if question == nil {
		t.Fatal("no question recognized")
	}
	if got := strings.Join(optionLabels(question), " | "); got != "Deny — drop it and tell the sender it was declined | Deliver this message to Claude" || question.CursorOptionNumber != 1 || !question.IsNumberless {
		t.Fatalf("%s, cursor on %d", got, question.CursorOptionNumber)
	}
	for _, said := range []string{"Held message from another session", "From docs-12: the release branch is mine"} {
		if !strings.Contains(question.QuestionText, said) {
			t.Errorf("question text %q lacks %q", question.QuestionText, said)
		}
	}
	steps, answeredWith, err := answerSteps(question, []int{2}, "")
	if err != nil || len(steps) != 1 || strings.Join(steps[0].keys, " ") != "down enter" || answeredWith != "2. Deliver this message to Claude" {
		t.Errorf("%+v %q %v", steps, answeredWith, err)
	}
}

// The footer says "To always deliver in this session, see /config." when
// the key is not bound, so the match must not depend on its case.
func TestAHeldMessageFooterIsMatchedWhateverItsCase(t *testing.T) {
	screen := strings.Replace(readHerdrFixture(t, "claude-held-message"), "ctrl+x a to always deliver", "To always deliver in this session, see /config.", 1)
	if !strings.Contains(screen, "To always deliver") {
		t.Fatal("the footer was not replaced")
	}
	question := recognizeQuestion(CodingAgentKindClaude, screen)
	if question == nil || len(question.Options) != 2 || question.CursorOptionNumber != 1 {
		t.Fatalf("%+v", question)
	}
}

// A narrow pane wraps a long label onto a line indented deeper than the
// labels. That line belongs to the option above it, not to a new option.
func TestAWrappedLabelInAFormWithoutNumbersIsOneOption(t *testing.T) {
	screen := strings.Join([]string{
		" Held message from another session",
		"",
		" ❯ Deny — drop it and tell the",
		"     sender it was declined",
		"   Deliver this message to Claude and",
		"     keep going",
		" ctrl+x a to always deliver ›",
	}, "\n")
	question := recognizeQuestion(CodingAgentKindClaude, screen)
	if question == nil {
		t.Fatal("no question recognized")
	}
	if got := strings.Join(optionLabels(question), " | "); got != "Deny — drop it and tell the sender it was declined | Deliver this message to Claude and keep going" || question.CursorOptionNumber != 1 || !question.IsNumberless {
		t.Fatalf("%s, cursor on %d", got, question.CursorOptionNumber)
	}
	steps, answeredWith, err := answerSteps(question, []int{2}, "")
	if err != nil || len(steps) != 1 || strings.Join(steps[0].keys, " ") != "down enter" || answeredWith != "2. Deliver this message to Claude and keep going" {
		t.Errorf("%+v %q %v", steps, answeredWith, err)
	}
}

// Claude Code counts down under a request it will deny on its own. The
// countdown is not part of the question, and the same request a second
// later is the same question: a fingerprint that followed the clock told
// the server a new question every second.
func TestACountdownUnderAFormIsNotPartOfTheQuestion(t *testing.T) {
	screen := readHerdrFixture(t, "claude-tool-countdown")
	first := recognizeQuestion(CodingAgentKindClaude, screen)
	if first == nil {
		t.Fatal("no question recognized")
	}
	later := recognizeQuestion(CodingAgentKindClaude, strings.Replace(screen, "in 0:12", "in 0:11", 1))
	if later == nil || later.QuestionFingerprint != first.QuestionFingerprint {
		t.Fatal("the same request a second later is another question")
	}
	if strings.Contains(first.QuestionText, "automatically deny") {
		t.Fatalf("the countdown is in the question: %q", first.QuestionText)
	}
	if !strings.Contains(first.QuestionText, "make -C build test") {
		t.Fatalf("the command is missing from the question: %q", first.QuestionText)
	}
	if got := strings.Join(optionLabels(first), " | "); got != "Yes | No" {
		t.Fatalf("options %q", got)
	}
}

// Leaving the countdown out must not leave out every time: two questions
// that differ only by one are two questions, and an answer meant for the
// first must not be taken for the second.
func TestQuestionsThatDifferOnlyByATimeAreTwo(t *testing.T) {
	screen := readHerdrFixture(t, "claude-tool-countdown")
	early := recognizeQuestion(CodingAgentKindClaude, strings.ReplaceAll(screen, "make -C build test", "run the backup at 10:30"))
	late := recognizeQuestion(CodingAgentKindClaude, strings.ReplaceAll(screen, "make -C build test", "run the backup at 14:00"))
	if early == nil || late == nil {
		t.Fatal("no question recognized")
	}
	if early.QuestionFingerprint == late.QuestionFingerprint {
		t.Fatal("two questions that differ by their time share a fingerprint")
	}
}
