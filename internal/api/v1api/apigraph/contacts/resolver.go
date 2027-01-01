// Package contacts resolves address books, circles, person cards and sharing.
package contacts

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

var log = logging.MustGetLogger("apigraph")

// ContactsResolver exports only API operations as methods. Everything else the parent needs is a function.
type ContactsResolver struct {
	Database                        db.Database
	RequireCircleAdmin              func(context.Context, string) (*models.Circle, *models.CircleMember, error)
	RequireCircleMember             func(context.Context, string) (*models.Circle, *models.CircleMember, error)
	RequireCirclePerson             func(context.Context) (*models.User, error)
	RequireAgentPerson              func(context.Context) (*api.Principal, *models.Agent, error)
	RequireService                  func(models.Service) error
	IsServiceEnabled                func(models.Service) bool
	PhoneNotifier                   func() *agent.PhoneNotifier
	ReadInPhase                     func(context.Context, func(context.Context) error) error
	OperatorName                    func(context.Context) string
	TranslateCircleError            func(error) error
	RequireFinanceReader            func(context.Context) (*api.Principal, error)
	RequireFinanceNotAgent          func(context.Context) error
	DescribeSharedFinanceAccount    func(*models.ReachedFinanceAccount) (*contracts.SharedFinanceAccountView, error)
	FinanceError                    func(error) error
	WithFilesAndPreviews            func(context.Context, string, []*models.Photo, string) error
	WithCoverAddresses              func(...*models.PhotoAlbum)
	RequirePhotosPerson             func(context.Context) (*api.Principal, error)
	ReachLocation                   func(context.Context, *api.Principal, string, models.LocationShareLevel) (*contracts.LocationReach, error)
	DescribeLocation                func(db.Transaction, *contracts.LocationReach) (*contracts.LocationView, error)
	ReadLocationVisits              func(context.Context, contracts.ListLocationVisitsArguments) (*contracts.PlaceVisitPageView, error)
	ReachHealth                     func(context.Context, *api.Principal, string) error
	ReadHealthTypes                 func(context.Context, contracts.ListHealthTypesArguments) ([]*contracts.HealthTypeView, error)
	WatchLocationReach              func(context.Context, []string) (func() error, error)
	SnapshotChatsOf                 func(db.Transaction, ...string) (func(context.Context) error, error)
	PublishCircleChatMembersChanged func(context.Context, string) error
	FirstNonEmpty                   func(...string) string
	SnippetOf                       func(string) string
	RefusedAsUnavailable            func(error) error
}

func ContactPhotoView(resolver *ContactsResolver) http.HandlerFunc { return resolver.contactPhotoView }
func CirclePeopleOf(ctx context.Context, resolver *ContactsResolver, userId string) (map[string]*CircleMember, error) {
	return resolver.circlePeopleOf(ctx, userId)
}
func OwnContact(ctx context.Context, resolver *ContactsResolver, contactId string) (*models.Contact, *models.AddressBook, error) {
	return resolver.ownContact(ctx, contactId)
}
func TellAboutShare(ctx context.Context, resolver *ContactsResolver, sharer *models.User, note models.ShareReceivedNote, granteeUserId, granteeCircleId string) error {
	return resolver.tellAboutShare(ctx, sharer, note, granteeUserId, granteeCircleId)
}

func RequireAddressBookPerson(ctx context.Context, resolver *ContactsResolver) (*api.Principal, error) {
	return resolver.requireAddressBookPerson(ctx)
}

func RequireOwnAddressBook(ctx context.Context, resolver *ContactsResolver, addressBookId string) (*models.AddressBook, error) {
	return resolver.requireOwnAddressBook(ctx, addressBookId)
}
