package dav_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/dav"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"

	"golang.org/x/crypto/bcrypt"
)

const appPassword = "correct-horse-battery-staple"

const aCard = "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:ada\r\nFN:Ada Lovelace\r\n" +
	"N:Lovelace;Ada;;;\r\nEMAIL:ada@example.com\r\nEND:VCARD\r\n"

// world is a server with one account, one mailbox with one address and one
// app password, an address book and a calendar.
type world struct {
	server     *httptest.Server
	database   db.Database
	userId     string
	other      string
	bookId     string
	calendarId string
	address    string
}

func newWorld(t *testing.T) (*world, func()) {
	t.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(t)

	here := &world{database: database, address: "alice@example.com"}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		// A role that may keep an address book, and an account in it.
		role, err := tx.CreateRole(&models.Role{
			Name: "member",
			Permissions: []models.Permission{
				models.PermissionContactsUse, models.PermissionCalendarUse, models.PermissionMailRead,
			},
		})
		if err != nil {
			t.Fatalf("CreateRole: %s", err)
		}
		owner, err := tx.CreateUser(&models.User{Username: "alice"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		here.userId = owner.ID
		if _, err := tx.CreateGroup(&models.Group{
			Name: "people", RoleIDs: []string{role.ID}, UserIDs: []string{owner.ID},
		}); err != nil {
			t.Fatalf("CreateGroup: %s", err)
		}
		stranger, err := tx.CreateUser(&models.User{Username: "bertie"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		here.other = stranger.ID

		// A domain, a mailbox, an address that delivers to it, and the app
		// password a device signs in with.
		domain, err := tx.CreateDomain(&models.Domain{ID: "example.com", Domain: "example.com"})
		if err != nil {
			t.Fatalf("CreateDomain: %s", err)
		}
		mailbox, err := tx.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Personal"})
		if err != nil {
			t.Fatalf("CreateMailbox: %s", err)
		}
		if _, err := tx.CreateAlias(&models.Alias{
			DomainID: domain.ID, Pattern: "^alice$", Kind: models.AliasKindMailbox, MailboxID: mailbox.ID,
		}); err != nil {
			t.Fatalf("CreateAlias: %s", err)
		}
		// At the cheapest cost bcrypt has, not the one a real app password is
		// stored under. DAV signs in on every request, so every request in
		// every test here was paying for a hash meant to take a sixth of a
		// second on purpose: the package took eight minutes of the suite's
		// twelve, and what these tests are about is not the cost factor.
		hash, err := bcrypt.GenerateFromPassword([]byte(appPassword), bcrypt.MinCost)
		if err != nil {
			t.Fatalf("hashing the app password: %s", err)
		}
		if _, err := tx.CreateAppPassword(&models.MailboxAppPassword{
			MailboxID: mailbox.ID, Name: "phone", PasswordHash: string(hash),
		}); err != nil {
			t.Fatalf("CreateAppPassword: %s", err)
		}
		book, err := tx.CreateAddressBook(&models.AddressBook{UserID: owner.ID, Name: "Contacts"})
		if err != nil {
			t.Fatalf("CreateAddressBook: %s", err)
		}
		here.bookId = book.ID
		calendar, err := tx.CreateCalendar(&models.Calendar{UserID: owner.ID, Name: "Calendar"})
		if err != nil {
			t.Fatalf("CreateCalendar: %s", err)
		}
		here.calendarId = calendar.ID
	})

	component, err := dav.New(database, config.NewMemoryStore(config.Default()), nil)
	if err != nil {
		t.Fatalf("dav.New: %s", err)
	}
	// The same router the real server uses, StrictSlash and all, because
	// the trailing-slash behaviour is one of the things under test.
	router := mux.NewRouter().StrictSlash(true)
	if err := component.AddRoutes(router); err != nil {
		t.Fatalf("AddRoutes: %s", err)
	}
	here.server = httptest.NewServer(router)
	return here, func() {
		here.server.Close()
		closeDatabase()
	}
}

// ask makes one request, signed in unless told otherwise.
func (self *world) ask(t *testing.T, method, path, body string, headers ...string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, self.server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("request: %s", err)
	}
	request.SetBasicAuth(self.address, appPassword)
	// A body sent with PROPFIND or REPORT is XML, and the library refuses
	// one that does not say so. Real clients always send this.
	if body != "" && (method == "PROPFIND" || method == "REPORT") {
		request.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	for index := 0; index+1 < len(headers); index += 2 {
		if headers[index] == "" {
			request.Header.Del("Authorization")
			continue
		}
		request.Header.Set(headers[index], headers[index+1])
	}
	// No redirects followed: a redirect is the bug, not a step on the way.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	answer, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %s", method, path, err)
	}
	return answer
}

func text(t *testing.T, answer *http.Response) string {
	t.Helper()
	body, _ := io.ReadAll(answer.Body)
	_ = answer.Body.Close()
	return string(body)
}

const propfindETags = `<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:getetag/></d:prop></d:propfind>`

// Nobody reaches an address book without signing in, and the refusal says how.
func TestSigningInIsRequiredAndSaysHow(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	answer := here.ask(t, "PROPFIND", dav.Prefix+"/", "", "", "")
	if answer.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without a credential: %d", answer.StatusCode)
	}
	if !strings.HasPrefix(answer.Header.Get("WWW-Authenticate"), "Basic ") {
		t.Fatalf("a client is told how to sign in: %q", answer.Header.Get("WWW-Authenticate"))
	}
	_ = text(t, answer)

	// A wrong password is the same answer as an unknown address, so that a
	// guess learns nothing about which addresses have mailboxes.
	request, _ := http.NewRequest("PROPFIND", here.server.URL+dav.Prefix+"/", nil)
	request.SetBasicAuth(here.address, "not-the-password")
	wrong, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request: %s", err)
	}
	if wrong.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a wrong password: %d", wrong.StatusCode)
	}
	_ = text(t, wrong)

	request, _ = http.NewRequest("PROPFIND", here.server.URL+dav.Prefix+"/", nil)
	request.SetBasicAuth("nobody@example.com", appPassword)
	unknown, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request: %s", err)
	}
	if unknown.StatusCode != http.StatusUnauthorized {
		t.Fatalf("an unknown address: %d", unknown.StatusCode)
	}
	_ = text(t, unknown)
}

// A client that knows only the server finds its way to the address book.
func TestAClientFindsItsWayFromTheMount(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	// RFC 6764: a client given only a mail address looks here.
	wellKnown := here.ask(t, "PROPFIND", "/.well-known/carddav", "")
	if wellKnown.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("/.well-known/carddav sends a client onward: %d", wellKnown.StatusCode)
	}
	if place := wellKnown.Header.Get("Location"); place != dav.Prefix+"/" {
		t.Fatalf("onward to: %q", place)
	}
	_ = text(t, wellKnown)

	principal := `<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:current-user-principal/></d:prop></d:propfind>`
	answer := here.ask(t, "PROPFIND", dav.Prefix+"/", principal, "Depth", "0")
	body := text(t, answer)
	if answer.StatusCode != http.StatusMultiStatus {
		t.Fatalf("the mount answers who you are: %d\n%s", answer.StatusCode, body)
	}
	if !strings.Contains(body, dav.Prefix+"/"+here.userId+"/") {
		t.Fatalf("and names the principal:\n%s", body)
	}

	// From the principal to the home set.
	homeSet := `<?xml version="1.0"?><d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav"><d:prop><c:addressbook-home-set/></d:prop></d:propfind>`
	answer = here.ask(t, "PROPFIND", dav.Prefix+"/"+here.userId+"/", homeSet, "Depth", "0")
	body = text(t, answer)
	if answer.StatusCode != http.StatusMultiStatus || !strings.Contains(body, "/contacts/") {
		t.Fatalf("the principal names the home set: %d\n%s", answer.StatusCode, body)
	}

	// And from the home set to the book itself.
	answer = here.ask(t, "PROPFIND", dav.Prefix+"/"+here.userId+"/contacts/", propfindETags, "Depth", "1")
	body = text(t, answer)
	if answer.StatusCode != http.StatusMultiStatus || !strings.Contains(body, here.bookId) {
		t.Fatalf("the home set lists the book: %d\n%s", answer.StatusCode, body)
	}
}

// Somebody else's address book is refused, not hidden: that other accounts
// exist is not a secret, and a 404 sends some clients into a retry loop.
func TestAnotherAccountsAddressBookIsRefused(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	answer := here.ask(t, "PROPFIND", dav.Prefix+"/"+here.other+"/contacts/", propfindETags, "Depth", "1")
	if answer.StatusCode != http.StatusForbidden {
		t.Fatalf("another account's books: %d", answer.StatusCode)
	}
	_ = text(t, answer)
}

// A collection asked for without its trailing slash must be answered, not
// redirected. The router is built with StrictSlash, which would redirect; an
// HTTP client turns that redirect into a GET, so a PROPFIND would arrive as a
// GET and be refused. This test is here because that cost real time to find.
func TestACollectionIsNeverRedirected(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	for _, path := range []string{
		dav.Prefix,
		dav.Prefix + "/" + here.userId,
		dav.Prefix + "/" + here.userId + "/contacts",
		dav.Prefix + "/" + here.userId + "/contacts/" + here.bookId,
	} {
		answer := here.ask(t, "PROPFIND", path, propfindETags, "Depth", "0")
		if answer.StatusCode == http.StatusMovedPermanently || answer.StatusCode == http.StatusPermanentRedirect {
			t.Errorf("%s was redirected (%d); a redirect turns PROPFIND into GET", path, answer.StatusCode)
		}
		if answer.StatusCode != http.StatusMultiStatus {
			t.Errorf("%s answered %d, wanted 207", path, answer.StatusCode)
		}
		_ = text(t, answer)
	}
}

// The whole of what a device does: put a contact, list it, read it back,
// change it, and delete it.
func TestADeviceKeepsContactsInStep(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)

	put := here.ask(t, http.MethodPut, where, aCard, "Content-Type", "text/vcard")
	if put.StatusCode != http.StatusCreated && put.StatusCode != http.StatusNoContent && put.StatusCode != http.StatusOK {
		t.Fatalf("putting a contact: %d %s", put.StatusCode, text(t, put))
	}
	etag := put.Header.Get("ETag")
	_ = text(t, put)
	if etag == "" {
		t.Fatal("a kept contact has an etag, which is how a device knows it is the one it wrote")
	}

	// Listed, with that etag: this is how a device finds what changed.
	listed := here.ask(t, "PROPFIND", fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId),
		propfindETags, "Depth", "1")
	body := text(t, listed)
	if listed.StatusCode != http.StatusMultiStatus || !strings.Contains(body, "ada.vcf") {
		t.Fatalf("the listing has the contact: %d\n%s", listed.StatusCode, body)
	}
	if !strings.Contains(body, strings.Trim(etag, `"`)) {
		t.Fatalf("and its etag:\n%s", body)
	}

	// Read back as a vCard, with what was sent still on it.
	got := here.ask(t, http.MethodGet, where, "")
	card := text(t, got)
	if got.StatusCode != http.StatusOK || !strings.Contains(card, "FN:Ada Lovelace") {
		t.Fatalf("reading it back: %d\n%s", got.StatusCode, card)
	}
	if !strings.Contains(card, "ada@example.com") {
		t.Fatalf("with the address:\n%s", card)
	}

	// Changed, and the etag moves with it.
	changed := strings.Replace(aCard, "Ada Lovelace", "Ada King", 1)
	second := here.ask(t, http.MethodPut, where, changed, "Content-Type", "text/vcard", "If-Match", etag)
	_ = text(t, second)
	if second.StatusCode >= 400 {
		t.Fatalf("a conditional write with the right etag: %d", second.StatusCode)
	}
	if moved := second.Header.Get("ETag"); moved == etag {
		t.Fatal("the etag moves when the card changes")
	}

	// Gone, and no longer listed, which is how a device learns of a
	// deletion without any tombstone to read.
	removed := here.ask(t, http.MethodDelete, where, "")
	_ = text(t, removed)
	if removed.StatusCode >= 400 {
		t.Fatalf("deleting: %d", removed.StatusCode)
	}
	listed = here.ask(t, "PROPFIND", fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId),
		propfindETags, "Depth", "1")
	body = text(t, listed)
	if strings.Contains(body, "ada.vcf") {
		t.Fatalf("a deleted contact stops being listed:\n%s", body)
	}
}

// Two devices editing the same person at once must not silently overwrite one
// another.
func TestAWriteOverSomebodyElsesIsRefused(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)
	first := here.ask(t, http.MethodPut, where, aCard, "Content-Type", "text/vcard")
	_ = text(t, first)

	// A device writing back the version it read, which somebody else has
	// since changed.
	stale := here.ask(t, http.MethodPut, where, aCard, "Content-Type", "text/vcard", "If-Match", `"not-the-one-you-read"`)
	_ = text(t, stale)
	if stale.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("a stale If-Match: %d, wanted 412", stale.StatusCode)
	}

	// A device creating somebody who is already there.
	exists := here.ask(t, http.MethodPut, where, aCard, "Content-Type", "text/vcard", "If-None-Match", "*")
	_ = text(t, exists)
	if exists.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("If-None-Match over an existing contact: %d, wanted 412", exists.StatusCode)
	}

	// And a card too large to keep is refused with the status that makes a
	// client stop resending rather than retry for ever.
	huge := strings.Replace(aCard, "END:VCARD", "NOTE:"+strings.Repeat("x", 1<<21)+"\r\nEND:VCARD", 1)
	big := here.ask(t, http.MethodPut, where, huge, "Content-Type", "text/vcard")
	_ = text(t, big)
	if big.StatusCode != http.StatusInsufficientStorage {
		t.Fatalf("an oversized card: %d, wanted 507", big.StatusCode)
	}
}

// The last segment of a contact's URL is the client's to choose, and clients
// choose differently. iOS and macOS name a card after its UID, which is a
// thirty-six character UUID; a server that only accepted its own
// thirty-two character identifiers refused every contact either of them ever
// made, with a 500 and no explanation.
func TestAClientNamesTheFileAndThisServerTakesIt(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	for _, name := range []string{
		"A1B2C3D4-E5F6-4789-ABCD-0123456789AB", // what iOS uses
		"ada",                                  // short, which some clients use
		strings.Repeat("n", 255),               // the longest that fits
	} {
		// A distinct identifier per card, short whatever the file name is:
		// clients choose the two independently.
		card := strings.Replace(aCard, "urn:uuid:ada", "urn:uuid:"+name[:min(len(name), 30)], 1)
		where := fmt.Sprintf("%s/%s/contacts/%s/%s.vcf", dav.Prefix, here.userId, here.bookId, name)
		put := here.ask(t, http.MethodPut, where, card, "Content-Type", "text/vcard")
		body := text(t, put)
		if put.StatusCode >= 400 {
			t.Errorf("a client naming a card %q: %d %s", name, put.StatusCode, body)
			continue
		}
		got := here.ask(t, http.MethodGet, where, "")
		back := text(t, got)
		if got.StatusCode != http.StatusOK || !strings.Contains(back, "FN:Ada Lovelace") {
			t.Errorf("reading %q back: %d\n%s", name, got.StatusCode, back)
		}
	}

	// And a name this server cannot keep is refused with a reason, rather
	// than becoming a 500 from the column underneath. (A name with a
	// control character in it is refused too, but no test can send one:
	// Go will not build a URL containing one, which is itself most of the
	// protection.)
	tooLong := strings.Repeat("n", 256)
	where := fmt.Sprintf("%s/%s/contacts/%s/%s.vcf", dav.Prefix, here.userId, here.bookId, tooLong)
	answer := here.ask(t, http.MethodPut, where, aCard, "Content-Type", "text/vcard")
	_ = text(t, answer)
	if answer.StatusCode != http.StatusBadRequest {
		t.Errorf("a name of %d characters: %d, wanted 400", len(tooLong), answer.StatusCode)
	}
}

// A card whose identifier belongs to a contact kept under another name is
// refused, not silently landed on top of it.
//
// Merging them was the first attempt. The conditional headers had already
// been judged against the path the client asked for, so a write saying "only
// if this is new" passed -- the path was new -- and then replaced a different
// contact wholesale, losing everything only that card had.
func TestACardCannotTakeOverAnotherContact(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	first := fmt.Sprintf("%s/%s/contacts/%s/first.vcf", dav.Prefix, here.userId, here.bookId)
	second := fmt.Sprintf("%s/%s/contacts/%s/second.vcf", dav.Prefix, here.userId, here.bookId)

	rich := strings.Replace(aCard, "END:VCARD", "NOTE:everything the phone knew\r\nEND:VCARD", 1)
	put := here.ask(t, http.MethodPut, first, rich, "Content-Type", "text/vcard")
	_ = text(t, put)
	if put.StatusCode >= 400 {
		t.Fatalf("the first contact: %d", put.StatusCode)
	}

	// The same identifier, a different file name, and "only if it is new".
	takeover := here.ask(t, http.MethodPut, second, aCard, "Content-Type", "text/vcard", "If-None-Match", "*")
	_ = text(t, takeover)
	if takeover.StatusCode != http.StatusConflict {
		t.Fatalf("a card claiming another contact's identifier: %d, wanted 409", takeover.StatusCode)
	}

	// And the contact it tried to take over is untouched.
	got := here.ask(t, http.MethodGet, first, "")
	card := text(t, got)
	if !strings.Contains(card, "everything the phone knew") {
		t.Fatalf("the first contact kept what it had:\n%s", card)
	}
}

// A device holding a stale copy must not be able to delete an edit it has
// never seen. There is no tombstone, so a wrong delete cannot be undone.
func TestADeleteCanBeConditional(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)
	put := here.ask(t, http.MethodPut, where, aCard, "Content-Type", "text/vcard")
	_ = text(t, put)

	stale := here.ask(t, http.MethodDelete, where, "", "If-Match", `"a-version-somebody-else-replaced"`)
	_ = text(t, stale)
	if stale.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("deleting a version somebody else has replaced: %d, wanted 412", stale.StatusCode)
	}
	if got := here.ask(t, http.MethodGet, where, ""); got.StatusCode != http.StatusOK {
		t.Fatalf("and the contact is still there: %d", got.StatusCode)
	} else {
		_ = text(t, got)
	}

	// With the version it really has, it goes.
	current := here.ask(t, http.MethodGet, where, "")
	etag := current.Header.Get("ETag")
	_ = text(t, current)
	removed := here.ask(t, http.MethodDelete, where, "", "If-Match", etag)
	_ = text(t, removed)
	if removed.StatusCode >= 400 {
		t.Fatalf("deleting the version it has: %d", removed.StatusCode)
	}
}

// What a listing says a card's version is has to be what a fetch returns, and
// the body has to be as long as the server said it would be.
func TestWhatIsFetchedIsWhatWasPromised(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	// A card with a quoted parameter, which used to be re-encoded into
	// something a byte longer than the length declared for it, so the body
	// arrived with its last line cut off.
	awkward := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:ada\r\nFN:Ada Lovelace\r\n" +
		"EMAIL;TYPE=\"work;main\":ada@example.com\r\nEND:VCARD\r\n"
	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)
	put := here.ask(t, http.MethodPut, where, awkward, "Content-Type", "text/vcard")
	_ = text(t, put)

	got := here.ask(t, http.MethodGet, where, "")
	card := text(t, got)
	if declared := got.Header.Get("Content-Length"); declared != fmt.Sprint(len(card)) {
		t.Fatalf("declared %s bytes and sent %d", declared, len(card))
	}
	if !strings.HasSuffix(card, "END:VCARD\r\n") {
		t.Fatalf("the card arrives whole:\n%q", card)
	}
	if !strings.Contains(card, `TYPE="work;main"`) {
		t.Fatalf("with its parameter intact:\n%s", card)
	}
}

// A request body is bounded before anything reads it, because the protocol
// library parses a whole card into memory before any size is looked at.
func TestAHugeBodyIsRefusedBeforeItIsRead(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)
	huge := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:u\r\nFN:A\r\nNOTE:" + strings.Repeat("x", 32<<20) + "\r\nEND:VCARD\r\n"
	answer := here.ask(t, http.MethodPut, where, huge, "Content-Type", "text/vcard")
	_ = text(t, answer)
	if answer.StatusCode < 400 {
		t.Fatalf("a 32 megabyte card was accepted: %d", answer.StatusCode)
	}
}

// Two people's clients may choose the same file name, and neither may learn
// anything about the other from trying.
func TestTwoPeopleMayUseTheSameName(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	// The stranger's own book, made directly; they have no app password in
	// this world, so the check is that the name does not collide.
	var strangerBook string
	dbtest.RunTransactionOn(t, here.database, func(tx db.Transaction) {
		book, err := tx.CreateAddressBook(&models.AddressBook{UserID: here.other, Name: "Contacts"})
		if err != nil {
			t.Fatalf("CreateAddressBook: %s", err)
		}
		strangerBook = book.ID
		if _, err := tx.PutContact(&models.Contact{
			AddressBookID: book.ID, ID: "contact1", UID: "urn:uuid:theirs",
			ETag: "e", Card: aCard, Name: "Theirs",
		}); err != nil {
			t.Fatalf("PutContact: %s", err)
		}
	})

	// The same file name, in this person's own book, must simply work.
	where := fmt.Sprintf("%s/%s/contacts/%s/contact1.vcf", dav.Prefix, here.userId, here.bookId)
	put := here.ask(t, http.MethodPut, where, aCard, "Content-Type", "text/vcard")
	body := text(t, put)
	if put.StatusCode >= 400 {
		t.Fatalf("a name another account already uses: %d %s", put.StatusCode, body)
	}

	// And the stranger's contact is untouched.
	dbtest.RunTransactionOn(t, here.database, func(tx db.Transaction) {
		theirs, err := tx.GetContact(strangerBook, "contact1")
		if err != nil || theirs == nil || theirs.Name != "Theirs" {
			t.Fatalf("the other account's contact is untouched: %v %v", theirs, err)
		}
	})
}

// A multiget names its own hrefs, which do not pass the check in the router.
func TestAMultigetCannotReachAnotherAccount(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	var strangerBook string
	dbtest.RunTransactionOn(t, here.database, func(tx db.Transaction) {
		book, err := tx.CreateAddressBook(&models.AddressBook{UserID: here.other, Name: "Contacts"})
		if err != nil {
			t.Fatalf("CreateAddressBook: %s", err)
		}
		strangerBook = book.ID
		if _, err := tx.PutContact(&models.Contact{
			AddressBookID: book.ID, ID: "secret", UID: "urn:uuid:theirs",
			ETag: "e", Card: aCard, Name: "Theirs",
		}); err != nil {
			t.Fatalf("PutContact: %s", err)
		}
	})

	report := fmt.Sprintf(`<?xml version="1.0"?>
<c:addressbook-multiget xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/><c:address-data/></d:prop>
  <d:href>%s/%s/contacts/%s/secret.vcf</d:href>
</c:addressbook-multiget>`, dav.Prefix, here.other, strangerBook)

	answer := here.ask(t, "REPORT",
		fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId),
		report, "Depth", "1")
	body := text(t, answer)
	if strings.Contains(body, "Ada Lovelace") || strings.Contains(body, "BEGIN:VCARD") {
		t.Fatalf("a multiget reached another account's card:\n%s", body)
	}
}

// What a report returns has to be the bytes that are stored, because a phone
// synchronizes by asking for etags and then reporting for the cards that
// changed -- and because it writes back what it was given.
func TestAReportReturnsWhatIsStored(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	awkward := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:ada\r\nFN:Ada Lovelace\r\n" +
		"EMAIL;TYPE=\"work;main\":ada@example.com\r\nNOTE:Call him\\; he knows\r\nEND:VCARD\r\n"
	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)
	put := here.ask(t, http.MethodPut, where, awkward, "Content-Type", "text/vcard")
	_ = text(t, put)
	stored := text(t, here.ask(t, http.MethodGet, where, ""))

	for _, report := range []string{
		fmt.Sprintf(`<?xml version="1.0"?>
<c:addressbook-multiget xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/><c:address-data/></d:prop>
  <d:href>%s</d:href>
</c:addressbook-multiget>`, where),
		`<?xml version="1.0"?>
<c:addressbook-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/><c:address-data/></d:prop>
</c:addressbook-query>`,
	} {
		answer := here.ask(t, "REPORT",
			fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId), report, "Depth", "1")
		body := text(t, answer)
		if answer.StatusCode != http.StatusMultiStatus {
			t.Fatalf("report: %d\n%s", answer.StatusCode, body)
		}
		// The card comes back XML-escaped inside address-data; unescaping
		// the three that matter is enough to compare it.
		carried := strings.NewReplacer("&#xD;", "\r", "&#39;", "'", "&amp;", "&",
			"&lt;", "<", "&gt;", ">", "&#34;", `"`, "&quot;", `"`).Replace(body)
		if !strings.Contains(carried, `EMAIL;TYPE="work;main":ada@example.com`) {
			t.Errorf("a report must not unquote a parameter:\n%s", body)
		}
		if strings.Contains(carried, "EMAIL;TYPE=work;main:") {
			t.Errorf("which is how the address was destroyed:\n%s", body)
		}
		if !strings.Contains(carried, `NOTE:Call him\; he knows`) {
			t.Errorf("and must not change the escaping of a note:\n%s", body)
		}
	}
	if !strings.Contains(stored, `EMAIL;TYPE="work;main"`) {
		t.Fatalf("and what is stored is that too:\n%s", stored)
	}
}

// A note keeps its semicolon through a whole synchronization cycle: a phone
// writes it, reads it back, and writes back what it read.
func TestASemicolonSurvivesASyncCycle(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)
	card := "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:urn:uuid:ada\r\nFN:Ada\r\n" +
		"NOTE:call him\\; he knows\r\nEND:VCARD\r\n"
	for round := 0; round < 3; round++ {
		put := here.ask(t, http.MethodPut, where, card, "Content-Type", "text/vcard")
		_ = text(t, put)
		if put.StatusCode >= 400 {
			t.Fatalf("round %d: %d", round, put.StatusCode)
		}
		card = text(t, here.ask(t, http.MethodGet, where, ""))
		if strings.Contains(card, `\\;`) {
			t.Fatalf("round %d gained a backslash:\n%s", round, card)
		}
		if !strings.Contains(card, `NOTE:call him\; he knows`) {
			t.Fatalf("round %d changed the note:\n%s", round, card)
		}
	}
}

// A parameter cannot carry a newline into the card, because everything after
// it would become a property of its own.
func TestAParameterCannotInjectAProperty(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)
	card := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:ada\r\nFN:Ada\r\n" +
		"EMAIL;TYPE=home\\nX-EVIL:injected:ada@example.com\r\nEND:VCARD\r\n"
	put := here.ask(t, http.MethodPut, where, card, "Content-Type", "text/vcard")
	_ = text(t, put)
	if put.StatusCode >= 400 {
		t.Fatalf("put: %d", put.StatusCode)
	}
	back := text(t, here.ask(t, http.MethodGet, where, ""))
	if strings.Contains(back, "\nX-EVIL:") {
		t.Fatalf("a property was injected:\n%s", back)
	}
	// And the address it was hidden in survives.
	if !strings.Contains(back, "ada@example.com") {
		t.Fatalf("the address survives:\n%s", back)
	}
}

// Changing a card's identifier to one already kept here is the same conflict
// as creating it that way, and has to say so rather than failing opaquely.
func TestChangingAnIdentifierToOneAlreadyHeldIsAConflict(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	one := fmt.Sprintf("%s/%s/contacts/%s/one.vcf", dav.Prefix, here.userId, here.bookId)
	two := fmt.Sprintf("%s/%s/contacts/%s/two.vcf", dav.Prefix, here.userId, here.bookId)
	_ = text(t, here.ask(t, http.MethodPut, one,
		strings.Replace(aCard, "urn:uuid:ada", "urn:uuid:one", 1), "Content-Type", "text/vcard"))
	_ = text(t, here.ask(t, http.MethodPut, two,
		strings.Replace(aCard, "urn:uuid:ada", "urn:uuid:two", 1), "Content-Type", "text/vcard"))

	// A client that has merged two people and rewrites one card in place.
	answer := here.ask(t, http.MethodPut, two,
		strings.Replace(aCard, "urn:uuid:ada", "urn:uuid:one", 1), "Content-Type", "text/vcard")
	_ = text(t, answer)
	if answer.StatusCode != http.StatusConflict {
		t.Fatalf("rewriting a card to an identifier already held: %d, wanted 409", answer.StatusCode)
	}
}

// A client sends back the href a listing gave it, and a listing is a URL: a
// contact whose name needs escaping must be fetchable by the name it was
// listed under.
func TestAnHrefSurvivesBeingListedAndSentBack(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	name := "ada k"
	where := fmt.Sprintf("%s/%s/contacts/%s/%s.vcf", dav.Prefix, here.userId, here.bookId, name)
	put := here.ask(t, http.MethodPut, where, aCard, "Content-Type", "text/vcard")
	_ = text(t, put)
	if put.StatusCode >= 400 {
		t.Fatalf("a contact named %q: %d", name, put.StatusCode)
	}

	listed := text(t, here.ask(t, "PROPFIND",
		fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId), propfindETags, "Depth", "1"))
	found := regexp.MustCompile(`<href[^>]*>([^<]*\.vcf)</href>`).FindStringSubmatch(listed)
	if found == nil {
		t.Fatalf("the contact is listed:\n%s", listed)
	}
	href := found[1]
	if !strings.Contains(href, "%20") {
		t.Fatalf("a space in a name is escaped in the href: %q", href)
	}

	// Exactly what the listing said, handed straight back.
	report := fmt.Sprintf(`<?xml version="1.0"?>
<c:addressbook-multiget xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/><c:address-data/></d:prop>
  <d:href>%s</d:href>
</c:addressbook-multiget>`, href)
	answer := here.ask(t, "REPORT",
		fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId), report, "Depth", "1")
	body := text(t, answer)
	if !strings.Contains(body, "BEGIN:VCARD") {
		t.Fatalf("a multiget of the href that was listed must find the card:\n%s", body)
	}
	if strings.Contains(body, "HTTP/1.1 404") {
		t.Fatalf("and must not answer not-found:\n%s", body)
	}
}

// A filtered query answers with what matches, not with the whole book.
func TestAQueryAnswersWithWhatMatches(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	for name, who := range map[string]string{"ada": "Ada Lovelace", "grace": "Grace Hopper"} {
		card := strings.Replace(strings.Replace(aCard, "Ada Lovelace", who, 1), "urn:uuid:ada", "urn:uuid:"+name, 1)
		_ = text(t, here.ask(t, http.MethodPut,
			fmt.Sprintf("%s/%s/contacts/%s/%s.vcf", dav.Prefix, here.userId, here.bookId, name),
			card, "Content-Type", "text/vcard"))
	}

	query := `<?xml version="1.0"?>
<c:addressbook-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/><c:address-data/></d:prop>
  <c:filter>
    <c:prop-filter name="FN"><c:text-match>Hopper</c:text-match></c:prop-filter>
  </c:filter>
</c:addressbook-query>`
	body := text(t, here.ask(t, "REPORT",
		fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId), query, "Depth", "1"))
	if !strings.Contains(body, "Grace Hopper") {
		t.Fatalf("the match is there:\n%s", body)
	}
	if strings.Contains(body, "Ada Lovelace") {
		t.Fatalf("and nothing else is:\n%s", body)
	}

	// No filter still means everybody, which is how a client asks for the
	// whole book.
	all := text(t, here.ask(t, "REPORT",
		fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId),
		`<?xml version="1.0"?><c:addressbook-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/></d:prop></c:addressbook-query>`, "Depth", "1"))
	if !strings.Contains(all, "ada.vcf") || !strings.Contains(all, "grace.vcf") {
		t.Fatalf("an unfiltered query is the whole book:\n%s", all)
	}
}

// What a listing says a card's length is has to be the length of the card.
func TestTheAdvertisedLengthIsTheCardsLength(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	card := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:ada\r\nFN:Ada\r\n" +
		"NOTE:call him\\; he knows\\; twice\r\nEND:VCARD\r\n"
	where := fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId)
	_ = text(t, here.ask(t, http.MethodPut, where, card, "Content-Type", "text/vcard"))
	stored := text(t, here.ask(t, http.MethodGet, where, ""))

	body := text(t, here.ask(t, "PROPFIND",
		fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId),
		`<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:getcontentlength/></d:prop></d:propfind>`,
		"Depth", "1"))
	found := regexp.MustCompile(`<getcontentlength[^>]*>(\d+)</getcontentlength>`).FindStringSubmatch(body)
	if found == nil {
		t.Fatalf("a length is advertised:\n%s", body)
	}
	if found[1] != fmt.Sprint(len(stored)) {
		t.Fatalf("advertised %s, the card is %d bytes", found[1], len(stored))
	}
}

// Searching is case-insensitive, as the protocol's default collation says and
// as the dashboard's own search is. Two doors into one address book must not
// disagree about whether "hopper" finds Grace Hopper.
func TestSearchingDoesNotCareAboutCase(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	_ = text(t, here.ask(t, http.MethodPut,
		fmt.Sprintf("%s/%s/contacts/%s/grace.vcf", dav.Prefix, here.userId, here.bookId),
		strings.Replace(aCard, "Ada Lovelace", "Grace Hopper", 1), "Content-Type", "text/vcard"))

	for _, wanted := range []string{"Hopper", "hopper", "HOPPER", "grace"} {
		query := fmt.Sprintf(`<?xml version="1.0"?>
<c:addressbook-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/></d:prop>
  <c:filter><c:prop-filter name="FN"><c:text-match>%s</c:text-match></c:prop-filter></c:filter>
</c:addressbook-query>`, wanted)
		body := text(t, here.ask(t, "REPORT",
			fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId), query, "Depth", "1"))
		if !strings.Contains(body, "grace.vcf") {
			t.Errorf("searching for %q found nothing:\n%s", wanted, body)
		}
	}
	// And something that is not there is still not there.
	missing := fmt.Sprintf(`<?xml version="1.0"?>
<c:addressbook-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/></d:prop>
  <c:filter><c:prop-filter name="FN"><c:text-match>%s</c:text-match></c:prop-filter></c:filter>
</c:addressbook-query>`, "nobody at all")
	body := text(t, here.ask(t, "REPORT",
		fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId), missing, "Depth", "1"))
	if strings.Contains(body, "grace.vcf") {
		t.Errorf("a search for nobody found somebody:\n%s", body)
	}
}

// A filter this server cannot carry out is a bad request, not an empty
// address book: a client enumerating with a query would read empty as
// everybody having been deleted.
func TestAFilterThisServerCannotCarryOutIsRefused(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	_ = text(t, here.ask(t, http.MethodPut,
		fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId),
		aCard, "Content-Type", "text/vcard"))

	for _, bad := range []string{
		`<c:prop-filter name="FN"><c:text-match match-type="fuzzy">Ada</c:text-match></c:prop-filter>`,
		`<c:prop-filter name="FN" test="someof"><c:text-match>Ada</c:text-match></c:prop-filter>`,
		`<c:prop-filter name="FN"><c:text-match collation="i;octet">Ada</c:text-match></c:prop-filter>`,
	} {
		query := fmt.Sprintf(`<?xml version="1.0"?>
<c:addressbook-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/></d:prop><c:filter>%s</c:filter>
</c:addressbook-query>`, bad)
		answer := here.ask(t, "REPORT",
			fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId), query, "Depth", "1")
		_ = text(t, answer)
		if answer.StatusCode != http.StatusBadRequest {
			t.Errorf("a filter this server cannot carry out: %d, wanted 400\n%s", answer.StatusCode, bad)
		}
	}
}

// A client that says how many it will take gets that many.
func TestAQueryHonoursTheLimitAClientAsksFor(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	for _, name := range []string{"one", "two", "three"} {
		card := strings.Replace(aCard, "urn:uuid:ada", "urn:uuid:"+name, 1)
		_ = text(t, here.ask(t, http.MethodPut,
			fmt.Sprintf("%s/%s/contacts/%s/%s.vcf", dav.Prefix, here.userId, here.bookId, name),
			card, "Content-Type", "text/vcard"))
	}
	query := `<?xml version="1.0"?>
<c:addressbook-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">
  <d:prop><d:getetag/></d:prop>
  <c:filter><c:prop-filter name="FN"><c:text-match>Ada</c:text-match></c:prop-filter></c:filter>
  <c:limit><c:nresults>2</c:nresults></c:limit>
</c:addressbook-query>`
	body := text(t, here.ask(t, "REPORT",
		fmt.Sprintf("%s/%s/contacts/%s/", dav.Prefix, here.userId, here.bookId), query, "Depth", "1"))
	if got := strings.Count(body, ".vcf"); got != 2 {
		t.Fatalf("asked for two, got %d:\n%s", got, body)
	}
}

// A fetch without the .vcf resolves to the same contact, and must be served
// the same way: from storage, with a length that matches.
func TestAFetchWithoutTheSuffixIsServedFromStorageToo(t *testing.T) {
	here, done := newWorld(t)
	defer done()

	awkward := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:ada\r\nFN:Ada\r\n" +
		"EMAIL;TYPE=\"work;main\":ada@example.com\r\nEND:VCARD\r\n"
	_ = text(t, here.ask(t, http.MethodPut,
		fmt.Sprintf("%s/%s/contacts/%s/ada.vcf", dav.Prefix, here.userId, here.bookId),
		awkward, "Content-Type", "text/vcard"))

	got := here.ask(t, http.MethodGet,
		fmt.Sprintf("%s/%s/contacts/%s/ada", dav.Prefix, here.userId, here.bookId), "")
	card := text(t, got)
	if got.StatusCode != http.StatusOK {
		t.Fatalf("a fetch without the suffix: %d", got.StatusCode)
	}
	if declared := got.Header.Get("Content-Length"); declared != fmt.Sprint(len(card)) {
		t.Fatalf("declared %s bytes and sent %d", declared, len(card))
	}
	if !strings.Contains(card, `TYPE="work;main"`) {
		t.Fatalf("and served the stored bytes:\n%s", card)
	}
}
