package graphaccess

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/models"
)

// RequireLocationPerson is the caller, if they may record where they go. The
// console is not a person and is nowhere.
func RequireLocationPerson(ctx context.Context) (*api.Principal, error) {
	principal, err := RequirePermission(ctx, models.PermissionLocationUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotFound
	}
	return principal, nil
}
