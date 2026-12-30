package agent

import (
	"context"
	"strings"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Ending a call: on a call the person says goodbye, and a person on the
// other end of a phone says it back and hangs up. The model knows when the
// person is done better than a rule on their words ("bye the way"), so it
// is a tool, offered only on a spoken turn. The call is ended by the
// client, which sees the call among the turn's events and hangs up once
// what is being said has been played.

const endCallToolName = "end_call"

func (self *Agent) endCallTool() *Tool {
	return &Tool{
		Name:   endCallToolName,
		Family: FamilyGeneral,
		Risk:   tools.RiskRead,
		Description: "Hang up the call. Use it only when the person's last words say goodbye or that they are done (\"thanks, bye\", \"that's all\"), not when they only thank you mid-conversation, " +
			"and never because you answered their question or finished what they asked: a person on a call says when they are done. " +
			"Say a short goodbye first, in a few words, then call it; the call ends once your goodbye has been played, and your turn ends with it.",
		Parameters: tools.Object(map[string]any{}),
		Run:        runEndCall,
	}
}

func runEndCall(ctx context.Context, call *Call) (*Result, error) {
	run, isTurn := tools.MustRun(ctx).(*AskRun)
	if !isTurn || !isSpokenSurface(run.settings.Surface) {
		return nil, errorprefix.Errorf("agent: there is no call to end: this turn was not spoken")
	}
	// Words that end in a question are never a goodbye: a model that
	// answered one and hung up left the person talking to nobody.
	if isQuestion(run.settings.Message) {
		return nil, errorprefix.Errorf("agent: they asked a question and have not said goodbye: answer it and stay on the call")
	}
	return &Result{
		Content: "The call ends once what you said has been played. Say nothing more.",
		Note:    "ended the call",
	}, nil
}

// isQuestion says the person's words end in a question mark, in any of the
// scripts the app speaks.
func isQuestion(message string) bool {
	trimmed := strings.TrimSpace(message)
	return strings.HasSuffix(trimmed, "?") || strings.HasSuffix(trimmed, "？")
}
