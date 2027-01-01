// Package calendar resolves calendars, events and invitations.
package calendar

import (
	"context"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mailer"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/geoip"
)

var log = logging.MustGetLogger("apigraph")

// CalendarResolver exports only API operations as methods. Everything else the parent needs is a function.
type CalendarResolver struct {
	Database              db.Database
	Locator               geoip.Locator
	Mailer                mailer.Mailer
	RequireCircleAdmin    func(context.Context, string) (*models.Circle, *models.CircleMember, error)
	RequireItems          func(context.Context, models.Permission, []string) ([]*models.MailboxItem, *models.Mailbox, error)
	RequireCalendarPerson func(context.Context) (*api.Principal, error)
	CalendarProposal      func(context.Context, SaveCalendarEventArguments) (*models.MailInsight, error)
	RequireService        func(models.Service) error
	IsServiceEnabled      func(models.Service) bool
	TellAboutShare        func(context.Context, *models.User, models.ShareReceivedNote, string, string) error
}
