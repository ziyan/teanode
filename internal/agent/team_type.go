package agent

import (
	"context"
	"errors"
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

// typeIntoSession types a text of the team's into a session, and not while
// somebody is writing a message in it. isUncertain says
// that it failed after the text may have been typed: a person then has to look,
// since typing it again could say it twice.
func (self *Agent) typeIntoSession(ctx context.Context, agentId, computerName, paneId, text string) (isUncertain bool, err error) {
	if _, err = self.sendHerdrSession(ctx, agentId, computerName, &computer.HerdrArguments{PaneID: paneId, Text: typableText(text), ShouldKeepDraft: true}, nil); err == nil {
		return false, nil
	}
	var unanswered *unansweredError
	return errors.As(err, &unanswered) || strings.Contains(err.Error(), "may not have been typed"), err // error-text-audit: raw text decides whether typing may have happened.
}
