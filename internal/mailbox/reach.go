package mailbox

import (
	"context"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// IsOutOfAgentReach limits the agent to mailboxes the owner granted it.
func IsOutOfAgentReach(ctx context.Context, userId string, box *models.Mailbox) bool {
	if db.PrincipalFromContext(ctx).ActorKind != models.AuditActorAgent {
		return false
	}
	return box.UserID != userId || box.Agent == nil || !box.Agent.Granted
}
