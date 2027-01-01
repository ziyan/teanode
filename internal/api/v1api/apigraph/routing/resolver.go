// Package routing resolves domains, aliases, sending, deliveries, reports, spam training and templates.
package routing

import (
	"context"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/dns"
	"github.com/ziyan/teanode/internal/mailer"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/aggregate"
	"github.com/ziyan/teanode/internal/util/geoip"
)

var log = logging.MustGetLogger("apigraph")

// RoutingResolver exports only API operations as methods.
type RoutingResolver struct {
	Database                db.Database
	Config                  config.Store
	Storage                 storage.Storage
	Locator                 geoip.Locator
	Verifier                dns.Verifier
	Mailer                  mailer.Mailer
	MailColumns             aggregate.Columns
	RequireDomainPermission func(context.Context, models.Permission, string) (*models.Domain, error)
	RequireAnyPermission    func(context.Context, models.Permission) (*api.Principal, error)
	RequireManagement       func(context.Context) (*api.Principal, error)
	DomainsToList           func(context.Context, models.Permission, string) ([]string, error)
	OperatorName            func(context.Context) string
	ParseAddresses          func([]string) ([]string, error)
}
