// Package identity resolves sign-in, credentials, consent and device setup.
package identity

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/ceremony"
	"github.com/ziyan/teanode/internal/util/secretbox"
	"github.com/ziyan/teanode/internal/web"
)

// IdentityResolver exports only API operations as methods.
type IdentityResolver struct {
	Database            db.Database
	Config              config.Store
	Authenticator       web.Authenticator
	Ceremonies          ceremony.Store
	RequireAccount      func(context.Context) (*models.User, error)
	RequireMailbox      func(context.Context, models.Permission, string) (*models.Mailbox, error)
	RequireService      func(models.Service) error
	IsServiceEnabled    func(models.Service) bool
	SetupProfileBox     func() (*secretbox.Box, error)
	SetupProfileOrigin  func(*http.Request, bool) (string, error)
	MailSettings        func(context.Context) (*contracts.MailProgramSettings, error)
	CreateAppPassword   func(context.Context, contracts.CreateMailboxAppPasswordArguments) (*contracts.CreatedAppPassword, error)
	RemoteAddress       func(*http.Request) string
	OriginOf            func(*http.Request) string
	ResolvePrincipal    func(db.Transaction, string, *models.User) (*api.Principal, error)
	FindAccountByID     func(string) *models.User
	AvatarURL           func(*models.User) *string
	ServiceCapabilities func() *contracts.ServiceCapabilities
}

func (self *IdentityResolver) requireSignedIn(ctx context.Context) (*api.Principal, error) {
	return graphaccess.RequireSignedIn(ctx)
}

func ImpersonatorOf(resolver *IdentityResolver, request *http.Request, user *models.User) (*models.User, error) {
	return resolver.impersonatorOf(request, user)
}

var log = logging.MustGetLogger("apigraph")
