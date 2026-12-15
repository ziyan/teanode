package agent

import (
	"context"
	"fmt"

	"github.com/ziyan/teanode/internal/agent/tools"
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
		Description: "Hang up the call. Use it when the person says goodbye or that they are done (\"thanks, bye\", \"that's all\"), not when they only thank you mid-conversation. " +
			"Say a short goodbye first, in a few words, then call it; the call ends once your goodbye has been played.",
		Parameters: tools.Object(map[string]any{}),
		Run:        runEndCall,
	}
}

func runEndCall(ctx context.Context, call *Call) (*Result, error) {
	run, isTurn := tools.MustRun(ctx).(*AskRun)
	if !isTurn || !isSpokenSurface(run.settings.Surface) {
		return nil, fmt.Errorf("there is no call to end: this turn was not spoken")
	}
	return &Result{
		Content: "The call ends once what you said has been played. Say nothing more.",
		Note:    "ended the call",
	}, nil
}
