// Package location resolves positions, places, visits, travel and sharing.
package location

import (
	"context"
	"net/http"
	"sync"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/place"
	"github.com/ziyan/teanode/internal/util/ratelimit"
)

var log = logging.MustGetLogger("apigraph")

// LocationResolver owns the location listener and request limits for one endpoint.
// Exported methods are API operations. Everything else the parent needs is a function.
type LocationResolver struct {
	Database             db.Database
	Config               config.Store
	PhoneNotifier        func() *agent.PhoneNotifier
	TellAboutShare       func(context.Context, *models.User, models.ShareReceivedNote, string, string) error
	ReadInPhase          func(context.Context, func(context.Context) error) error
	IsServiceEnabled     func(models.Service) bool
	WithFilesAndPreviews func(context.Context, string, []*models.Photo, string) error
	OriginOf             func(*http.Request) string
	NewPlaceProvider     func() (place.Provider, error)

	// locations throttles how often an account's zone and language are
	// written; see location.go.
	locations locationTouches

	// locationEvents is the one listener for location events, fanned out to
	// the maps open on this instance (location_events.go); mapLimits is what
	// one account may fetch of the map a minute (location_map.go).
	locationEvents locationEventHub

	// locationLimits are what one account may ask of the place provider and
	// how fast it may make places (location_limits.go).
	locationLimitsOnce  sync.Once
	locationLimitsValue *locationRateLimits

	mapLimitsOnce  sync.Once
	mapLimitsValue *ratelimit.Registry
}
