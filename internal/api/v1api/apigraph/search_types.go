package apigraph

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	contactapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/contacts"
	locationapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/location"
	photoapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/photos"
	searchapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/search"
	turnsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/turns"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeSearch() {
	self.SearchResolver = &searchapi.SearchResolver{
		CanUseAgentConversations: turnsapi.CanUseAgentConversations, FinanceError: financeError,
		ReadInPhase: self.readInPhase, RequireConversationPerson: self.requireConversationPerson,
		RequireService: self.requireService, RequireAgentPerson: self.requireAgentPerson, RequireFinanceOffered: self.requireFinanceOffered,
		RequireAddressBookPerson: func(ctx context.Context) (*api.Principal, error) {
			return contactapi.RequireAddressBookPerson(ctx, self.ContactsResolver)
		},
		RequireOwnAddressBook: func(ctx context.Context, bookId string) (*models.AddressBook, error) {
			return contactapi.RequireOwnAddressBook(ctx, self.ContactsResolver, bookId)
		},
		RequirePhotosPerson: func(ctx context.Context) (*api.Principal, error) {
			return photoapi.RequirePhotosPerson(ctx, self.PhotoResolver)
		},
		ReachLocation: locationapi.ReachLocation, ReadMailboxThreads: self.ListMailboxThreads,
	}
}

type SearchQuery = searchapi.SearchQuery
type SearchEverythingArguments = searchapi.SearchEverythingArguments
type SearchEverythingView = searchapi.SearchEverythingView
type SearchAreaView = searchapi.SearchAreaView
type SearchResultView = searchapi.SearchResultView
