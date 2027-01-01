// Package organizer resolves notes, reminders and shopping lists.
package organizer

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mailer"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/place"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

type NoteContent struct {
	HTML string
	Text string
}

// OrganizerResolver exports only API operations as methods. Everything else the parent needs is a function.
type OrganizerResolver struct {
	Database              db.Database
	Storage               storage.Storage
	Mailer                mailer.Mailer
	RequireMailbox        func(context.Context, models.Permission, string) (*models.Mailbox, error)
	RequireCalendarPerson func(context.Context) (*api.Principal, error)
	RequireAgentPerson    func(context.Context) (*api.Principal, *models.Agent, error)
	RequireService        func(models.Service) error
	AgentWorker           func() *agent.Agent
	PhoneNotifier         func() *agent.PhoneNotifier
	ImpersonatorOf        func(*http.Request, *models.User) (*models.User, error)
	ReadInPhase           func(context.Context, func(context.Context) error) error
	TellAboutShare        func(context.Context, *models.User, models.ShareReceivedNote, string, string) error
	SanitizeHTML          func(string) (string, bool)
	RenderNoteContent     func(string, []string, []byte) (*NoteContent, error)
	PositionAsked         func(db.Transaction, string, *float64, *float64, string) (*place.Position, error)
	PlaceProvider         func() (place.Provider, error)
	AllowPlaceLookup      func(string) error
	PlaceProviderFailure  func(error) error

	// shoppingEvents is the one listener for shopping list changes, fanned
	// out to the lists open on this instance.
	shoppingEvents shoppingEventHub

	// watchedStores keeps the branches of stores found near a position, for
	// the phone to watch (shopping_watch.go).
	watchedStores watchedStoreCache
}

func ShoppingPictureView(resolver *OrganizerResolver) http.HandlerFunc {
	return resolver.shoppingPictureView
}
