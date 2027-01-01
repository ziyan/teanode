package apigraph

import (
	locationapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/location"
	mailapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/mail"
	organizerapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/organizer"
	"github.com/ziyan/teanode/internal/place"
)

func (self *graph) initializeOrganizer() {
	self.OrganizerResolver = &organizerapi.OrganizerResolver{
		Database: self.database, Storage: self.storage, Mailer: self.mailer,
		RequireMailbox: self.requireMailbox, RequireCalendarPerson: self.requireCalendarPerson,
		RequireAgentPerson: self.requireAgentPerson, RequireService: self.requireService,
		AgentWorker: self.agentWorker, PhoneNotifier: self.phoneNotifier,
		ImpersonatorOf: self.impersonatorOf, ReadInPhase: self.readInPhase, TellAboutShare: self.tellAboutShare,
		SanitizeHTML: mailapi.SanitizeHTML, RenderNoteContent: func(mailId string, headers []string, body []byte) (*organizerapi.NoteContent, error) {
			content, err := mailapi.RenderContent(mailId, headers, body)
			if err != nil {
				return nil, err
			}
			return &organizerapi.NoteContent{HTML: content.HTML, Text: content.Text}, nil
		},
		PositionAsked: locationapi.PositionAsked, PlaceProviderFailure: locationapi.PlaceProviderFailure,
		PlaceProvider:    func() (place.Provider, error) { return locationapi.PlaceProvider(self.LocationResolver) },
		AllowPlaceLookup: func(userId string) error { return locationapi.AllowPlaceLookup(self.LocationResolver, userId) },
	}
}

type AddShoppingItemFromReceiptLineArguments = organizerapi.AddShoppingItemFromReceiptLineArguments
type AddShoppingItemsArguments = organizerapi.AddShoppingItemsArguments
type CheckOffShoppingItemArguments = organizerapi.CheckOffShoppingItemArguments
type CheckShoppingItemArguments = organizerapi.CheckShoppingItemArguments
type CreateShoppingListArguments = organizerapi.CreateShoppingListArguments
type DecideShoppingReceiptMatchArguments = organizerapi.DecideShoppingReceiptMatchArguments
type DeleteNoteArguments = organizerapi.DeleteNoteArguments
type DeleteReminderArguments = organizerapi.DeleteReminderArguments
type FinishShoppingArguments = organizerapi.FinishShoppingArguments
type GetNoteArguments = organizerapi.GetNoteArguments
type GetShoppingListArguments = organizerapi.GetShoppingListArguments
type ListNotesArguments = organizerapi.ListNotesArguments
type ListRemindersArguments = organizerapi.ListRemindersArguments
type ListShoppingStoreItemsArguments = organizerapi.ListShoppingStoreItemsArguments
type ListSimilarShoppingItemsArguments = organizerapi.ListSimilarShoppingItemsArguments
type ListWatchedStoresArguments = organizerapi.ListWatchedStoresArguments
type MatchShoppingReceiptLineArguments = organizerapi.MatchShoppingReceiptLineArguments
type NoteMutation = organizerapi.NoteMutation
type NoteQuery = organizerapi.NoteQuery
type NoteView = organizerapi.NoteView
type PreviewShoppingImportArguments = organizerapi.PreviewShoppingImportArguments
type RecordShoppingItemPriceArguments = organizerapi.RecordShoppingItemPriceArguments
type ReminderMutation = organizerapi.ReminderMutation
type ReminderQuery = organizerapi.ReminderQuery
type ReminderView = organizerapi.ReminderView
type RemoveShoppingItemsArguments = organizerapi.RemoveShoppingItemsArguments
type RenameShoppingListArguments = organizerapi.RenameShoppingListArguments
type ResumeShoppingArguments = organizerapi.ResumeShoppingArguments
type SaveNoteArguments = organizerapi.SaveNoteArguments
type SaveReminderArguments = organizerapi.SaveReminderArguments
type SetReminderDoneArguments = organizerapi.SetReminderDoneArguments
type SetShoppingItemNeedArguments = organizerapi.SetShoppingItemNeedArguments
type SetShoppingItemOutOfStockArguments = organizerapi.SetShoppingItemOutOfStockArguments
type SetShoppingItemPictureArguments = organizerapi.SetShoppingItemPictureArguments
type SetShoppingListReminderArguments = organizerapi.SetShoppingListReminderArguments
type SetShoppingStoreReminderArguments = organizerapi.SetShoppingStoreReminderArguments
type ShareShoppingListArguments = organizerapi.ShareShoppingListArguments
type ShoppingEventView = organizerapi.ShoppingEventView
type ShoppingImportItemView = organizerapi.ShoppingImportItemView
type ShoppingImportView = organizerapi.ShoppingImportView
type ShoppingItemAddedView = organizerapi.ShoppingItemAddedView
type ShoppingItemArguments = organizerapi.ShoppingItemArguments
type ShoppingItemEntry = organizerapi.ShoppingItemEntry
type ShoppingListArguments = organizerapi.ShoppingListArguments
type ShoppingListPageView = organizerapi.ShoppingListPageView
type ShoppingMutation = organizerapi.ShoppingMutation
type ShoppingQuery = organizerapi.ShoppingQuery
type ShoppingReceiptArguments = organizerapi.ShoppingReceiptArguments
type ShoppingReceiptLineView = organizerapi.ShoppingReceiptLineView
type ShoppingReceiptMatchView = organizerapi.ShoppingReceiptMatchView
type ShoppingReceiptView = organizerapi.ShoppingReceiptView
type ShoppingStoreListView = organizerapi.ShoppingStoreListView
type ShoppingStoreView = organizerapi.ShoppingStoreView
type ShoppingSubscription = organizerapi.ShoppingSubscription
type StartShoppingArguments = organizerapi.StartShoppingArguments
type UnshareShoppingListArguments = organizerapi.UnshareShoppingListArguments
type UpdateShoppingItemArguments = organizerapi.UpdateShoppingItemArguments
type WatchedStoreView = organizerapi.WatchedStoreView
