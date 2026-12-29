package computer

import (
	"strconv"
	"strings"
	"time"
)

// unsentTextKept is how long words that do not change are taken for a message
// somebody is writing. A program that draws its own suggestion like typed words
// would otherwise hold back every line for good.
const unsentTextKept = 10 * time.Minute

// unsentText is a message somebody has begun to write in the input of a coding
// agent and has not sent, or "". What the program itself suggests there is drawn
// faint, and so is the shape of the cursor over it drawn inverse; neither was
// typed. isPrompt says the words stand in Claude Code's input between its two
// rules, and not in its shell mode or in a menu, where a key is an answer.
func unsentText(codingAgentKind, coloredScreen string) (text string, isPrompt bool) {
	lines := screenLinesOf(coloredScreen)
	for index := len(lines) - 1; index >= 0; index-- {
		shown := strings.TrimSpace(lines[index].shown)
		isShell := strings.HasPrefix(shown, "!")
		if codingAgentKind == CodingAgentKindCodex {
			if !strings.HasPrefix(shown, "›") {
				continue
			}
		} else if index == 0 || !isScreenRule(lines[index-1].shown) || (!isShell && !strings.HasPrefix(shown, "❯")) {
			continue
		}
		var typed []string
		for _, line := range lines[index:] {
			if isScreenRule(line.shown) || (codingAgentKind == CodingAgentKindCodex && strings.TrimSpace(line.shown) == "") {
				break
			}
			if words := strings.Trim(line.typed, " \u00a0›❯"); words != "" {
				typed = append(typed, words)
			}
		}
		return strings.Join(typed, "\n"), codingAgentKind != CodingAgentKindCodex && !isShell
	}
	return "", false
}

// unsentWords are words found in a pane's input, and since when.
type unsentWords struct {
	text    string
	foundAt time.Time
}

// isBeingWrittenIn says a line typed now would send along what somebody is
// writing in the pane, or answer a menu.
func (self *Herdr) isBeingWrittenIn(paneId, codingAgentKind, coloredScreen string, now time.Time) bool {
	text, isPrompt := unsentText(codingAgentKind, coloredScreen)
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if text == "" {
		delete(self.unsent, paneId)
		return false
	}
	found, isFound := self.unsent[paneId]
	if !isFound || found.text != text {
		found = unsentWords{text: text, foundAt: now}
		self.unsent[paneId] = found
	}
	return !isPrompt || now.Sub(found.foundAt) < unsentTextKept
}

func isScreenRule(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "────")
}

// screenLine is a line of a terminal as it shows, and what of it is drawn
// neither faint nor inverse.
type screenLine struct{ shown, typed string }

func screenLinesOf(coloredScreen string) []screenLine {
	var lines []screenLine
	isFaint, isInverse := false, false
	for _, text := range strings.Split(strings.ReplaceAll(coloredScreen, "\r", ""), "\n") {
		var shown, typed strings.Builder
		for text != "" {
			if code := terminalCode.FindString(text); code != "" && strings.HasPrefix(text, code) {
				isFaint, isInverse = attributesAfter(code, isFaint, isInverse)
				text = text[len(code):]
				continue
			}
			end := strings.IndexByte(text[1:], '\x1b') + 1
			if end == 0 {
				end = len(text)
			}
			shown.WriteString(text[:end])
			if !isFaint && !isInverse {
				typed.WriteString(text[:end])
			}
			text = text[end:]
		}
		lines = append(lines, screenLine{shown: shown.String(), typed: typed.String()})
	}
	return lines
}

// attributesAfter reads one escape code. Only those that end in "m" select how
// text is drawn; the numbers after 38 and 48 are a color's own.
func attributesAfter(code string, isFaint, isInverse bool) (bool, bool) {
	if !strings.HasPrefix(code, "\x1b[") || !strings.HasSuffix(code, "m") {
		return isFaint, isInverse
	}
	numbers := strings.Split(strings.TrimSuffix(strings.TrimPrefix(code, "\x1b["), "m"), ";")
	for index := 0; index < len(numbers); index++ {
		number, _ := strconv.Atoi(numbers[index])
		switch number {
		case 0:
			isFaint, isInverse = false, false
		case 2:
			isFaint = true
		case 7:
			isInverse = true
		case 22:
			isFaint = false
		case 27:
			isInverse = false
		case 38, 48, 58:
			if index+1 < len(numbers) && numbers[index+1] == "5" {
				index += 2
			} else {
				index += 4
			}
		}
	}
	return isFaint, isInverse
}
