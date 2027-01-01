// Package photos resolves photo libraries, albums, faces and media.
package photos

import (
	"context"
	"net/http"
	"sync"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/photo"
	"github.com/ziyan/teanode/internal/place"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// PhotoResolver exposes only API operations as methods.
type PhotoResolver struct {
	Database           db.Database
	Config             config.Store
	Storage            storage.Storage
	Settings           *api.Settings
	PhoneNotifier      func() *agent.PhoneNotifier
	TellAboutShare     func(context.Context, *models.User, models.ShareReceivedNote, string, string) error
	AgentWorker        func() *agent.Agent
	CirclePeopleOf     func(context.Context, string) (map[string]*contracts.CircleMember, error)
	OwnContact         func(context.Context, string) (*models.Contact, *models.AddressBook, error)
	ImpersonatorOf     func(*http.Request, *models.User) (*models.User, error)
	AuditPrincipal     func(*http.Request, *models.User, *models.User) db.AuditPrincipal
	InShortTransaction func(context.Context, func(context.Context) error) error
	IsServiceEnabled   func(models.Service) bool
	RequireService     func(models.Service) error
	NewPlaceProvider   func() (place.Provider, error)
	DescribePlace      func(*models.Place) *contracts.PlaceView

	// photoAddresses remembers the street a provider named for a position, so
	// that opening a photo again does not ask it again; see photo_place.go.
	photoAddresses place.RememberedAddresses

	// photoStoreValue is the photo library's store, made by photoStore the
	// first time a photo is touched; nil when the blob store cannot stream.
	photoStoreOnce  sync.Once
	photoStoreValue *photo.Store

	// photoSearchMeanings keeps the words of a photo search read as a vector
	// for a few seconds, so that the listing and the count a page asks for
	// together call the embedding model once.
	photoSearchMeanings photoSearchMeaningCache
}

func Store(resolver *PhotoResolver) (*photo.Store, error) { return resolver.photoStore() }

func RequirePhotosPerson(ctx context.Context, resolver *PhotoResolver) (*api.Principal, error) {
	return resolver.requirePhotosPerson(ctx)
}

func WithFilesAndPreviews(ctx context.Context, resolver *PhotoResolver, userId string, photos []*models.Photo, placeShownOfUserId string) error {
	return resolver.withFilesAndPreviews(ctx, userId, photos, placeShownOfUserId)
}

func PhotoUploadCollectionView(resolver *PhotoResolver) http.HandlerFunc {
	return resolver.photoUploadCollectionView
}

func PhotoUploadView(resolver *PhotoResolver) http.HandlerFunc {
	return resolver.photoUploadView
}

func PhotoPreviewView(resolver *PhotoResolver) http.HandlerFunc {
	return resolver.photoPreviewView
}

func PhotoFileView(resolver *PhotoResolver) http.HandlerFunc {
	return resolver.photoFileView
}

func PhotoFacePictureView(resolver *PhotoResolver) http.HandlerFunc {
	return resolver.photoFacePictureView
}

func PhotoPlaybackPreviewView(resolver *PhotoResolver) http.HandlerFunc {
	return resolver.photoPlaybackPreviewView
}

func PhotoPlaybackFileView(resolver *PhotoResolver) http.HandlerFunc {
	return resolver.photoPlaybackFileView
}
