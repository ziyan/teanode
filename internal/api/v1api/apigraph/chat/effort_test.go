package chat

import (
	"errors"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/chat"
)

// The effort of a turn in a chat is checked as AskAgent checks it: a word that
// is not low, medium, high or empty is refused before the message is stored,
// and for the owner's own agent in the turn itself; the turn of another
// person's agent takes no effort at all, so the word is not looked at there.
func TestTheEffortOfATurnInAChatIsChecked(t *testing.T) {
	t.Parallel()
	owner := chat.AgentTurn{AgentTurnKind: chat.AgentTurnOwner}
	member := chat.AgentTurn{AgentTurnKind: chat.AgentTurnMember}
	for effort, isValid := range map[string]bool{"": true, "low": true, "medium": true, "high": true, "extreme": false, "LOW": false, " low": false} {
		got, err := effortOf(owner, contracts.AskAgentArguments{Effort: effort})
		if (err == nil) != isValid || (err == nil && got != effort) || (err != nil && !errors.Is(err, api.ErrInvalidArguments)) {
			t.Errorf("effort %q for the owner's agent: %q, %v", effort, got, err)
		}
		if got, err := effortOf(member, contracts.AskAgentArguments{Effort: effort}); err != nil || got != "" {
			t.Errorf("effort %q for another person's agent: %q, %v", effort, got, err)
		}
	}
}
