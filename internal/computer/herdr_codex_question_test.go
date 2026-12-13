package computer

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const codexQueuedQuestionHistory = `{"type":"event_msg","payload":{"type":"task_started"}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","id":"question-batch","questions":[{"title":"Which fruit should we pick?","options":["Apple","Banana"]},{"title":"What should the shelf-label say?"}]}}}
`

const codexCollapsedQuestions = `  ? 2 questions · 12s
    shift+← to answer

› Continue with the task
`

const codexFirstQuestion = `  1 of 2
  Which fruit should we pick?

  › 1. Apple
    2. Banana
    3. Other

  enter submit   ⌃] skip   ⇧→ main prompt   ⇧← next question
`

const codexSecondQuestion = `  What should the shelf-
  label say?

  Type your answer

  enter submit   ⌃] skip   ⇧→ main prompt
`

const codexQueuedAnswer = `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<send_user_message_question_reply>\n[{\"questionItemId\":\"[\\\"request_user_input_async\\\",\\\"question-batch\\\",0]\",\"answer\":\"Banana\"}]\n</send_user_message_question_reply>"}]}}
`

func TestCodexQueuedQuestionsAreAnsweredIndividually(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	paneId := "w1:p1"
	fake.setAgent(paneId, CodingAgentKindCodex, "working", "session-example", codexCollapsedQuestions)
	path := writeCodexHistory(t, home, "session-example", codexQueuedQuestionHistory)
	herdr := NewHerdr(home)
	var enterCount int
	fake.afterText = func(paneId, pastedText string) {
		fake.screens[paneId] = strings.Replace(codexSecondQuestion, "Type your answer", pastedText, 1)
	}
	fake.afterKeys = func(paneId string, keys []string) {
		switch strings.Join(keys, " ") {
		case "shift+left":
			fake.screens[paneId] = codexFirstQuestion
		case "down":
			fake.screens[paneId] = strings.ReplaceAll(strings.ReplaceAll(codexFirstQuestion, "› 1.", "  1."), "  2.", "› 2.")
		case "enter":
			enterCount++
			if enterCount == 1 {
				if err := os.WriteFile(path, []byte(codexQueuedQuestionHistory+codexQueuedAnswer), 0o600); err != nil {
					t.Error(err)
				}
				fake.screens[paneId] = codexSecondQuestion
			} else {
				fake.screens[paneId] = "› Continue with the task"
			}
		}
	}

	session := listForTest(t, herdr)[0]
	if session.Question == nil || session.Question.QuestionText != "Which fruit should we pick?" || session.HerdrSessionState != HerdrSessionStateAsking {
		t.Fatalf("first question: %+v", session)
	}
	if pressed, typed, _ := fake.recorded(); len(pressed) != 0 || len(typed) != 0 {
		t.Fatalf("listing typed %v or pressed %v", typed, pressed)
	}
	firstAnswer, err := herdr.answer(context.Background(), &HerdrArguments{
		PaneID: paneId, QuestionFingerprint: session.Question.QuestionFingerprint, OptionNumbers: []int{2},
	})
	if err != nil || !firstAnswer.IsAnswerAccepted || firstAnswer.HerdrSession.Question == nil ||
		firstAnswer.HerdrSession.Question.QuestionText != "What should the shelf-label say?" {
		t.Fatalf("first answer: %+v, error %v", firstAnswer, err)
	}
	secondAnswer, err := herdr.answer(context.Background(), &HerdrArguments{
		PaneID: paneId, QuestionFingerprint: firstAnswer.HerdrSession.Question.QuestionFingerprint, FreeText: "Fruit basket",
	})
	if err != nil || !secondAnswer.IsAnswerAccepted || secondAnswer.HerdrSession.Question != nil {
		t.Fatalf("second answer: %+v, error %v", secondAnswer, err)
	}
	pressed, typed, prompted := fake.recorded()
	if !slices.Equal(pressed, []string{"shift+left", "down", "enter", "enter"}) ||
		!slices.Equal(typed, []string{"Fruit basket"}) || len(prompted) != 0 {
		t.Fatalf("pressed %v, typed %v, prompted %v", pressed, typed, prompted)
	}
	turns, err := readTurnsForTest(t, herdr, paneId)
	if err != nil || len(turns.Turns) != 1 || turns.Turns[0].TurnText != "Banana" || turns.Turns[0].HerdrTurnRole != HerdrTurnRolePerson {
		t.Fatalf("read after answering: %+v, error %v", turns, err)
	}
}

func TestCodexQueuedAnswerStopsWhenAnotherQuestionOpens(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	paneId := "w1:p1"
	fake.setAgent(paneId, CodingAgentKindCodex, "idle", "session-example", codexCollapsedQuestions)
	writeCodexHistory(t, home, "session-example", codexQueuedQuestionHistory)
	fake.afterKeys = func(paneId string, keys []string) {
		if slices.Equal(keys, []string{"shift+left"}) {
			fake.screens[paneId] = strings.Replace(codexFirstQuestion, "Which fruit should we pick?", "Which color should we pick?", 1)
		}
	}
	herdr := NewHerdr(home)
	question := listForTest(t, herdr)[0].Question
	if question == nil {
		t.Fatal("missing queued question")
	}
	_, err := herdr.answer(context.Background(), &HerdrArguments{
		PaneID: paneId, QuestionFingerprint: question.QuestionFingerprint, OptionNumbers: []int{1},
	})
	pressed, typed, _ := fake.recorded()
	if err == nil || !strings.Contains(err.Error(), "could not be verified") ||
		!slices.Equal(pressed, []string{"shift+left"}) || len(typed) != 0 {
		t.Fatalf("answer returned %v, pressed %v, typed %v", err, pressed, typed)
	}
}

func TestCodexQueuedQuestionWithoutHistoryPreventsSending(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	paneId := "w1:p1"
	fake.setAgent(paneId, CodingAgentKindCodex, "working", "", codexCollapsedQuestions)
	herdr := NewHerdr(home)
	if session := listForTest(t, herdr)[0]; session.HerdrSessionState != HerdrSessionStateAsking || session.Question != nil {
		t.Fatalf("unexpected session: %+v", session)
	}
	_, err := herdr.send(context.Background(), &HerdrArguments{PaneID: paneId, Text: "Another task"})
	_, _, prompted := fake.recorded()
	if err == nil || len(prompted) != 0 {
		t.Fatalf("send returned %v, prompted %v", err, prompted)
	}
}

func TestCodexQueuedFreeTextStopsIfTheEditorClosesAfterPaste(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	paneId := "w1:p1"
	fake.setAgent(paneId, CodingAgentKindCodex, "idle", "session-example", codexSecondQuestion)
	writeCodexHistory(t, home, "session-example", codexQueuedQuestionHistory+codexQueuedAnswer)
	fake.afterText = func(paneId, pastedText string) {
		fake.screens[paneId] = "› " + pastedText
	}
	herdr := NewHerdr(home)
	question := listForTest(t, herdr)[0].Question
	if question == nil {
		t.Fatal("missing queued question")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := herdr.answer(ctx, &HerdrArguments{
		PaneID: paneId, QuestionFingerprint: question.QuestionFingerprint, FreeText: "Fruit basket",
	})
	pressed, typed, _ := fake.recorded()
	if err == nil || len(pressed) != 0 || !slices.Equal(typed, []string{"Fruit basket"}) {
		t.Fatalf("answer returned %v, pressed %v, typed %v", err, pressed, typed)
	}
}

func TestCodexQueuedFreeTextKeepsThePersonsDraft(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	paneId := "w1:p1"
	screen := strings.Replace(codexSecondQuestion, "Type your answer", "A draft answer", 1)
	fake.setAgent(paneId, CodingAgentKindCodex, "idle", "session-example", screen)
	writeCodexHistory(t, home, "session-example", codexQueuedQuestionHistory+codexQueuedAnswer)
	herdr := NewHerdr(home)
	question := listForTest(t, herdr)[0].Question
	if question == nil {
		t.Fatal("missing queued question while editing")
	}
	_, err := herdr.answer(context.Background(), &HerdrArguments{
		PaneID: paneId, QuestionFingerprint: question.QuestionFingerprint, FreeText: "Fruit basket",
	})
	pressed, typed, _ := fake.recorded()
	if err == nil || !strings.Contains(err.Error(), "already has a draft") || len(pressed) != 0 || len(typed) != 0 {
		t.Fatalf("answer returned %v, pressed %v, typed %v", err, pressed, typed)
	}
}
