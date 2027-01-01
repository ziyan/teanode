// Package mailbox resolves mailboxes, their messages and account settings.
package mailbox

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mailer"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/aggregate"
	"github.com/ziyan/teanode/internal/util/ceremony"
	"github.com/ziyan/teanode/internal/util/geoip"
	"github.com/ziyan/teanode/internal/util/mailparse"
	"github.com/ziyan/teanode/internal/util/secretbox"
)

var log = logging.MustGetLogger("apigraph")

type DraftContent struct {
	HTML        string
	Text        string
	Attachments []*contracts.Attachment
}

// MailboxResolver exports only API operations as methods. Everything else the parent needs is a function.
type MailboxResolver struct {
	TakeSetupProfile    func(context.Context, string) ([]byte, error)
	WriteUploadError    func(http.ResponseWriter, string, error)
	Database            db.Database
	Config              config.Store
	Storage             storage.Storage
	Mailer              mailer.Mailer
	Locator             geoip.Locator
	Ceremonies          ceremony.Store
	RequireMailbox      func(context.Context, models.Permission, string) (*models.Mailbox, error)
	RequireItems        func(context.Context, models.Permission, []string) ([]*models.MailboxItem, *models.Mailbox, error)
	RequireService      func(models.Service) error
	RequireAgentPerson  func(context.Context) (*api.Principal, *models.Agent, error)
	SetupProfileBox     func() (*secretbox.Box, error)
	SetupProfileOrigin  func(*http.Request, bool) (string, error)
	IsServiceEnabled    func(models.Service) bool
	ImpersonatorOf      func(*http.Request, *models.User) (*models.User, error)
	ResolvePrincipal    func(db.Transaction, string, *models.User) (*api.Principal, error)
	AuditPrincipal      func(*http.Request, *models.User, *models.User) db.AuditPrincipal
	OperatorName        func(context.Context) string
	RefuseImpersonation func(context.Context, string) error
	ParseAddresses      func([]string) ([]string, error)
	MailColumns         aggregate.Columns
	RenderDraftContent  func(string, []string, []byte) (*DraftContent, error)
	ErrTooLarge         error
	MultipartOverhead   int64
	ReadUploads         func(*http.Request, uint64) ([]*mailparse.Attachment, error)
	WriteJSON           func(http.ResponseWriter, int, any)
}

func DraftAttachmentsView(resolver *MailboxResolver) http.HandlerFunc {
	return resolver.draftAttachmentsView
}
func SetupProfileView(resolver *MailboxResolver) http.HandlerFunc { return resolver.setupProfileView }
