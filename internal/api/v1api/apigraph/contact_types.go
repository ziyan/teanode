package apigraph

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	chatapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/chat"
	contactapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/contacts"
	healthapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/health"
	locationapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/location"
	passwordapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/passwords"
	photoapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/photos"
	searchapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/search"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeContacts() {
	self.ContactsResolver = &contactapi.ContactsResolver{
		Database: self.database, RequireCircleAdmin: self.requireCircleAdmin, RequireCircleMember: self.requireCircleMember, RequireCirclePerson: self.requireCirclePerson,
		RequireAgentPerson: self.requireAgentPerson, RequireService: self.requireService, IsServiceEnabled: self.isServiceEnabled, PhoneNotifier: self.phoneNotifier,
		ReadInPhase: self.readInPhase, OperatorName: operatorName, TranslateCircleError: translateCircleError,
		RequireFinanceReader: self.requireFinanceReader, RequireFinanceNotAgent: requireFinanceNotAgent, DescribeSharedFinanceAccount: describeSharedFinanceAccount, FinanceError: financeError,
		WithFilesAndPreviews: self.withFilesAndPreviews, WithCoverAddresses: photoapi.WithCoverAddresses,
		RequirePhotosPerson: func(ctx context.Context) (*api.Principal, error) {
			return photoapi.RequirePhotosPerson(ctx, self.PhotoResolver)
		},
		ReachLocation: locationapi.ReachLocation, DescribeLocation: locationapi.DescribeLocation, ReadLocationVisits: self.ListLocationVisits,
		ReachHealth: func(ctx context.Context, principal *api.Principal, userId string) error {
			_, err := healthapi.Reach(ctx, principal, userId)
			return err
		},
		ReadHealthTypes: self.ListHealthTypes,
		WatchLocationReach: func(ctx context.Context, userIds []string) (func() error, error) {
			return locationapi.WatchLocationReach(ctx, self.LocationResolver, userIds)
		},
		SnapshotChatsOf: func(tx db.Transaction, userIds ...string) (func(context.Context) error, error) {
			snapshot, err := chatapi.SnapshotChatsOf(self.ChatResolver, tx, userIds...)
			if err != nil {
				return nil, err
			}
			return func(ctx context.Context) error {
				return chatapi.PublishMembersChangedSince(ctx, self.ChatResolver, snapshot)
			}, nil
		},
		PublishCircleChatMembersChanged: func(ctx context.Context, circleId string) error {
			return chatapi.PublishCircleChatMembersChanged(ctx, self.ChatResolver, circleId)
		},
		FirstNonEmpty: searchapi.FirstNonEmpty, SnippetOf: searchapi.SnippetOf, RefusedAsUnavailable: searchapi.RefusedAsUnavailable,
	}
}
func (self *graph) circlePeopleOf(ctx context.Context, userId string) (map[string]*CircleMember, error) {
	return contactapi.CirclePeopleOf(ctx, self.ContactsResolver, userId)
}
func (self *graph) ownContact(ctx context.Context, contactId string) (*models.Contact, *models.AddressBook, error) {
	return contactapi.OwnContact(ctx, self.ContactsResolver, contactId)
}
func (self *graph) tellAboutShare(ctx context.Context, sharer *models.User, note models.ShareReceivedNote, granteeUserId, granteeCircleId string) error {
	return contactapi.TellAboutShare(ctx, self.ContactsResolver, sharer, note, granteeUserId, granteeCircleId)
}

// translateCircleError turns what a membership change says into what the API
// says. The refusal that keeps a circle's admin gets words of its own; it is
// about a circle the caller is in, so it reveals nothing.
func translateCircleError(err error) error {
	if errors.Is(err, db.ErrCircleNeedsAdmin) {
		return fmt.Errorf("%w: a circle needs an admin; make somebody else an admin first, or delete the circle", api.ErrInvalidArguments)
	}
	if errors.Is(err, db.ErrPasswordsBusy) {
		// Ending the shares of Passwords that only the circle made possible
		// waited for a lock and gave up; the member is still in.
		return passwordapi.PasswordsFailure(err)
	}
	return translateError(err)
}

// requireShareOwner is the caller, if they may end what they shared. It asks
// for no permission of the kind, so that somebody whose role lost it can still
// take back a share they made while they had it, which the Sharing page keeps
// listing. Each operation that uses it deletes only rows the caller owns.
func (self *graph) requireShareOwner(ctx context.Context) (*api.Principal, error) {
	return graphaccess.RequireShareOwner(ctx)
}

type AddCircleMemberArguments = contactapi.AddCircleMemberArguments
type Address = contactapi.Address
type AddressBookMutation = contactapi.AddressBookMutation
type AddressBookQuery = contactapi.AddressBookQuery
type AddressBookView = contactapi.AddressBookView
type AddressView = contactapi.AddressView
type AnswerCircleInvitationArguments = contactapi.AnswerCircleInvitationArguments
type Circle = contactapi.Circle
type CircleInvitation = contactapi.CircleInvitation
type CircleMember = contactapi.CircleMember
type CircleMutation = contactapi.CircleMutation
type CircleQuery = contactapi.CircleQuery
type ContactAccountSuggestionView = contactapi.ContactAccountSuggestionView
type ContactArguments = contactapi.ContactArguments
type ContactView = contactapi.ContactView
type CreateCircleAddressBookArguments = contactapi.CreateCircleAddressBookArguments
type CreateCircleArguments = contactapi.CreateCircleArguments
type DeclineShareArguments = contactapi.DeclineShareArguments
type DeleteCircleAddressBookArguments = contactapi.DeleteCircleAddressBookArguments
type DeleteCircleArguments = contactapi.DeleteCircleArguments
type InviteToCircleArguments = contactapi.InviteToCircleArguments
type LeaveCircleArguments = contactapi.LeaveCircleArguments
type ListContactsArguments = contactapi.ListContactsArguments
type PersonCardCircleView = contactapi.PersonCardCircleView
type PersonCardFinanceSection = contactapi.PersonCardFinanceSection
type PersonCardHealthSection = contactapi.PersonCardHealthSection
type PersonCardLocationSection = contactapi.PersonCardLocationSection
type PersonCardMailSection = contactapi.PersonCardMailSection
type PersonCardMailView = contactapi.PersonCardMailView
type PersonCardMemoryPage = contactapi.PersonCardMemoryPage
type PersonCardMemorySection = contactapi.PersonCardMemorySection
type PersonCardPhotosSection = contactapi.PersonCardPhotosSection
type PersonCardQuery = contactapi.PersonCardQuery
type PersonCardRecordingSection = contactapi.PersonCardRecordingSection
type PersonCardRecordingView = contactapi.PersonCardRecordingView
type PersonCardSectionState = contactapi.PersonCardSectionState
type PersonCardView = contactapi.PersonCardView
type ReadCircleArguments = contactapi.ReadCircleArguments
type ReadPersonCardArguments = contactapi.ReadPersonCardArguments
type RelationshipTerm = contactapi.RelationshipTerm
type RemoveCircleMemberArguments = contactapi.RemoveCircleMemberArguments
type RemovePersonRelationshipArguments = contactapi.RemovePersonRelationshipArguments
type RenameCircleArguments = contactapi.RenameCircleArguments
type SaveAddressBookArguments = contactapi.SaveAddressBookArguments
type SaveContactArguments = contactapi.SaveContactArguments
type SetCircleMemberRoleArguments = contactapi.SetCircleMemberRoleArguments
type SetContactAccountArguments = contactapi.SetContactAccountArguments
type SetPersonRelationshipArguments = contactapi.SetPersonRelationshipArguments
type SharingMadeView = contactapi.SharingMadeView
type SharingMutation = contactapi.SharingMutation
type SharingQuery = contactapi.SharingQuery
type SharingReceivedView = contactapi.SharingReceivedView
type SharingView = contactapi.SharingView
type WithdrawCircleInvitationArguments = contactapi.WithdrawCircleInvitationArguments

// pronounArgument reads the pronoun a person gave for themselves: he, she or
// they, or empty to say nothing.
func pronounArgument(pronoun string) (models.Pronoun, error) {
	parsed := models.Pronoun(strings.ToLower(strings.TrimSpace(pronoun)))
	if parsed != "" && !parsed.IsValid() {
		return "", fmt.Errorf("%w: the pronoun is he, she or they, or empty", api.ErrInvalidArguments)
	}
	return parsed, nil
}
