// Package graphaccess checks principals and translates database results for resolvers.
package graphaccess

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/codingteam"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// RequireSignedIn checks that the caller is somebody: an account, or the
// console. Enough for what is about the caller themselves — their tokens,
// their sessions, their passkeys.
func RequireSignedIn(ctx context.Context) (*api.Principal, error) {
	principal := api.ContextPrincipal(ctx)
	if principal == nil {
		return nil, api.ErrNotLoggedIn
	}
	return principal, nil
}

// RequirePermission checks that the caller holds a server or all-domains
// permission.
func RequirePermission(ctx context.Context, permission models.Permission) (*api.Principal, error) {
	principal, err := RequireSignedIn(ctx)
	if err != nil {
		return nil, err
	}
	if !principal.Permissions.Has(permission) {
		return nil, api.ErrNotFound
	}
	return principal, nil
}

// TranslateError turns what the database says into what the API says.
func TranslateError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, db.ErrNotFound):
		return api.ErrNotFound
	case errors.Is(err, agent.ErrFeedRefused), errors.Is(err, codingteam.ErrTeamRefused):
		// What the caller can fix, in the words that say what.
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(err))
	case errors.Is(err, db.ErrAlreadyExists):
		return api.ErrAlreadyExists
	case errors.Is(err, db.ErrInvalidArguments):
		return api.ErrInvalidArguments
	case errors.Is(err, db.ErrLimitReached):
		// A bound on what one person makes, with the words that say which.
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(err))
	case errors.Is(err, db.ErrTooMuchAsked):
		// The caller's to narrow, so the caller is told rather than shown
		// a server that looks broken.
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(err))
	}
	var validation models.ValidationErrors
	if errors.As(err, &validation) {
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(validation))
	}
	return err
}

// RequireShareOwner is the caller, if they may end what they shared. It asks
// for no permission of the kind, so that somebody whose role lost it can still
// take back a share they made while they had it, which the Sharing page keeps
// listing. Each operation that uses it deletes only rows the caller owns.
func RequireShareOwner(ctx context.Context) (*api.Principal, error) {
	principal, err := RequireSignedIn(ctx)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotLoggedIn
	}
	return principal, nil
}

// ArgumentFailure is an error from the database as the API reports it: a
// refusal keeps the words that say what was wrong, which TranslateError, made
// for refusals nobody can fix, drops.
func ArgumentFailure(err error) error {
	if errors.Is(err, db.ErrInvalidArguments) {
		detail := strings.TrimPrefix(errorprefix.ForPerson(err), errorprefix.ForPerson(db.ErrInvalidArguments))
		detail = strings.TrimPrefix(detail, ": ")
		if detail == "" {
			return api.ErrInvalidArguments
		}
		return fmt.Errorf("%w: %s", api.ErrInvalidArguments, detail)
	}
	return TranslateError(err)
}

// PageOf reads the offset and limit a caller asked for, with the default and
// the most a page may be.
func PageOf(offset, limitCount *int, defaultLimit, mostLimit int) (int, int, error) {
	pageOffset, pageLimit := 0, defaultLimit
	if offset != nil {
		if *offset < 0 {
			return 0, 0, fmt.Errorf("%w: the offset cannot be negative", api.ErrInvalidArguments)
		}
		pageOffset = *offset
	}
	if limitCount != nil {
		if *limitCount < 1 {
			return 0, 0, fmt.Errorf("%w: ask for at least one result", api.ErrInvalidArguments)
		}
		pageLimit = min(*limitCount, mostLimit)
	}
	return pageOffset, pageLimit, nil
}

// RequireHealthPerson is the caller, if they may keep Health data. The console
// is not a person and has none.
func RequireHealthPerson(ctx context.Context) (*api.Principal, error) {
	principal, err := RequirePermission(ctx, models.PermissionHealthUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotFound
	}
	return principal, nil
}

// ReportFutureMost is how far ahead of the server's clock a time may be:
// a phone's clock is not exactly this one's, but a day ahead is a bug.
const ReportFutureMost = 24 * time.Hour
