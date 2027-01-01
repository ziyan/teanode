// Package mail resolves messages, their content and open tracking.
package mail

import (
	"context"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// MailResolver exports only API operations as methods. Everything else the parent needs is a function.
type MailResolver struct {
	Database                db.Database
	Storage                 storage.Storage
	DomainsToList           func(context.Context, models.Permission, string) ([]string, error)
	RequireReadableMail     func(context.Context, string) (*models.Mail, error)
	RequireAnyPermission    func(context.Context, models.Permission) (*api.Principal, error)
	RequireDomainPermission func(context.Context, models.Permission, string) (*models.Domain, error)
	DomainStillExists       func(context.Context, string) bool
}
