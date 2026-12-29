package computer

import (
	"strconv"
	"strings"
)

// hasUnsentText says somebody has begun to write a message in the input of a
// coding agent and has not sent it. What the program itself suggests there is
// drawn faint, and so is the shape of the cursor over it drawn inverse; neither
// was typed. A screen with no input that is recognized holds none.
func hasUnsentText(codingAgentKind, coloredScreen string) bool {
	lines := screenLinesOf(coloredScreen)
	for index := len(lines) - 1; index >= 0; index-- {
		shown := strings.TrimSpace(lines[index].shown)
		if codingAgentKind == CodingAgentKindCodex {
			if !strings.HasPrefix(shown, "›") {
				continue
			}
			for _, line := range lines[index:] {
				if strings.TrimSpace(line.shown) == "" {
					return false
				}
				if strings.Trim(line.typed, " \u00a0›") != "" {
					return true
				}
			}
			return false
		}
		// Claude Code's input is between two rules. In its shell mode it
		// begins with "!", and what is typed there is run.
		if index == 0 || !isScreenRule(lines[index-1].shown) || !strings.HasPrefix(shown, "❯") && !strings.HasPrefix(shown, "!") {
			continue
		}
		if strings.HasPrefix(shown, "!") {
			return true
		}
		for _, line := range lines[index:] {
			if isScreenRule(line.shown) {
				return false
			}
			if strings.Trim(line.typed, " \u00a0❯") != "" {
				return true
			}
		}
		return false
	}
	return false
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
