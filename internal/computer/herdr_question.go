package computer

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
)

// Questions a coding agent waits on, recognized from its screen.
//
// Claude Code and Codex both stop and draw a form when they need the
// person: a question with numbered options, a command to approve, a plan
// to accept. Herdr's own state misses some of them (a Claude Code
// question form is reported idle), so the screen is read here instead,
// and the screen is also where the answer is pressed, so it is what has to
// match.
//
// A form is the last block of numbered options on the screen, with the
// cursor on one of them and the form's own footer below: a list of numbers
// the agent merely printed has neither, and a form scrolled away is not
// the last block.

// The kinds of question.
const (
	HerdrQuestionKindQuestion     = "question"
	HerdrQuestionKindToolApproval = "toolApproval"
	HerdrQuestionKindPlanApproval = "planApproval"
)

// The kinds of option: one to choose, one that takes typed text, and
// Claude Code's way out of the form into a conversation about it.
const (
	HerdrOptionKindChoice   = "choice"
	HerdrOptionKindFreeText = "freeText"
	HerdrOptionKindChat     = "chat"
)

// The coding agents, as herdr names them.
const (
	CodingAgentKindClaude      = "claude"
	CodingAgentKindCodex       = "codex"
	CodingAgentKindAntigravity = "agy"
	CodingAgentKindGrok        = "grok"
)

// CodingAgentKinds are the coding agents TeaNode opens, in the order they are
// offered.
var CodingAgentKinds = []string{CodingAgentKindClaude, CodingAgentKindCodex, CodingAgentKindAntigravity, CodingAgentKindGrok}

// CodingAgentName is what a coding agent is called to the person. One TeaNode
// does not know keeps the name herdr has for it.
func CodingAgentName(codingAgentKind string) string {
	switch codingAgentKind {
	case CodingAgentKindClaude:
		return "Claude Code"
	case CodingAgentKindCodex:
		return "Codex"
	case CodingAgentKindAntigravity:
		return "Antigravity"
	case CodingAgentKindGrok:
		return "Grok"
	}
	return codingAgentKind
}

// HerdrQuestion is a question a coding agent waits on.
type HerdrQuestion struct {
	// QuestionFingerprint names this question as it stands: an answer
	// carrying another is refused, so a late answer from far away never
	// presses keys into whatever came after it.
	QuestionFingerprint string                `json:"questionFingerprint"`
	HerdrQuestionKind   string                `json:"herdrQuestionKind"`
	QuestionText        string                `json:"questionText"`
	IsMultipleChoice    bool                  `json:"isMultipleChoice"`
	Options             []HerdrQuestionOption `json:"options"`
	// IsFromTranscript says the question was read from the history file,
	// not from a form on the screen, and is answered by typing.
	IsFromTranscript bool `json:"isFromTranscript,omitempty"`
	// IsNumberless says the form's options have no numbers on screen: they
	// are numbered here, top down, and chosen with the arrows from the one
	// CursorOptionNumber names, which is the option the cursor is on in
	// any form.
	IsNumberless       bool `json:"isNumberless,omitempty"`
	CursorOptionNumber int  `json:"cursorOptionNumber,omitempty"`

	isGrokTrust           bool
	codexQueuedQuestionId string
}

// HerdrQuestionOption is one option of a question, numbered as the form
// numbers it.
type HerdrQuestionOption struct {
	OptionNumber      int    `json:"optionNumber"`
	OptionLabel       string `json:"optionLabel"`
	OptionDescription string `json:"optionDescription,omitempty"`
	HerdrOptionKind   string `json:"herdrOptionKind"`
}

var (
	// An option line: the cursor perhaps, a number, a tick box perhaps,
	// and the label.
	herdrOptionPattern = regexp.MustCompile(`^(\s*)([❯›>]?)(\s*)(\d{1,2})\.\s+(\[[ x✔✓]\]\s*)?(.*)$`)
	// A rule drawn across the screen: Claude Code draws one above its
	// forms, with a session's name in it sometimes.
	herdrRulePattern = regexp.MustCompile(`^\s*[─━]{8,}`)
	// A time on a clock that runs while the form waits, such as the
	// seconds left before Claude Code denies a request on its own.
	herdrClockPattern = regexp.MustCompile(`\b\d{1,2}:\d{2}(:\d{2})?\b`)
)

// isCountdownLine says a line under a form only counts down to what the
// coding agent does by itself if nobody answers: it is not part of the
// question, and it changes every second.
func isCountdownLine(trimmed string) bool {
	return strings.Contains(trimmed, "will automatically") && herdrClockPattern.MatchString(trimmed)
}

// herdrFormFooters are what a form says below its options, one of which
// every form has. Matched with the screen's line breaks taken out, since a
// narrow pane breaks the footer across lines.
var herdrFormFooters = []string{
	"Esc to cancel",
	"Enter to select",
	"Enter to confirm",
	"esc to cancel",
	"enter to confirm",
	"enter continue",
	"ctrl+g to edit",
	"Would you like to proceed?",
	"Ready to submit your answers?",
}

// recognizeQuestion finds the form a coding agent waits on at the bottom of
// its screen: one with numbered options, or one whose options have no
// numbers, such as Claude Code's question whether to trust a folder.
func recognizeQuestion(codingAgentKind, screenText string) *HerdrQuestion {
	lines := strings.Split(strings.ReplaceAll(screenText, "\r", ""), "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if codingAgentKind == CodingAgentKindGrok {
		for _, line := range lines[max(0, len(lines)-6):] {
			if strings.HasPrefix(strings.TrimSpace(line), "│ ❯") {
				return nil
			}
		}
		if question := grokTrustQuestion(lines); question != nil {
			return question
		}
		// Grok's final always-approve row has no number key.
		for index := len(lines) - 1; index >= max(0, len(lines)-5); index-- {
			if strings.Contains(lines[index], "always-approve mode") && strings.Contains(strings.Join(lines[max(0, index-8):index], " "), "No, reject") {
				return recognizeNumbered(lines[:index], true)
			}
		}
	}
	if question := recognizeNumbered(lines, false); question != nil {
		return question
	}
	return recognizeNumberless(lines)
}

// herdrCursorPattern is an option line of a form without numbers: the
// cursor or the cursor's room, then the label.
var herdrCursorPattern = regexp.MustCompile(`^(\s*)([❯›>]?)(\s+)(\S.*)$`)

// recognizeNumberless finds a form whose options have no numbers: a block
// of lines one of which carries the cursor, right above the form's footer.
// Its options are numbered here, top down, and answered with the arrows.
func recognizeNumberless(lines []string) *HerdrQuestion {
	footer := -1
	for index := len(lines) - 1; index >= max(len(lines)-3, 0); index-- {
		if hasNumberlessFooter(lines[index]) {
			footer = index
			break
		}
	}
	if footer < 0 {
		return nil
	}
	last := footer - 1
	for last >= 0 && strings.TrimSpace(lines[last]) == "" {
		last--
	}
	// The label column is where the cursor's line puts its label. A line
	// indented deeper than it, under an option, is that option's label
	// wrapped by a narrow pane.
	labelColumn, cursorIndex := -1, -1
	for index := last; index >= max(last-8, 0); index-- {
		match := herdrCursorPattern.FindStringSubmatch(lines[index])
		if match == nil || strings.TrimSpace(lines[index]) == "" {
			break
		}
		if match[2] != "" {
			labelColumn, cursorIndex = len([]rune(match[1]+match[2]+match[3])), index
			break
		}
	}
	if cursorIndex < 0 {
		return nil
	}
	first := -1
	for index := last; index >= 0; index-- {
		match := herdrCursorPattern.FindStringSubmatch(lines[index])
		if match == nil || strings.TrimSpace(lines[index]) == "" {
			break
		}
		column := len([]rune(match[1] + match[2] + match[3]))
		if column < labelColumn {
			break
		}
		if column > labelColumn {
			continue
		}
		if match[2] != "" && index != cursorIndex {
			return nil
		}
		first = index
	}
	if first < 0 || last-first < 1 || last-first > 8 {
		return nil
	}
	question := &HerdrQuestion{HerdrQuestionKind: HerdrQuestionKindQuestion, IsNumberless: true}
	for index := first; index <= last; index++ {
		match := herdrCursorPattern.FindStringSubmatch(lines[index])
		label := strings.TrimSpace(match[4])
		if len([]rune(match[1]+match[2]+match[3])) > labelColumn {
			optionIndex := len(question.Options) - 1
			question.Options[optionIndex].OptionLabel += " " + label
			continue
		}
		question.Options = append(question.Options, HerdrQuestionOption{OptionNumber: len(question.Options) + 1, OptionLabel: label, HerdrOptionKind: HerdrOptionKindChoice})
		if index == cursorIndex {
			question.CursorOptionNumber = len(question.Options)
		}
	}
	if len(question.Options) < 2 {
		return nil
	}
	question.QuestionText = questionTextAbove(lines, first)
	question.QuestionFingerprint = questionFingerprint(question)
	return question
}

// hasNumberlessFooter says a line is the footer of a form without numbers,
// which says how to confirm it, or, under Claude Code's question whether
// to deliver a message another session sent, the key that always delivers
// them: a composer's own line never says either.
func hasNumberlessFooter(line string) bool {
	collapsed := strings.Join(strings.Fields(line), " ")
	return strings.Contains(strings.ToLower(collapsed), "to always deliver") || strings.Contains(collapsed, "Enter to confirm") || strings.Contains(collapsed, "enter to confirm") ||
		strings.Contains(collapsed, "Enter to select") || strings.Contains(collapsed, "enter continue") || strings.Contains(collapsed, "↑/↓ navigate · enter confirm")
}

// recognizeNumbered finds a form whose options are numbered.
func recognizeNumbered(lines []string, hasGrokFooter bool) *HerdrQuestion {
	// The last option line, and the block of options it ends.
	last := -1
	for index := len(lines) - 1; index >= 0; index-- {
		if herdrOptionPattern.MatchString(lines[index]) {
			last = index
			break
		}
	}
	if last < 0 {
		return nil
	}
	// What is below the options is the form's own: its footer, a rule, a
	// last option kept apart. A composer under them means the list was
	// printed and the agent waits for a prompt, not an answer.
	below := strings.Join(lines[last+1:], " ")
	if len(lines)-last > 8 || !hasGrokFooter && !hasFooter(below+" "+strings.Join(lines[max(last-30, 0):last], " ")) {
		return nil
	}
	// Up from the last option to the first: options, the lines indented
	// under them, the rules and blank lines between them, and "Submit"
	// under the options of a form that takes several.
	first := last
	hasCursor := false
	labelColumn := 0
	for index := last; index >= 0; index-- {
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		if match := herdrOptionPattern.FindStringSubmatch(line); match != nil {
			first = index
			labelColumn = optionLabelColumn(match)
			if match[2] != "" {
				hasCursor = true
			}
			continue
		}
		if trimmed == "" || trimmed == "Submit" || herdrRulePattern.MatchString(line) || isContinuation(line, labelColumn) {
			continue
		}
		break
	}
	if !hasCursor {
		return nil
	}
	// Down again, now that the block is known: what is indented under an
	// option is its description on a question form, and the rest of its
	// label on an approval, which has none.
	isQuestionForm := strings.Contains(below, "Enter to select") || strings.Contains(below, "to navigate")
	type parsed struct {
		number      int
		label       []string
		detail      []string
		isTicked    bool
		hasCursor   bool
		labelColumn int
	}
	var options []*parsed
	// The lines after the last option that are indented under it are
	// still its own.
	end := last + 1
	for end < len(lines) && strings.TrimSpace(lines[end]) != "" && isContinuation(lines[end], labelColumn) {
		end++
	}
	for _, line := range lines[first:end] {
		if match := herdrOptionPattern.FindStringSubmatch(line); match != nil {
			number, _ := strconv.Atoi(match[4])
			options = append(options, &parsed{number: number, label: []string{strings.TrimSpace(match[6])},
				isTicked: match[5] != "", hasCursor: match[2] != "", labelColumn: optionLabelColumn(match)})
			continue
		}
		trimmed := strings.TrimSpace(line)
		current := options[len(options)-1]
		// A key hint under an option ("shift+tab to approve with this
		// feedback") says how to press it, not what it is.
		if trimmed == "" || trimmed == "Submit" || herdrRulePattern.MatchString(line) || !isContinuation(line, current.labelColumn) ||
			strings.HasPrefix(trimmed, "shift+tab") {
			continue
		}
		if isQuestionForm {
			current.detail = append(current.detail, trimmed)
		} else {
			current.label = append(current.label, trimmed)
		}
	}
	if len(options) < 2 {
		return nil
	}

	question := &HerdrQuestion{}
	for index, option := range options {
		label := strings.Join(option.label, " ")
		kind := HerdrOptionKindChoice
		// What the person types into the free-text option is shown in its
		// place, a key at a time, so it is known by where it stands: right
		// above "Chat about this". Read by its words, every key typed would
		// make the question another one, told to the phone again.
		isAboveChat := isQuestionForm && index+1 < len(options) &&
			strings.HasPrefix(strings.Join(options[index+1].label, " "), "Chat about this")
		switch {
		case isAboveChat || strings.HasPrefix(label, "Type something"):
			kind = HerdrOptionKindFreeText
			label = "Type something"
		case strings.HasPrefix(label, "Tell Claude what to change"):
			kind = HerdrOptionKindFreeText
		case strings.HasPrefix(label, "Chat about this"):
			kind = HerdrOptionKindChat
		}
		if option.isTicked {
			question.IsMultipleChoice = true
		}
		if option.hasCursor {
			question.CursorOptionNumber = option.number
		}
		question.Options = append(question.Options, HerdrQuestionOption{
			OptionNumber: option.number, OptionLabel: label,
			OptionDescription: strings.Join(option.detail, " "), HerdrOptionKind: kind,
		})
	}
	question.QuestionText = questionTextAbove(lines, first)
	text := question.QuestionText
	switch {
	case hasGrokFooter || strings.Contains(text, "Requesting permission for:"):
		question.HerdrQuestionKind = HerdrQuestionKindToolApproval
	case strings.Contains(text, "Would you like to proceed?") && strings.Contains(text, "plan"):
		question.HerdrQuestionKind = HerdrQuestionKindPlanApproval
		// The plan's last option takes what the person types the same way,
		// shown in its place: it is known by where it stands.
		last := &question.Options[len(question.Options)-1]
		if !strings.HasPrefix(last.OptionLabel, "Yes") {
			last.OptionLabel, last.HerdrOptionKind = "Tell Claude what to change", HerdrOptionKindFreeText
		}
	case strings.Contains(text, "Do you want to") || strings.Contains(text, "Would you like to run") ||
		strings.Contains(text, "Would you like to make") || strings.Contains(text, "Would you like to allow"):
		question.HerdrQuestionKind = HerdrQuestionKindToolApproval
	default:
		question.HerdrQuestionKind = HerdrQuestionKindQuestion
	}
	question.QuestionFingerprint = questionFingerprint(question)
	return question
}

// hasFooter says the text holds a form's footer.
func hasFooter(text string) bool {
	collapsed := strings.Join(strings.Fields(text), " ")
	for _, footer := range herdrFormFooters {
		if strings.Contains(collapsed, footer) {
			return true
		}
	}
	return false
}

// optionLabelColumn is the column an option's label starts at.
func optionLabelColumn(match []string) int {
	return len([]rune(match[1] + match[2] + match[3] + match[4] + ". " + match[5]))
}

// isContinuation says a line is indented under an option, to its label's
// column or further.
func isContinuation(line string, labelColumn int) bool {
	indent := len([]rune(line)) - len([]rune(strings.TrimLeft(line, " ")))
	return indent >= labelColumn-1 && labelColumn > 2
}

// questionTextAbove is what a form says above its first option: back to
// the rule Claude Code draws over its forms, or to where Codex starts its
// question, without the rules, the tab bar and the form's header. A plan
// to approve is kept whole, since it is what is being approved.
func questionTextAbove(lines []string, first int) string {
	start := max(first-14, 0)
	for index := first - 1; index >= max(first-40, 0); index-- {
		trimmed := strings.TrimSpace(lines[index])
		if !strings.HasPrefix(lines[index], " ") && herdrRulePattern.MatchString(lines[index]) {
			start = index + 1
			break
		}
		if strings.HasPrefix(trimmed, "Would you like to") || strings.HasPrefix(trimmed, "Do you want to") {
			start = index
		}
	}
	// A plan sits above a second rule, under "Ready to code?".
	for index := start - 1; index >= max(start-60, 0); index-- {
		if strings.TrimSpace(lines[index]) == "Ready to code?" {
			start = index + 1
			break
		}
	}
	var said []string
	for _, line := range lines[start:first] {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "│"))
		switch {
		case trimmed == "", herdrRulePattern.MatchString(line), strings.HasPrefix(trimmed, "╌"),
			strings.HasPrefix(trimmed, "←"), strings.HasPrefix(trimmed, "☐"), strings.HasPrefix(trimmed, "☒"),
			strings.HasPrefix(trimmed, "Tip:"), strings.HasPrefix(trimmed, "— choose"), isCountdownLine(trimmed):
			continue
		}
		said = append(said, trimmed)
	}
	return strings.Join(said, "\n")
}

// questionFingerprint names a question by what it asks and offers.
// Every space is left out, since where a pane breaks a line depends on how
// wide it is, and a pane resized must not make the same question another.
// A countdown under the form is not part of the question (see
// isCountdownLine, which questionTextAbove leaves out), so a clock that
// runs on the screen does not make the same question a new one. Any other
// time stays in: two questions that differ only by one are two questions,
// and an answer to one must not be taken for the other.
func questionFingerprint(question *HerdrQuestion) string {
	withoutSpaces := func(text string) string { return strings.Join(strings.Fields(text), "") }
	hash := sha256.New()
	hash.Write([]byte(question.HerdrQuestionKind + "\n" + withoutSpaces(question.QuestionText) + "\n"))
	for _, option := range question.Options {
		hash.Write([]byte(strconv.Itoa(option.OptionNumber) + "." + withoutSpaces(option.OptionLabel) + "\n"))
	}
	return hex.EncodeToString(hash.Sum(nil))[:16]
}
