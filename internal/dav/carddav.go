package dav

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/emersion/go-vcard"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/carddav"

	"github.com/ziyan/teanode/internal/contacts"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// maximumContactName is how long the last segment of a contact's URL may
// be, which is the width of the column it becomes.
const maximumContactName = 255

// answer is an error that already knows what to tell the client.
//
// The protocol library has a type for this, but it lives in a package that
// cannot be imported from here, so an error made with webdav.NewHTTPError can
// be given to the library and never read back. This one can be both: the
// library gets it through davError, and the handler that serves a card
// without the library reads the status straight off it.
type answer struct {
	status int
	says   string
}

func (self *answer) Error() string { return self.says }

// refuse is an answer for the client, with the status to send.
func refuse(status int, says string, arguments ...any) *answer {
	return &answer{status: status, says: fmt.Sprintf(says, arguments...)}
}

// davError is an answer as the protocol library wants it.
func davError(err error) error {
	var known *answer
	if errors.As(err, &known) {
		return webdav.NewHTTPError(known.status, known)
	}
	return err
}

// statusOf is what to tell a client about an error, for the paths this
// package serves itself.
func statusOf(err error) (int, string) {
	var known *answer
	if errors.As(err, &known) {
		return known.status, known.says
	}
	return http.StatusInternalServerError, "this server could not do that just now"
}

// unexpected hides a failure that is nobody's business but this server's.
//
// The protocol library turns an error it does not recognize into a 500 whose
// body is err.Error(), so a constraint violation would otherwise tell anybody
// holding an app password the name of the index it hit and the SQLSTATE code.
//
// Wrap a database error with this at the point it happens, and never wrap an
// error made by webdav.NewHTTPError: the library recognizes those by their
// concrete type, which lives in a package this one cannot import, so anything
// put around one turns a considered 409 into a blank 500.
func unexpected(err error) error {
	if err == nil {
		return nil
	}
	log.Errorf("a contacts request could not be served: %s", err)
	return webdav.NewHTTPError(http.StatusInternalServerError,
		errorprefix.Errorf("dav: this server could not do that just now"))
}

// backend is the address book as CardDAV sees it. Every method takes only a
// context, which is why whose request this is travels in one.
type backend struct {
	component *component
	signedIn  *session
}

var _ carddav.Backend = (*backend)(nil)

func (self *backend) who(ctx context.Context) *session {
	if signedIn := signedInFrom(ctx); signedIn != nil {
		return signedIn
	}
	return self.signedIn
}

// CurrentUserPrincipal is the person, as a URL.
func (self *backend) CurrentUserPrincipal(ctx context.Context) (string, error) {
	return principalPath(self.who(ctx).userId), nil
}

// AddressBookHomeSetPath is where their address books live.
func (self *backend) AddressBookHomeSetPath(ctx context.Context) (string, error) {
	return homeSetPath(self.who(ctx).userId), nil
}

// ListAddressBooks is every book this person keeps, and then the books of the
// circles they are in, which a phone shows as another address book. An account
// that has never had a book of its own is given one here, because a phone
// asked to synchronize an empty home set has nothing to point at and some
// clients then stop asking. Leaving a circle takes its book out of this
// listing in the same moment, so a phone drops it at its next poll.
func (self *backend) ListAddressBooks(ctx context.Context) ([]carddav.AddressBook, error) {
	signedIn := self.who(ctx)
	var books []*models.ReachableAddressBook
	if err := self.component.database.TransactionContext(ctx, func(tx db.Transaction) error {
		found, err := tx.ListAddressBooks(signedIn.userId)
		if err != nil {
			return unexpected(err)
		}
		if len(found) == 0 {
			if _, err := tx.CreateAddressBook(&models.AddressBook{UserID: signedIn.userId, Name: "Contacts"}); err != nil {
				return unexpected(err)
			}
		}
		books, err = tx.ListReachableAddressBooks(signedIn.userId)
		return unexpected(err)
	}); err != nil {
		return nil, err
	}
	listed := make([]carddav.AddressBook, 0, len(books))
	for _, reachable := range books {
		listed = append(listed, self.describe(signedIn, reachable.Book))
	}
	return listed, nil
}

func (self *backend) describe(signedIn *session, book *models.AddressBook) carddav.AddressBook {
	return carddav.AddressBook{
		Path:        bookPath(signedIn.userId, book.ID),
		Name:        book.Name,
		Description: book.Description,
		// So that a client knows not to try to send a ten megabyte
		// photograph, rather than finding out when it is refused.
		MaxResourceSize: contacts.MaximumCard,
		SupportedAddressData: []carddav.AddressDataType{
			{ContentType: "text/vcard", Version: "4.0"},
			{ContentType: "text/vcard", Version: "3.0"},
		},
	}
}

func (self *backend) GetAddressBook(ctx context.Context, address string) (*carddav.AddressBook, error) {
	signedIn := self.who(ctx)
	book, err := self.bookAt(ctx, signedIn, address)
	if err != nil {
		return nil, davError(err)
	}
	described := self.describe(signedIn, book)
	return &described, nil
}

// CreateAddressBook and DeleteAddressBook are refused. A person has one
// address book here, made for them, and each circle has one that its members
// make and an admin deletes in the dashboard; a client that offers to add or
// remove one is offering something this server does not do, and saying so
// plainly is better than half-doing it.
func (self *backend) CreateAddressBook(ctx context.Context, book *carddav.AddressBook) error {
	return webdav.NewHTTPError(http.StatusForbidden,
		errorprefix.Errorf("dav: this server keeps one address book per person and one per circle, and makes them itself"))
}

func (self *backend) DeleteAddressBook(ctx context.Context, address string) error {
	return webdav.NewHTTPError(http.StatusForbidden,
		errorprefix.Errorf("dav: this server keeps one address book per person and one per circle, and makes them itself"))
}

// GetAddressObject is one contact.
func (self *backend) GetAddressObject(ctx context.Context, address string, request *carddav.AddressDataRequest) (*carddav.AddressObject, error) {
	signedIn := self.who(ctx)
	book, contactId, err := self.contactAt(ctx, signedIn, address)
	if err != nil {
		return nil, davError(err)
	}
	var found *models.Contact
	if err := self.component.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		found, err = tx.GetContact(book.ID, contactId)
		return unexpected(err)
	}); err != nil {
		return nil, err
	}
	if found == nil {
		return nil, davError(refuse(http.StatusNotFound, "no such contact"))
	}
	return self.object(signedIn, found)
}

// ListAddressObjects is every contact in a book, which is what a client asks
// for with PROPFIND Depth: 1. Without sync-collection this is how a device
// works out what changed: it compares the ETags against what it holds, and
// anything it holds that has stopped being listed has been deleted.
func (self *backend) ListAddressObjects(ctx context.Context, address string, request *carddav.AddressDataRequest) ([]carddav.AddressObject, error) {
	signedIn := self.who(ctx)
	book, err := self.bookAt(ctx, signedIn, address)
	if err != nil {
		return nil, davError(err)
	}
	var found []*models.Contact
	if err := self.component.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		found, err = tx.ListContacts(book.ID, "", 0)
		return unexpected(err)
	}); err != nil {
		return nil, err
	}
	objects := make([]carddav.AddressObject, 0, len(found))
	for _, contact := range found {
		object, err := self.object(signedIn, contact)
		if err != nil {
			return nil, err
		}
		objects = append(objects, *object)
	}
	return objects, nil
}

// QueryAddressObjects answers an addressbook-query REPORT, which is a client
// asking for the cards matching a filter.
func (self *backend) QueryAddressObjects(ctx context.Context, address string, query *carddav.AddressBookQuery) ([]carddav.AddressObject, error) {
	objects, err := self.ListAddressObjects(ctx, address, nil)
	if err != nil {
		return nil, err
	}
	return carddav.Filter(query, objects)
}

// PutAddressObject keeps a card a device sent.
func (self *backend) PutAddressObject(ctx context.Context, address string, card vcard.Card, options *carddav.PutAddressObjectOptions) (*carddav.AddressObject, error) {
	signedIn := self.who(ctx)
	book, contactId, err := self.contactAt(ctx, signedIn, address)
	if err != nil {
		return nil, davError(err)
	}
	// Straight from the decoded card. Encoding and parsing again would
	// double the escape on every semicolon in a note, once per sync.
	parsed, err := contacts.FromCard(card)
	if err != nil {
		// A card larger than this server keeps is the one case worth its
		// own status: 507 tells a client the request was understood and
		// there is no room, which is what makes it stop resending.
		if errors.Is(err, contacts.ErrTooLarge) {
			return nil, webdav.NewHTTPError(http.StatusInsufficientStorage, err)
		}
		return nil, webdav.NewHTTPError(http.StatusBadRequest, err)
	}

	if len(parsed.UID) > maximumContactName {
		return nil, davError(refuse(http.StatusBadRequest,
			"that card's identifier is longer than the %d characters this server keeps", maximumContactName))
	}
	kept := &models.Contact{
		ID: contactId, AddressBookID: book.ID, UID: parsed.UID,
		ETag: contacts.ETag(parsed.Card), Card: string(parsed.Card),
		Name: parsed.Name, Organization: parsed.Organization,
		Emails: parsed.Emails, Phones: parsed.Phones,
	}
	var written *models.Contact
	if err := self.component.database.TransactionContext(ctx, func(tx db.Transaction) error {
		// Held for the rest of the transaction: the conditional headers
		// below are only as good as the row they were checked against,
		// and read without a lock two devices holding the same version
		// were both told it was still theirs and both wrote.
		existing, err := tx.LockContact(book.ID, contactId)
		if err != nil {
			return unexpected(err)
		}
		// The conditional headers, which are how two devices editing the
		// same person at once are stopped from silently overwriting one
		// another.
		if options != nil {
			if options.IfMatch.IsSet() {
				// "Only if it is still the version I read." A client that
				// read a card, thought about it, and is now writing back
				// what it decided.
				var matched bool
				if existing != nil {
					matched, _ = options.IfMatch.MatchETag(existing.ETag)
				}
				if !matched {
					return webdav.NewHTTPError(http.StatusPreconditionFailed,
						errorprefix.Errorf("dav: that contact has changed since you read it"))
				}
			}
			if options.IfNoneMatch.IsSet() && existing != nil {
				// "Only if it is not there yet", or "only if it is not
				// this particular version". A client creating somebody,
				// which must not quietly become an overwrite.
				if options.IfNoneMatch.IsWildcard() {
					return webdav.NewHTTPError(http.StatusPreconditionFailed,
						errorprefix.Errorf("dav: there is already a contact there"))
				}
				matched, err := options.IfNoneMatch.MatchETag(existing.ETag)
				if err == nil && matched {
					return webdav.NewHTTPError(http.StatusPreconditionFailed,
						errorprefix.Errorf("dav: that contact is already the version you have"))
				}
			}
		}
		// A book has a ceiling, enforced here rather than by cutting the
		// listing short: a client reads the listing as the whole truth,
		// so a book it cannot list completely is a book whose contacts it
		// would decide had been deleted.
		if existing == nil {
			held, err := tx.CountContacts(book.ID)
			if err != nil {
				return unexpected(err)
			}
			if held >= db.ContactsPerBook {
				return webdav.NewHTTPError(http.StatusInsufficientStorage,
					errorprefix.Errorf("dav: this address book already holds %d contacts, which is as many as this server keeps", db.ContactsPerBook))
			}
		}
		// A card names the person it is about, and a card claiming a name
		// that belongs to a contact kept somewhere else is refused rather
		// than quietly landed on top of it.
		//
		// Merging the two was the first attempt and it was wrong: the
		// conditional headers had already been judged against the path
		// the client asked for, so a write saying "only if this is new"
		// passed -- the path was indeed new -- and then replaced a
		// different contact wholesale, losing everything the other card
		// had. 409 is what the protocol has for this, and it tells the
		// client to go and look rather than to try again.
		// Whether the card is new here or replacing one, the identifier it
		// carries must not already belong to somebody else in this book.
		// Checking only the first case left the second to the unique
		// index, so a client that had merged two people and rewrote one
		// card in place got an opaque 500 it could only retry.
		twin, err := tx.GetContactByUID(book.ID, kept.UID)
		if err != nil {
			return unexpected(err)
		}
		if twin != nil && twin.ID != contactId {
			return webdav.NewHTTPError(http.StatusConflict,
				errorprefix.Errorf("dav: a contact with that identifier is already kept here under another name"))
		}
		if existing != nil {
			kept.CreatedAt = existing.CreatedAt
		}
		written, err = tx.PutContact(kept)
		return unexpected(err)
	}); err != nil {
		return nil, err
	}
	return self.object(signedIn, written)
}

func (self *backend) DeleteAddressObject(ctx context.Context, address string) error {
	signedIn := self.who(ctx)
	book, contactId, err := self.contactAt(ctx, signedIn, address)
	if err != nil {
		return davError(err)
	}
	wanted := webdav.ConditionalMatch(ifMatchFrom(ctx))
	return self.component.database.TransactionContext(ctx, func(tx db.Transaction) error {
		// Held, so that "remove it only if it is still the version I
		// read" cannot be answered about a version somebody else is in
		// the middle of replacing.
		existing, err := tx.LockContact(book.ID, contactId)
		if err != nil {
			return unexpected(err)
		}
		if existing == nil {
			return davError(refuse(http.StatusNotFound, "no such contact"))
		}
		// "Remove it only if it is still the version I read." A device
		// holding a stale copy would otherwise delete an edit made
		// somewhere else that it has never seen, and with no tombstone
		// there would be nothing left to recover from.
		if wanted.IsSet() {
			matched, err := wanted.MatchETag(existing.ETag)
			if err != nil || !matched {
				return webdav.NewHTTPError(http.StatusPreconditionFailed,
					errorprefix.Errorf("dav: that contact has changed since you read it"))
			}
		}
		return unexpected(tx.DeleteContact(book.ID, contactId))
	})
}

// object is one stored contact as the protocol describes it.
func (self *backend) object(signedIn *session, contact *models.Contact) (*carddav.AddressObject, error) {
	card, err := vcard.NewDecoder(strings.NewReader(contact.Card)).Decode()
	if err != nil {
		return nil, fmt.Errorf("dav: a stored contact cannot be read back: %w", err)
	}
	// The length of what is stored, because that is what is served: a
	// fetch and a report both write contact.Card byte for byte. Computing
	// it by re-encoding instead was wrong twice over -- it is a second
	// answer to a question with one right answer, and it went down a path
	// that does not unescape semicolons, so it read two octets long for
	// every semicolon in a note.
	return &carddav.AddressObject{
		Path:          contactPath(signedIn.userId, contact.AddressBookID, contact.ID),
		ModTime:       contact.ModifiedAt,
		ContentLength: int64(len(contact.Card)),
		ETag:          contact.ETag,
		Card:          card,
	}, nil
}

// bookAt is the address book a URL names, refused unless this person may use
// it: their own, or the circle's they are in. Whether they may is the
// database's AddressBookAccess, the one answer every door asks.
func (self *backend) bookAt(ctx context.Context, signedIn *session, address string) (*models.AddressBook, error) {
	segments := segmentsOf(address)
	if len(segments) < 3 {
		return nil, refuse(http.StatusNotFound, "no such address book")
	}
	var book *models.AddressBook
	var bookAccess models.AddressBookAccess
	if err := self.component.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if book, err = tx.GetAddressBook(segments[2]); err != nil || book == nil {
			return unexpected(err)
		}
		bookAccess, err = tx.AddressBookAccess(signedIn.userId, book)
		return unexpected(err)
	}); err != nil {
		return nil, err
	}
	if book == nil || !bookAccess.CanEdit {
		return nil, refuse(http.StatusNotFound, "no such address book")
	}
	return book, nil
}

// contactAt is the book and the contact identifier a URL names. The file name
// is the client's to choose and clients do not agree on what it should be, so
// whatever it is becomes the identifier, with the .vcf taken off.
func (self *backend) contactAt(ctx context.Context, signedIn *session, address string) (*models.AddressBook, string, error) {
	book, err := self.bookAt(ctx, signedIn, address)
	if err != nil {
		return nil, "", err
	}
	segments := segmentsOf(address)
	if len(segments) < 4 || segments[3] == "" {
		return nil, "", refuse(http.StatusNotFound, "no such contact")
	}
	name := strings.TrimSuffix(segments[3], cardSuffix)
	// The client chose this, so check it rather than trust it. The length
	// is the column's: iOS names a card after its UID, which is a
	// thirty-six character UUID, and anything much longer than that is a
	// client doing something strange rather than a person with a long name.
	if name == "" || len(name) > maximumContactName || strings.ContainsAny(name, "/\\") ||
		strings.ContainsFunc(name, func(letter rune) bool { return letter < 0x20 || letter == 0x7f }) {
		return nil, "", refuse(http.StatusBadRequest, "that is not a name this server can keep a contact under")
	}
	return book, name, nil
}

// segmentsOf is a URL under the mount, split: the account, "contacts", the
// book, and the file.
func segmentsOf(address string) []string {
	rest := strings.Trim(strings.TrimPrefix(path.Clean(address), Prefix), "/")
	if rest == "" {
		return nil
	}
	return strings.Split(rest, "/")
}

// storedCard is one contact exactly as it is kept, for serving a fetch
// without going back through the protocol library's encoder.
func (self *backend) storedCard(ctx context.Context, address string) (*models.Contact, error) {
	signedIn := self.who(ctx)
	book, contactId, err := self.contactAt(ctx, signedIn, address)
	if err != nil {
		return nil, davError(err)
	}
	var found *models.Contact
	if err := self.component.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		found, err = tx.GetContact(book.ID, contactId)
		return unexpected(err)
	}); err != nil {
		return nil, err
	}
	if found == nil {
		return nil, refuse(http.StatusNotFound, "no such contact")
	}
	return found, nil
}

// storedCards is every contact in a book, exactly as stored, for answering a
// report without going back through the protocol library's encoder.
func (self *backend) storedCards(ctx context.Context, address string) ([]*models.Contact, error) {
	signedIn := self.who(ctx)
	book, err := self.bookAt(ctx, signedIn, address)
	if err != nil {
		return nil, err
	}
	var found []*models.Contact
	if err := self.component.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		found, err = tx.ListContacts(book.ID, "", 0)
		return unexpected(err)
	}); err != nil {
		return nil, err
	}
	return found, nil
}
