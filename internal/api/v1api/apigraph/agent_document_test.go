package apigraph

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

// A picture a record came with is a document like any other -- read by
// the night, quoted as evidence on a page -- and until this there was no
// way for a browser to see the thing itself. It is served to the person
// whose archive it is, shown in the page when it is a picture and handed
// over as a file when it is not, and it is nobody else's to fetch.
func TestAnIndexedFileIsServedToItsOwnerAndToNobodyElse(test *testing.T) {
	test.Parallel()
	database, release := dbtest.AcquireDatabase(test)
	defer release()

	files, err := storage.Open(&storage.Settings{Directory: test.TempDir()})
	if err != nil {
		test.Fatalf("storage.Open: %s", err)
	}
	defer func() {
		_ = files.Close()
	}()
	const picture = "\x89PNG\r\n\x1a\nthe container is empty"
	const key = "e3b0c44298fc1c149afbf4c8996fb924"
	if err := files.PutFile(context.Background(), key, []byte(picture)); err != nil {
		test.Fatalf("PutFile: %s", err)
	}
	const document = "%PDF-1.7\nthe report is empty"
	const reportFile = "0123456789abcdef0123456789abcdef"
	if err := files.PutFile(context.Background(), reportFile, []byte(document)); err != nil {
		test.Fatalf("PutFile: %s", err)
	}

	var screenshot, report, unkept *models.AgentDocument
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		owner, ownersAgent, source := graphtest.AnAgentWithASource(test, tx, "file-owner", "Alice Example")
		grantAgentUse(test, tx, owner)
		screenshot = graphtest.AnAttachment(test, tx, ownersAgent, source, "cell-stopped.png", key, map[string]any{
			"contentType": "image/png", "channel": "#support", "thread": "the cell stopped again",
		})
		report = graphtest.AnAttachment(test, tx, ownersAgent, source, "shift-report.pdf", reportFile, map[string]any{
			"contentType": "application/pdf",
		})
		// Filed while the machine was busy: the row is there and the
		// bytes are not, which the next pass of the source puts right.
		unkept = graphtest.AnAttachment(test, tx, ownersAgent, source, "not-fetched.png", "", map[string]any{
			"contentType": "image/png",
		})

		stranger, _, _ := graphtest.AnAgentWithASource(test, tx, "file-stranger", "Carol Example")
		grantAgentUse(test, tx, stranger)
	})

	router := mux.NewRouter()
	resolver := &graph{database: database, storage: files}
	router.Path(api.PathAgentDocumentFile).Methods(http.MethodGet).HandlerFunc(resolver.agentDocumentFileView)

	fetch := func(username, documentId string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, api.AgentDocumentFilePath(documentId), nil)
		if username != "" {
			request.Header.Set(api.AuthenticatedUsernameHeader, username)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}

	// A picture is shown in the page, under the type the source recorded.
	shown := fetch("file-owner", screenshot.ID)
	switch {
	case shown.Code != http.StatusOK:
		test.Fatalf("the owner's own picture answered %d: %s", shown.Code, shown.Body.String())
	case shown.Body.String() != picture:
		test.Errorf("the bytes served are not the bytes stored: %q", shown.Body.String())
	case shown.Header().Get("Content-Type") != "image/png":
		test.Errorf("a picture is served as %q", shown.Header().Get("Content-Type"))
	case shown.Header().Get("Content-Disposition") != `inline; filename="cell-stopped.png"`:
		test.Errorf("a picture is shown rather than saved: %q", shown.Header().Get("Content-Disposition"))
	case shown.Header().Get("X-Content-Type-Options") != "nosniff":
		test.Errorf("the type served is the type meant: %q", shown.Header().Get("X-Content-Type-Options"))
	}

	// A PDF opens in the browser's viewer rather than downloading, framed
	// by nothing but the dashboard.
	opened := fetch("file-owner", report.ID)
	switch {
	case opened.Code != http.StatusOK:
		test.Fatalf("a PDF answered %d", opened.Code)
	case opened.Header().Get("Content-Type") != "application/pdf":
		test.Errorf("a PDF is served as %q", opened.Header().Get("Content-Type"))
	case opened.Header().Get("Content-Disposition") != `inline; filename="shift-report.pdf"`:
		test.Errorf("a PDF is saved rather than shown: %q", opened.Header().Get("Content-Disposition"))
	case opened.Header().Get("Content-Security-Policy") != "frame-ancestors 'self' chrome-extension:":
		test.Errorf("a PDF is served under %q", opened.Header().Get("Content-Security-Policy"))
	}

	// Somebody else's archive is somebody else's, and a caller who is
	// nobody is nobody.
	if theirs := fetch("file-stranger", screenshot.ID); theirs.Code != http.StatusNotFound {
		test.Errorf("another person's file answered %d, want 404", theirs.Code)
	}
	if nobody := fetch("", screenshot.ID); nobody.Code != http.StatusUnauthorized {
		test.Errorf("a caller who is not signed in answered %d, want 401", nobody.Code)
	}
	// A document whose bytes were never kept, and one that does not
	// exist: both are nothing to fetch rather than a failure.
	if missing := fetch("file-owner", unkept.ID); missing.Code != http.StatusNotFound {
		test.Errorf("a document with no file kept for it answered %d, want 404", missing.Code)
	}
	if nothing := fetch("file-owner", "a-document-nobody-has"); nothing.Code != http.StatusNotFound {
		test.Errorf("a document that does not exist answered %d, want 404", nothing.Code)
	}
}

// What the night decided against opening is kept rather than deleted, so
// that a person who disagrees can read the reason. This is the two
// answers the Dreams tab asks for: how many of each source's files became
// what, and which ones it passed over.
func TestTheFilesTheNightDecidedAgainstAreCountedAndListed(test *testing.T) {
	test.Parallel()
	database, release := dbtest.AcquireDatabase(test)
	defer release()

	const reason = "an avatar in a social channel, not worth opening"
	var owner, stranger *models.User
	var source *models.AgentKnowledgeSource
	var avatar *models.AgentDocument
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		var ownersAgent *models.Agent
		owner, ownersAgent, source = graphtest.AnAgentWithASource(test, tx, "declined-owner", "Alice Example")
		avatar = graphtest.AnAttachment(test, tx, ownersAgent, source, "avatar.png", "hash-of-the-avatar", map[string]any{
			"contentType": "image/png", "channel": "#random", "thread": "hello",
		})
		waiting := graphtest.AnAttachment(test, tx, ownersAgent, source, "cell-stopped.png", "hash-of-the-screenshot", map[string]any{
			"contentType": "image/png",
		})
		read := graphtest.AnAttachment(test, tx, ownersAgent, source, "dashboard.png", "hash-of-the-dashboard", map[string]any{
			"contentType": "image/png",
		})
		// What the night opened and made text of is a document like any
		// other from there on: it has passages.
		if err := tx.ReplaceAgentChunks(read, []*models.AgentChunk{
			{Text: "The status reads Container is empty.", Segmented: true},
		}); err != nil {
			test.Fatalf("ReplaceAgentChunks: %s", err)
		}
		if err := tx.MarkAgentDocumentsDeclined([]string{avatar.ID}, reason, time.Now()); err != nil {
			test.Fatalf("MarkAgentDocumentsDeclined: %s", err)
		}
		if waiting.ID == "" {
			test.Fatal("the waiting file was not filed")
		}
		stranger, _, _ = graphtest.AnAgentWithASource(test, tx, "declined-stranger", "Carol Example")
	})

	resolver := &graph{database: database}
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), graphtest.AsAgentPerson(owner)), tx)

		counted, err := resolver.ListAgentSourceAttachments(ctx)
		if err != nil {
			test.Fatalf("ListAgentSourceAttachments: %s", err)
		}
		if len(counted) != 1 || counted[0].SourceID != source.ID {
			test.Fatalf("one source carried files, and the answer is %+v", counted)
		}
		if counted[0].Undecided != 1 || counted[0].Declined != 1 || counted[0].Described != 1 {
			test.Errorf("one file of each of the three, and the answer is %+v", counted[0])
		}

		listed, err := resolver.ListAgentDeclinedAttachments(ctx, ListAgentDeclinedAttachmentsArguments{SourceID: source.ID})
		if err != nil {
			test.Fatalf("ListAgentDeclinedAttachments: %s", err)
		}
		if len(listed) != 1 || listed[0].DocumentID != avatar.ID {
			test.Fatalf("the one file it decided against is %+v", listed)
		}
		switch {
		case listed[0].Declined != reason:
			test.Errorf("the row says why it was passed over: %q", listed[0].Declined)
		case listed[0].Name != "avatar.png":
			test.Errorf("the row names the file: %q", listed[0].Name)
		case listed[0].Channel != "#random":
			test.Errorf("the row says where it came from: %+v", listed[0])
		case listed[0].Path != api.AgentDocumentFilePath(avatar.ID):
			test.Errorf("the row can be opened, at %q", listed[0].Path)
		}

		// Somebody else's source is somebody else's: they are told it is
		// not there, and their own agent has nothing of this one's.
		strangersContext := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), graphtest.AsAgentPerson(stranger)), tx)
		if _, err := resolver.ListAgentDeclinedAttachments(strangersContext, ListAgentDeclinedAttachmentsArguments{
			SourceID: source.ID,
		}); !errors.Is(err, api.ErrNotFound) {
			test.Errorf("another person's source is not theirs to list: %v", err)
		}
		theirs, err := resolver.ListAgentDeclinedAttachments(strangersContext, ListAgentDeclinedAttachmentsArguments{})
		if err != nil || len(theirs) != 0 {
			test.Errorf("somebody else's list of declined files is %+v: %v", theirs, err)
		}
	})
}

// --- the setup these three share ---------------------------------------

// grantAgentUse gives a person the permission the file endpoints ask for,
// the way a deployment does: a role in a group they are in.
func grantAgentUse(test *testing.T, tx db.Transaction, person *models.User) {
	test.Helper()
	role, err := tx.CreateRole(&models.Role{
		Name: "Agent " + person.Username, Permissions: []models.Permission{models.PermissionAgentUse},
	})
	if err != nil {
		test.Fatalf("CreateRole: %s", err)
	}
	if _, err := tx.CreateGroup(&models.Group{
		Name: "Group " + person.Username, UserIDs: []string{person.ID}, RoleIDs: []string{role.ID},
	}); err != nil {
		test.Fatalf("CreateGroup: %s", err)
	}
}
