// Package accounts resolves users, pictures, groups, roles, audit events and delivery credentials.
package accounts

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/photo"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/web"
)

var log = logging.MustGetLogger("apigraph")

// AccountsResolver exports only API operations as methods.
type AccountsResolver struct {
	Database                db.Database
	Config                  config.Store
	Storage                 storage.Storage
	Settings                *api.Settings
	Authenticator           web.Authenticator
	ResolvePrincipal        func(db.Transaction, string, *models.User) (*api.Principal, error)
	RequireDomainPermission func(context.Context, models.Permission, string) (*models.Domain, error)
	IsServiceEnabled        func(models.Service) bool
	PronounArgument         func(string) (models.Pronoun, error)
	TranslateCircleError    func(error) error
	OperatorName            func(context.Context) string
	DescribeCredential      func(*models.Credential) *contracts.Credential
	PhotoStore              func() (*photo.Store, error)
}

// AvatarView serves the picture to callers who can see it.
func AvatarView(resolver *AccountsResolver, response http.ResponseWriter, request *http.Request) {
	resolver.avatarView(response, request)
}
