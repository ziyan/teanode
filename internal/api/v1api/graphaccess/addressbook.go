package graphaccess

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// AgentGrantedAddressBookIDs is the address books of the person's that the
// caller may read for this: nil for the person themselves, who may read every
// one, and for their agent the books they gave it. A speaker's contact and a
// person's card both keep to it.
func AgentGrantedAddressBookIDs(ctx context.Context, userId string) (map[string]bool, error) {
	if db.PrincipalFromContext(ctx).ActorKind != models.AuditActorAgent {
		return nil, nil
	}
	addressBooks, err := api.ContextTransaction(ctx).ListAddressBooks(userId)
	if err != nil {
		return nil, TranslateError(err)
	}
	grantedAddressBookIds := map[string]bool{}
	for _, addressBook := range addressBooks {
		if addressBook.AgentGranted {
			grantedAddressBookIds[addressBook.ID] = true
		}
	}
	return grantedAddressBookIds, nil
}
