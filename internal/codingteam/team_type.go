package codingteam

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	"github.com/ziyan/teanode/internal/computer"
)

var terminalSequence = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)?)`)

// typableText is a text without what presses keys instead of typing words, and
// which the program on the computer would refuse each time.
func typableText(text string) string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(terminalSequence.ReplaceAllString(text, ""))
	return strings.TrimSpace(strings.Map(func(character rune) rune {
		if unicode.IsControl(character) && character != '\n' && character != '\t' {
			return -1
		}
		return character
	}, text))
}

// How the lines TeaNode types into a session by itself begin.
const (
	watchOpening  = "TeaNode, as you asked:"
	leadOpening   = "TeaNode, to you as the lead:"
	statusOpening = "TeaNode asks for the person's status card"
)

// IsNotice says whether text is a line TeaNode typed into a session by itself,
// and not work or the person's words.
func IsNotice(text string) bool {
	for _, opening := range []string{watchOpening, leadOpening, statusOpening, handoffRequest} {
		if strings.HasPrefix(text, opening) {
			return true
		}
	}
	return false
}

// typeIntoSession types a text of the team's into a session, and not while
// somebody is writing a message in it. isUncertain says
// that it failed after the text may have been typed: a person then has to look,
// since typing it again could say it twice.
func (self *Team) typeIntoSession(ctx context.Context, agentId, computerName, paneId, text string) (isUncertain bool, err error) {
	return self.sessions.Send(ctx, agentId, computerName, &computer.HerdrArguments{PaneID: paneId, Text: typableText(text), ShouldKeepDraft: true})
}
