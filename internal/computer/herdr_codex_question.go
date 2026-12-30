package computer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type codexQueuedQuestion struct {
	Title   string   `json:"title"`
	Options []string `json:"options"`
}

func (self codexQueuedQuestion) herdrQuestion(messageId string, questionIndex int) *HerdrQuestion {
	if messageId == "" || strings.TrimSpace(self.Title) == "" {
		return nil
	}
	// Codex identifies each question by its source message and original index.
	questionId, _ := json.Marshal([]any{"request_user_input_async", messageId, questionIndex})
	question := &HerdrQuestion{
		HerdrQuestionKind: HerdrQuestionKindQuestion, QuestionText: self.Title,
		codexQueuedQuestionId: string(questionId),
	}
	for _, option := range self.Options[:min(len(self.Options), 32)] {
		if len(option) > 512 {
			continue
		}
		question.Options = append(question.Options, HerdrQuestionOption{
			OptionNumber: len(question.Options) + 1, OptionLabel: option, HerdrOptionKind: HerdrOptionKindChoice,
		})
	}
	question.Options = append(question.Options, HerdrQuestionOption{
		OptionNumber: len(question.Options) + 1, OptionLabel: "Type something", HerdrOptionKind: HerdrOptionKindFreeText,
	})
	question.QuestionFingerprint = questionFingerprint(question) + ":" + question.codexQueuedQuestionId
	return question
}

type codexQuestionReply struct {
	QuestionItemID string `json:"questionItemId"`
	Answer         string `json:"answer"`
}

func codexQuestionReplies(text string) []codexQuestionReply {
	const opening = "<send_user_message_question_reply>"
	const closing = "</send_user_message_question_reply>"
	if strings.HasPrefix(text, "# Context from my IDE setup:\n") {
		if index := strings.LastIndex(text, "\n## My request for Codex:\n"); index >= 0 {
			text = text[index+len("\n## My request for Codex:\n"):]
		}
	}
	body, hasOpening := strings.CutPrefix(strings.TrimSpace(text), opening)
	body, hasClosing := strings.CutSuffix(body, closing)
	if !hasOpening || !hasClosing {
		return nil
	}
	var replies []codexQuestionReply
	if json.Unmarshal([]byte(body), &replies) == nil {
		return replies
	}
	var reply codexQuestionReply
	if json.Unmarshal([]byte(body), &reply) == nil && reply.QuestionItemID != "" {
		return []codexQuestionReply{reply}
	}
	return nil
}

func (self *codexLifecycle) removeQueuedQuestion(questionId string) {
	self.queuedQuestions = slices.DeleteFunc(self.queuedQuestions, func(question *HerdrQuestion) bool {
		if question.codexQueuedQuestionId == questionId {
			return true
		}
		// Early desktop clients identified the entire source message.
		var identity []json.RawMessage
		var messageId string
		return json.Unmarshal([]byte(question.codexQueuedQuestionId), &identity) == nil && len(identity) == 3 &&
			json.Unmarshal(identity[1], &messageId) == nil && messageId == questionId
	})
}

var (
	codexQuestionSummary      = regexp.MustCompile(`^\? (\d+) questions?(?: · \d+s)?$`)
	codexQuestionProgress     = regexp.MustCompile(`^\d+ of \d+$`)
	codexSelectedOptionPrefix = regexp.MustCompile(`^\s*›\s*\d+\.\s*`)
	// A code span is matched first, so that a link written inside one is kept.
	codexMarkdownLink = regexp.MustCompile("`[^`]*`" +
		`|\[((?:[^\[\]\\]|\\.)*)\]\(\s*(?:<([^<>]*)>|([^\s()<>]*(?:\([^\s()]*\)[^\s()<>]*)*))(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)` +
		`|<(https?://[^\s<>]+)>`)
	codexLineSuffix = regexp.MustCompile(`#L(\d+)(?:C(\d+))?(?:-L(\d+)(?:C(\d+))?)?$`)
)

type codexQuestionEditor struct {
	lines         []string
	questionCount int
	openKey       string
	isExpanded    bool
}

func codexQuestionEditorOnScreen(screen string) codexQuestionEditor {
	lines := strings.Split(strings.TrimRight(screen, "\r\n "), "\n")
	// The footer belongs to the editor only when it is still at the bottom.
	// Read it before the collapsed indicator, which can also be in scrollback.
	for index := len(lines) - 1; index >= max(0, len(lines)-5); index-- {
		footer := strings.Join(strings.Fields(strings.Join(lines[index:], " ")), " ")
		if strings.HasPrefix(footer, "enter submit") &&
			(strings.Contains(footer, " main prompt") || strings.Contains(footer, " prev question") || strings.Contains(footer, " skip")) {
			return codexQuestionEditor{lines: lines[:index], isExpanded: true}
		}
	}
	for index := len(lines) - 2; index >= max(0, len(lines)-14); index-- {
		summary := codexQuestionSummary.FindStringSubmatch(strings.TrimSpace(lines[index]))
		if summary == nil {
			continue
		}
		questionCount, _ := strconv.Atoi(summary[1])
		var openKey string
		switch strings.ToLower(strings.TrimSpace(lines[index+1])) {
		case "⇧← to answer", "shift+← to answer", "shift+left to answer":
			openKey = "shift+left"
		case "⌥↑ to answer", "alt+↑ to answer", "alt+up to answer":
			openKey = "alt+up"
		}
		return codexQuestionEditor{questionCount: questionCount, openKey: openKey}
	}
	return codexQuestionEditor{}
}

func (self codexQuestionEditor) question(questions []*HerdrQuestion) *HerdrQuestion {
	if !self.isExpanded {
		// Codex can remove a question from its screen before its reply
		// reaches the history. The counts must agree before using the head.
		if self.openKey != "" && self.questionCount > 0 && self.questionCount == len(questions) {
			first := questions[0]
			title := codexMarkdownText(first.QuestionText)
			if !slices.ContainsFunc(questions[1:], func(question *HerdrQuestion) bool {
				return codexMarkdownText(question.QuestionText) == title
			}) {
				return first
			}
		}
		return nil
	}
	var matched *HerdrQuestion
	for _, question := range questions {
		if self.showsQuestion(question) {
			if matched != nil {
				return nil
			}
			matched = question
		}
	}
	return matched
}

func (self codexQuestionEditor) showsQuestion(question *HerdrQuestion) bool {
	// The text directly above the options or answer field is the
	// question. Compare across line wrapping and Markdown emphasis.
	if !self.isExpanded {
		return false
	}
	lines := self.lines
	if len(question.Options) == 1 {
		lines, _ = self.freeTextField()
	} else {
		// The selected option is always in the editor, possibly after
		// earlier numbered rows. Stop at the first contiguous option group.
		lastOptionIndex := -1
		for index, line := range lines {
			if codexSelectedOptionPrefix.MatchString(line) {
				lastOptionIndex = index
			}
		}
		if lastOptionIndex < 0 {
			return false
		}
		firstOptionIndex := lastOptionIndex
		for index := lastOptionIndex - 1; index >= 0; index-- {
			line := lines[index]
			if strings.TrimSpace(line) == "" {
				break
			}
			if herdrOptionPattern.MatchString(line) {
				firstOptionIndex = index
			}
		}
		lines = lines[:firstOptionIndex]
	}
	remainingTitle := codexMarkdownText(question.QuestionText)
	if remainingTitle == "" {
		return false
	}
	// A terminal row can end inside a word, such as after a hyphen.
	// Only allow a missing space between rows, keeping the text within
	// each row intact so a different question cannot match.
	for index := len(lines) - 1; index >= 0; index-- {
		if codexQuestionProgress.MatchString(strings.TrimSpace(lines[index])) {
			break
		}
		var isMatchingRow bool
		remainingTitle, isMatchingRow = strings.CutSuffix(remainingTitle, codexScreenText(lines[index]))
		if !isMatchingRow {
			return false
		}
		if remainingTitle == "" {
			return true
		}
		remainingTitle = strings.TrimSuffix(remainingTitle, " ")
	}
	return false
}

// The same characters go from the history and from the screen, so one that
// is part of a name (an underscore) does not make the two differ.
var codexScreenFormatting = strings.NewReplacer("*", "", "_", "", "~~", "", "`", "", `\`, "", "\u2013", "-")

func codexScreenText(text string) string {
	return strings.Join(strings.Fields(codexScreenFormatting.Replace(text)), " ")
}

// codexMarkdownText is a question's or an option's Markdown as Codex shows
// it: a web link by its label alone, a link to a file by its label and path.
func codexMarkdownText(markdown string) string {
	var shown strings.Builder
	end := 0
	for _, match := range codexMarkdownLink.FindAllStringSubmatchIndex(markdown, -1) {
		group := func(number int) string {
			if match[2*number] < 0 {
				return ""
			}
			return markdown[match[2*number]:match[2*number+1]]
		}
		shown.WriteString(markdown[end:match[0]])
		end = match[1]
		label, target := group(1), group(2)+group(3)
		isWebLink := strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://")
		switch {
		case group(4) != "":
			shown.WriteString(group(4))
		case target == "":
			shown.WriteString(markdown[match[0]:match[1]])
		case isWebLink && label != "":
			shown.WriteString(label)
		default:
			target = codexFileLinkText(target)
			if label == "" || codexScreenText(label) == codexScreenText(target) {
				shown.WriteString(target)
			} else {
				shown.WriteString(label + " (" + target + ")")
			}
		}
	}
	shown.WriteString(markdown[end:])
	return codexScreenText(shown.String())
}

func codexFileLinkText(target string) string {
	target = strings.TrimPrefix(target, "file://")
	if match := codexLineSuffix.FindStringSubmatch(target); match != nil {
		target = strings.TrimSuffix(target, match[0]) + ":" + match[1]
		for index, separator := range []string{":", "-", ":"} {
			if match[index+2] != "" {
				target += separator + match[index+2]
			}
		}
	}
	if decoded, err := url.PathUnescape(target); err == nil {
		return decoded
	}
	return target
}

// freeTextField splits the title from the free-text editor, which puts a
// blank line above the input even after the person has begun typing.
func (self codexQuestionEditor) freeTextField() ([]string, string) {
	end := len(self.lines)
	for end > 0 && strings.TrimSpace(self.lines[end-1]) == "" {
		end--
	}
	start := end
	for start > 0 && strings.TrimSpace(self.lines[start-1]) != "" {
		start--
	}
	if start == 0 {
		return nil, ""
	}
	return self.lines[:start-1], strings.Join(strings.Fields(strings.Join(self.lines[start:end], " ")), " ")
}

func (self codexQuestionEditor) selectedOption() (int, string) {
	for index := len(self.lines) - 1; index >= 0; index-- {
		if match := herdrOptionPattern.FindStringSubmatch(self.lines[index]); match != nil && match[2] == "›" {
			number, _ := strconv.Atoi(match[4])
			labelLines := []string{match[6]}
			for _, line := range self.lines[index+1:] {
				if strings.TrimSpace(line) == "" || !isContinuation(line, optionLabelColumn(match)) || herdrOptionPattern.MatchString(line) {
					break
				}
				labelLines = append(labelLines, line)
			}
			return number, strings.Join(strings.Fields(strings.Join(labelLines, " ")), " ")
		}
	}
	return 0, ""
}

func (self *Herdr) answerCodexQueuedQuestion(ctx context.Context, paneId string, question *HerdrQuestion, optionNumbers []int, freeText string) (string, error) {
	freeText = strings.TrimSpace(freeText)
	if len(optionNumbers) == 0 && freeText != "" {
		optionNumbers = []int{len(question.Options)}
	}
	if len(optionNumbers) != 1 || optionNumbers[0] < 1 || optionNumbers[0] > len(question.Options) {
		return "", errors.New("computer: choose one option from the queued question")
	}
	option := question.Options[optionNumbers[0]-1]
	isFreeText := option.HerdrOptionKind == HerdrOptionKindFreeText
	if isFreeText && freeText == "" {
		return "", errors.New("computer: the selected option takes text")
	}
	readEditor := func() (codexQuestionEditor, error) {
		screen, err := self.client.readAgent(ctx, paneId, "visible", 0)
		return codexQuestionEditorOnScreen(screen), err
	}
	editor, err := readEditor()
	if err != nil {
		return "", err
	}
	if editor.openKey != "" {
		if err := self.client.sendKeys(ctx, paneId, []string{editor.openKey}); err != nil {
			return "", err
		}
	}
	// Give Codex time to redraw after navigation. The editor title and,
	// for choices, the selected label must be visible before submitting.
	waitForEditor := func(optionNumber int, pastedText string) (codexQuestionEditor, error) {
		deadline := time.Now().Add(herdrAnswerSettle)
		for {
			editor, err := readEditor()
			if err != nil {
				return editor, err
			}
			selected, selectedText := editor.selectedOption()
			if len(question.Options) == 1 {
				_, selectedText = editor.freeTextField()
			}
			if editor.showsQuestion(question) && (optionNumber == 0 || selected == optionNumber) &&
				(pastedText == "" || selectedText == pastedText) {
				return editor, nil
			}
			if time.Now().After(deadline) {
				return editor, errors.New("computer: the queued question editor could not be verified on screen")
			}
			select {
			case <-ctx.Done():
				return editor, ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	editor, err = waitForEditor(0, "")
	if err != nil {
		return "", err
	}
	if len(question.Options) > 1 {
		selected, _ := editor.selectedOption()
		if selected == 0 || selected > len(question.Options) {
			return "", errors.New("computer: the queued question has no visible selected option")
		}
		if selected != option.OptionNumber {
			key, distance := "down", option.OptionNumber-selected
			if distance < 0 {
				key, distance = "up", -distance
			}
			keys := make([]string, distance)
			for index := range keys {
				keys[index] = key
			}
			if err := self.client.sendKeys(ctx, paneId, keys); err != nil {
				return "", err
			}
			editor, err = waitForEditor(option.OptionNumber, "")
			if err != nil {
				return "", err
			}
		}
		_, selectedLabel := editor.selectedOption()
		if (!isFreeText && codexScreenText(selectedLabel) != codexMarkdownText(option.OptionLabel)) ||
			(isFreeText && selectedLabel != "Other" && selectedLabel != "Other (write an answer)") {
			return "", errors.New("computer: the selected option changed or has a draft on screen")
		}
	}
	answeredWith := fmt.Sprintf("%d. %s", option.OptionNumber, option.OptionLabel)
	if isFreeText {
		if len(question.Options) == 1 {
			if _, draft := editor.freeTextField(); draft != "Type your answer" {
				return "", errors.New("computer: the queued question already has a draft on screen")
			}
		}
		if err := self.client.sendText(ctx, paneId, freeText); err != nil {
			return "", err
		}
		// A different client can dismiss the editor while the paste is
		// being handled. Make sure Enter still goes to this answer.
		visibleOptionNumber := 0
		if len(question.Options) > 1 {
			visibleOptionNumber = option.OptionNumber
		}
		if _, err := waitForEditor(visibleOptionNumber, strings.Join(strings.Fields(freeText), " ")); err != nil {
			return "", err
		}
		answeredWith = strconv.Quote(freeText)
	}
	if err := self.client.sendKeys(ctx, paneId, []string{"enter"}); err != nil {
		return "", err
	}
	return answeredWith, nil
}
