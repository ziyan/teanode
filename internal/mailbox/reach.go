package mailbox

import (
	"context"

	"github.com/ziyan/teanode/internal/access"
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

// CanReadMail applies mailbox grants to owner access, leaving domain audit access independent.
func CanReadMail(ctx context.Context, tx db.Transaction, user *models.User, permissions *models.EffectivePermissions, mail *models.Mail) (bool, error) {
	return access.CanReadMail(tx, user, permissions, mail, func(box *models.Mailbox) bool {
		return user == nil || IsOutOfAgentReach(ctx, user.ID, box)
	})
}
