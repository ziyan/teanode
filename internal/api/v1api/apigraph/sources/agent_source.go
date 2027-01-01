package sources

import (
	"context"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The calendar and the address book as sources.
//
// A mailbox has had a switch since the agent did, and the rule the whole
// program is built on is that nothing from a source the person has not
// granted is ever sent to a model. The other two collections never had one:
// they were reachable on the person's own permission, so an agent granted one
// mailbox could read every appointment in the diary, which is not what
// granting a mailbox means.
//
// One switch per collection rather than one for "calendars", because a person
// may keep a work calendar and a family one and mean different things by
// them. The switch is a column on the collection; the tools filter to what is
// granted, and the agent's prompt says which it has.

// The kinds a collection may be, as the API says them.
const (
	AgentCollectionCalendar    = "calendar"
	AgentCollectionAddressBook = "addressBook"
)

// GrantAgentSource gives the agent a calendar or an address book, or takes it
// back. Only the person's own, and only their own agent: a collection
// belonging to somebody else is not found rather than refused, because whose
// it is is not the caller's business.
func (self *SourcesResolver) GrantAgentSource(ctx context.Context, arguments contracts.GrantAgentSourceArguments) (*contracts.AgentView, error) {
	principal, err := graphaccess.RequirePermission(ctx, models.PermissionAgentUse)
	if err != nil {
		return nil, err
	}
	user := principal.User
	if user == nil {
		return nil, api.ErrNotLoggedIn
	}
	if request := api.ContextRequest(ctx); arguments.Granted && request != nil && request.Header.Get(api.AgentCommandHeader) != "" {
		return nil, api.ErrNotFound
	}
	tx := api.ContextTransaction(ctx)
	found, err := tx.GetAgentByUser(user.ID)
	if err != nil {
		return nil, err
	}
	if found == nil || found.IsPlaceholder() {
		return nil, errorprefix.Errorf("apigraph: turn the agent on before giving it anything to read")
	}
	id := strings.TrimSpace(arguments.ID)
	switch strings.TrimSpace(arguments.Kind) {
	case AgentCollectionCalendar:
		calendar, err := tx.LockCalendar(id)
		if err != nil {
			return nil, err
		}
		if calendar == nil || calendar.UserID != user.ID {
			return nil, api.ErrNotFound
		}
		if err := self.RequireService(graphaccess.CalendarService(calendar.CalendarKind)); err != nil {
			return nil, err
		}
		calendar.AgentGranted = arguments.Granted
		if _, err := tx.UpdateCalendar(calendar); err != nil {
			return nil, graphaccess.TranslateError(err)
		}
		log.Noticef("%s %s their agent the calendar %q", self.OperatorName(ctx), granting(arguments.Granted), calendar.Name)
	case AgentCollectionAddressBook:
		book, err := tx.LockAddressBook(id)
		if err != nil {
			return nil, err
		}
		if book == nil || book.UserID != user.ID {
			return nil, api.ErrNotFound
		}
		if err := self.RequireService(models.ServiceContacts); err != nil {
			return nil, err
		}
		book.AgentGranted = arguments.Granted
		if _, err := tx.UpdateAddressBook(book); err != nil {
			return nil, graphaccess.TranslateError(err)
		}
		log.Noticef("%s %s their agent the address book %q", self.OperatorName(ctx), granting(arguments.Granted), book.Name)
	default:
		return nil, errorprefix.Errorf("apigraph: a source is a calendar or an addressBook")
	}
	return self.AgentView(ctx, tx, user)
}

func granting(granted bool) string {
	if granted {
		return "granted"
	}
	return "took back from"
}

// CollectionsOf is every calendar and address book the person has, with
// whether the agent may read each and how much is in it.
func CollectionsOf(resolver *SourcesResolver, tx db.Transaction, userId string) ([]*contracts.AgentCollection, error) {
	collections := []*contracts.AgentCollection{}
	calendars, err := tx.ListCalendars(userId)
	if err != nil {
		return nil, err
	}
	for _, calendar := range calendars {
		if !resolver.IsServiceEnabled(graphaccess.CalendarService(calendar.CalendarKind)) {
			continue
		}
		events, err := tx.CountCalendarObjects(calendar.ID)
		if err != nil {
			return nil, err
		}
		collections = append(collections, &contracts.AgentCollection{
			ID: calendar.ID, Name: calendar.Name, Kind: AgentCollectionCalendar, CalendarKind: string(calendar.CalendarKind),
			Granted: calendar.AgentGranted, Items: int(events),
		})
	}
	books, err := tx.ListAddressBooks(userId)
	if err != nil {
		return nil, err
	}
	for _, book := range books {
		if !resolver.IsServiceEnabled(models.ServiceContacts) {
			continue
		}
		contacts, err := tx.CountContacts(book.ID)
		if err != nil {
			return nil, err
		}
		collections = append(collections, &contracts.AgentCollection{
			ID: book.ID, Name: book.Name, Kind: AgentCollectionAddressBook,
			Granted: book.AgentGranted, Items: int(contacts),
		})
	}
	return collections, nil
}
