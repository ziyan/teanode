package recordings

import (
	"context"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// SuggestRecordingSpeakerNamesArguments narrows the names offered while a
// speaker is being named to those containing what was typed.
type SuggestRecordingSpeakerNamesArguments struct {
	SearchText string `json:"searchText" graphapi:"nullable"`
	PageSize   int    `json:"pageSize" graphapi:"nullable"`
}

// RecordingSpeakerNameSuggestion is one name to offer, and where it came from:
// speaker for a name already given to a voice, memory for a person page of the
// agent's memory, contact for a card in the person's address books.
// AddressBookID and ContactID say which contact it is: for a contact
// suggestion, and for a speaker suggestion whose name is tied to one; empty
// otherwise.
type RecordingSpeakerNameSuggestion struct {
	ConfirmedName     string `json:"confirmedName"`
	SpeakerNameSource string `json:"speakerNameSource"`
	AddressBookID     string `json:"addressBookId"`
	ContactID         string `json:"contactId"`
}

const recordingSpeakerNameSuggestionLimit = 20

// recordingSpeakerNameSearchBytes bounds what is typed to search for, and
// recordingSpeakerNameBytes is the longest speaker name the database accepts.
const (
	recordingSpeakerNameSearchBytes = 100
	recordingSpeakerNameBytes       = 255
)

// SuggestRecordingSpeakerNames offers names for a speaker: the voices the
// person has named, then the people in their agent's memory, then their
// contacts, each name once. Everything read is the person's own, and for the
// agent only the address books the person gave it.
func (self *RecordingResolver) SuggestRecordingSpeakerNames(ctx context.Context, arguments SuggestRecordingSpeakerNamesArguments) ([]*RecordingSpeakerNameSuggestion, error) {
	userId, err := self.recordingSpeakerOwner(ctx)
	if err != nil {
		return nil, err
	}
	pageSize := arguments.PageSize
	if pageSize <= 0 || pageSize > recordingSpeakerNameSuggestionLimit {
		pageSize = recordingSpeakerNameSuggestionLimit
	}
	searchText := strings.TrimSpace(arguments.SearchText)
	if len(searchText) > recordingSpeakerNameSearchBytes {
		// Cut on a rune boundary: half a rune is not valid UTF-8 to the database.
		searchText = strings.ToValidUTF8(searchText[:recordingSpeakerNameSearchBytes], "")
	}
	matches := func(name string) bool {
		return searchText == "" || strings.Contains(strings.ToLower(name), strings.ToLower(searchText))
	}
	suggestions := []*RecordingSpeakerNameSuggestion{}
	isOffered := map[string]bool{}
	offer := func(name, speakerNameSource, addressBookId, contactId string) {
		name = strings.TrimSpace(name)
		key := strings.ToLower(name)
		if name == "" || len(name) > recordingSpeakerNameBytes || isOffered[key] || len(suggestions) >= pageSize || !matches(name) {
			return
		}
		isOffered[key] = true
		suggestions = append(suggestions, &RecordingSpeakerNameSuggestion{ConfirmedName: name, SpeakerNameSource: speakerNameSource, AddressBookID: addressBookId, ContactID: contactId})
	}
	transaction := api.ContextTransaction(ctx)
	identities, err := transaction.ListRecordingSpeakerIdentitiesInUse(userId)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	// Only the books the agent was given show it which contact a voice is.
	grantedAddressBookIds, err := graphaccess.AgentGrantedAddressBookIDs(ctx, userId)
	if err != nil {
		return nil, err
	}
	for _, identity := range identities {
		if grantedAddressBookIds != nil && !grantedAddressBookIds[identity.ContactAddressBookID] {
			offer(identity.ConfirmedName, "speaker", "", "")
			continue
		}
		offer(identity.ConfirmedName, "speaker", identity.ContactAddressBookID, identity.ContactID)
	}
	assistant, err := transaction.GetAgentByUser(userId)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	if assistant != nil {
		people, err := transaction.ListAgentNodesOfKind(assistant.ID, models.NodePerson, searchText, pageSize*2)
		if err != nil {
			return nil, graphaccess.TranslateError(err)
		}
		for _, person := range people {
			offer(person.Name, "memory", "", "")
		}
	}
	addressBooks, err := transaction.ListAddressBooks(userId)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	isAgent := db.PrincipalFromContext(ctx).ActorKind == models.AuditActorAgent
	for _, addressBook := range addressBooks {
		// A name from a book the person did not give their agent would let the
		// agent probe it with search text.
		if isAgent && !addressBook.AgentGranted {
			continue
		}
		contacts, err := transaction.ListContacts(addressBook.ID, searchText, pageSize*2)
		if err != nil {
			return nil, graphaccess.TranslateError(err)
		}
		for _, contact := range contacts {
			offer(contact.Name, "contact", addressBook.ID, contact.ID)
		}
	}
	return suggestions, nil
}
