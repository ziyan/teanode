package db_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// knowledgeSource makes an account with an agent and one source to read,
// which is what every test here starts from.
func knowledgeSource(test *testing.T, tx db.Transaction) *models.AgentKnowledgeSource {
	test.Helper()
	owner, err := tx.CreateUser(&models.User{Username: "ziyan-" + time.Now().Format("150405.000000000"), Name: "Ziyan Example"})
	if err != nil {
		test.Fatalf("CreateUser: %s", err)
	}
	agent, err := tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"})
	if err != nil {
		test.Fatalf("CreateAgent: %s", err)
	}
	source, err := tx.PutAgentSource(&models.AgentKnowledgeSource{
		AgentID: agent.ID, Kind: models.SourceArchive, Name: "chat records", Enabled: true,
		Specification: models.AgentKnowledgeSpecification{
			Computer: "laptop", Path: "~/records", Format: models.FormatRecords,
		},
	})
	if err != nil {
		test.Fatalf("PutAgentSource: %s", err)
	}
	return source
}

// knowledgeDocument files one document with one passage under it, so that
// a delete has something to cascade to.
func knowledgeDocument(test *testing.T, tx db.Transaction, source *models.AgentKnowledgeSource, externalId string) *models.AgentDocument {
	test.Helper()
	document, err := tx.PutAgentDocument(&models.AgentDocument{
		AgentID: source.AgentID, SourceID: source.ID, ExternalID: externalId,
		Kind: models.DocumentChat, Title: externalId, Hash: "hash-of-" + externalId,
	})
	if err != nil {
		test.Fatalf("PutAgentDocument %q: %s", externalId, err)
	}
	if err := tx.ReplaceAgentChunks(document, []*models.AgentChunk{
		{Text: "what was said in " + externalId, Segmented: true},
	}); err != nil {
		test.Fatalf("ReplaceAgentChunks %q: %s", externalId, err)
	}
	if err := tx.ReplaceAgentSymbols(source.AgentID, document.ID, []*models.AgentSymbol{
		{AgentID: source.AgentID, DocumentID: document.ID, Symbol: "Talked", Kind: "function", Line: 1},
	}); err != nil {
		test.Fatalf("ReplaceAgentSymbols %q: %s", externalId, err)
	}
	return document
}

// Filing a document says the source still has it, and so does naming it
// afterwards; a name the source never had changes nothing.
func TestADocumentIsSeenWhenItIsFiledAndWhenItIsNamed(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		filed := knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#1")
		if filed.SeenAt == nil {
			test.Fatalf("a document that was just filed was seen")
		}

		later := time.Now().Add(time.Hour).Truncate(time.Microsecond)
		if err := tx.MarkAgentDocumentsSeen(source.ID, []string{
			"posts/dev/general.jsonl#1", "posts/dev/general.jsonl#nothing-here",
		}, later, true); err != nil {
			test.Fatalf("MarkAgentDocumentsSeen: %s", err)
		}
		found, err := tx.GetAgentDocumentByExternal(source.ID, "posts/dev/general.jsonl#1")
		if err != nil || found == nil {
			test.Fatalf("the document after it was named: %v %s", found, err)
		}
		if found.SeenAt == nil || !found.SeenAt.Round(time.Millisecond).Equal(later.Round(time.Millisecond)) {
			test.Fatalf("the document was seen at %v, not %v", found.SeenAt, later)
		}

		// Nothing to say, and nothing said: an empty page of a scan is
		// not an error and is not a reason to write to every row.
		if err := tx.MarkAgentDocumentsSeen(source.ID, nil, later, true); err != nil {
			test.Fatalf("MarkAgentDocumentsSeen with no names: %s", err)
		}
	})
}

// A PDF that came with a record and that nothing was read out of is not
// named as held, so the computer sends it whole and it is filed again once
// something there can read it; a picture with no text is named as held,
// since pictures are read at night, and so is a PDF that was read.
func TestAnUnreadFileIsNotNamedAsHeld(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		put := func(externalId, title, contentType string) *models.AgentDocument {
			document, err := tx.PutAgentDocument(&models.AgentDocument{
				AgentID: source.AgentID, SourceID: source.ID, ExternalID: externalId,
				Kind: models.DocumentAttachment, Title: title, Hash: "hash-of-" + externalId,
				Metadata: map[string]any{"contentType": contentType},
			})
			if err != nil {
				test.Fatalf("PutAgentDocument %q: %s", externalId, err)
			}
			return document
		}
		put("posts/a.jsonl#scan", "receipt.pdf", "application/pdf")
		put("posts/a.jsonl#deck", "slides.pptx", "")
		put("posts/a.jsonl#picture", "screenshot.png", "image/png")
		read := put("posts/a.jsonl#read", "notes.pdf", "application/pdf")
		if err := tx.ReplaceAgentChunks(read, []*models.AgentChunk{{Text: "what the notes say", Segmented: true}}); err != nil {
			test.Fatalf("ReplaceAgentChunks: %s", err)
		}
		knowledgeDocument(test, tx, source, "posts/a.jsonl#1")

		held, err := tx.ListAgentDocumentHashes(source.ID)
		if err != nil {
			test.Fatalf("ListAgentDocumentHashes: %s", err)
		}
		for _, externalId := range []string{"posts/a.jsonl#scan", "posts/a.jsonl#deck"} {
			if _, found := held[externalId]; found {
				test.Errorf("an unread %s is named as held", externalId)
			}
		}
		for _, externalId := range []string{"posts/a.jsonl#picture", "posts/a.jsonl#read", "posts/a.jsonl#1"} {
			if _, found := held[externalId]; !found {
				test.Errorf("%s is not named as held", externalId)
			}
		}
		for externalId, want := range map[string]bool{"posts/a.jsonl#read": true, "posts/a.jsonl#scan": false} {
			document, _ := tx.GetAgentDocumentByExternal(source.ID, externalId)
			if found, err := tx.HasAgentChunks(source.AgentID, document.ID); err != nil || found != want {
				test.Errorf("HasAgentChunks %s: %v %v", externalId, found, err)
			}
		}
	})
}

// A conversation renamed after it was filed takes the new name where it
// is, keeping what the night wrote on it; one whose name did not change
// is not written to.
func TestAnUnchangedDocumentTakesItsNewName(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		renamed := knowledgeDocument(test, tx, source, "sessions/one.jsonl#1")
		kept := knowledgeDocument(test, tx, source, "sessions/two.jsonl#1")
		if err := tx.MarkAgentDocumentsDigested([]string{renamed.ID}, time.Now()); err != nil {
			test.Fatalf("MarkAgentDocumentsDigested: %s", err)
		}

		changed, err := tx.RetitleAgentDocuments(source.ID, []*models.AgentDocument{
			{ExternalID: renamed.ExternalID, Title: "Upload retries", Metadata: map[string]any{"channel": "Upload retries"}},
			{ExternalID: kept.ExternalID, Title: kept.Title, Metadata: map[string]any{"channel": "ignored"}},
			{ExternalID: "sessions/never.jsonl#1", Title: "Nothing here"},
		})
		if err != nil || changed != 1 {
			test.Fatalf("one document was renamed, %d were: %v", changed, err)
		}
		found, err := tx.GetAgentDocumentByExternal(source.ID, renamed.ExternalID)
		if err != nil || found == nil {
			test.Fatalf("GetAgentDocumentByExternal: %v %s", found, err)
		}
		if found.Title != "Upload retries" || found.Metadata["channel"] != "Upload retries" || found.Hash != renamed.Hash {
			test.Fatalf("the renamed document is %+v", found)
		}
		if _, ok := found.Metadata["digested"]; !ok {
			test.Fatalf("the rename took away what the night wrote: %+v", found.Metadata)
		}
		untouched, err := tx.GetAgentDocumentByExternal(source.ID, kept.ExternalID)
		if err != nil || untouched.Metadata["channel"] != nil {
			test.Fatalf("a document whose name did not change was written to: %+v %v", untouched, err)
		}
	})
}

// A pass that walked the whole tree takes away what it did not see, with
// the passages and the symbols under it, and leaves everything it did.
func TestAPassRemovesTheDocumentsItHasNotSeen(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		gone := knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#1")
		kept := knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#2")

		// The pass begins after both were filed, and names one of them.
		startedPass := time.Now().Add(time.Minute)
		if err := tx.MarkAgentDocumentsSeen(source.ID, []string{kept.ExternalID}, startedPass.Add(time.Minute), true); err != nil {
			test.Fatalf("MarkAgentDocumentsSeen: %s", err)
		}
		removed, err := tx.DeleteAgentDocumentsUnseen(source.ID, startedPass, false, true)
		if err != nil {
			test.Fatalf("DeleteAgentDocumentsUnseen: %s", err)
		}
		if removed != 1 {
			test.Fatalf("one document was not seen, %d went", removed)
		}

		missing, err := tx.GetAgentDocument(source.AgentID, gone.ID)
		if err != nil || missing != nil {
			test.Fatalf("the document the pass did not see is still here: %v %s", missing, err)
		}
		chunks, err := tx.ListAgentChunks(source.AgentID, gone.ID)
		if err != nil || len(chunks) != 0 {
			test.Fatalf("its passages went with it: %d %s", len(chunks), err)
		}
		symbols, err := tx.LookupAgentSymbols(source.AgentID, []string{"Talked"}, 10)
		if err != nil {
			test.Fatalf("LookupAgentSymbols: %s", err)
		}
		for _, symbol := range symbols {
			if symbol.DocumentID == gone.ID {
				test.Fatalf("a symbol of the document that went is still here")
			}
		}

		still, err := tx.GetAgentDocument(source.AgentID, kept.ID)
		if err != nil || still == nil {
			test.Fatalf("the document the pass saw was taken away: %v %s", still, err)
		}
		if remaining, err := tx.ListAgentChunks(source.AgentID, kept.ID); err != nil || len(remaining) != 1 {
			test.Fatalf("its passage was taken away: %d %s", len(remaining), err)
		}

		// A second sweep of the same pass finds nothing left to do.
		again, err := tx.DeleteAgentDocumentsUnseen(source.ID, startedPass, false, true)
		if err != nil || again != 0 {
			test.Fatalf("the sweep took something the second time: %d %s", again, err)
		}
	})
}

// A pass that began before the documents were filed takes nothing, which
// is what makes the first pass after the upgrade harmless, and a sweep
// without a time takes nothing at all.
func TestAnUnseenSweepTakesNothingFiledAfterItBegan(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#1")
		knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#2")

		removed, err := tx.DeleteAgentDocumentsUnseen(source.ID, time.Now().Add(-time.Hour), false, true)
		if err != nil {
			test.Fatalf("DeleteAgentDocumentsUnseen: %s", err)
		}
		if removed != 0 {
			test.Fatalf("a pass that began an hour ago took %d document(s) filed since", removed)
		}
		if removed, err := tx.DeleteAgentDocumentsUnseen(source.ID, time.Time{}, false, true); err != nil || removed != 0 {
			test.Fatalf("a sweep with no time took %d document(s): %s", removed, err)
		}

		documents, _, err := tx.CountAgentKnowledge(source.AgentID, source.ID)
		if err != nil || documents != 2 {
			test.Fatalf("the source still has both: %d %s", documents, err)
		}
	})
}

// A file nothing can read yet is neither waiting nor read. An attachment
// arrives with its bytes and no text, and counting it as waiting would
// promise a night that will never come for it, while counting it as read
// would say a source of screenshots had been read when none of it had.
func TestCountingWhatIsReadKeepsUnreadableFilesApart(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		source := knowledgeSource(t, tx)
		page, err := tx.PutAgentDocument(&models.AgentDocument{
			AgentID: source.AgentID, SourceID: source.ID, ExternalID: "pages.jsonl#page:1",
			Kind: models.DocumentPage, Title: "Runbook", Hash: "hash-of-the-runbook",
		})
		if err != nil {
			t.Fatalf("PutAgentDocument: %s", err)
		}
		if err := tx.ReplaceAgentChunks(page, []*models.AgentChunk{
			{Text: "Restart the consumer first.", Segmented: true},
		}); err != nil {
			t.Fatalf("ReplaceAgentChunks: %s", err)
		}

		attachment, err := tx.PutAgentDocument(&models.AgentDocument{
			AgentID: source.AgentID, SourceID: source.ID,
			ExternalID: "posts.jsonl#" + strings.Repeat("a", 64),
			Kind:       models.DocumentAttachment, Title: "shot.png",
			Hash: strings.Repeat("a", 64), Bytes: 4096, StorageKey: strings.Repeat("a", 64),
		})
		if err != nil {
			t.Fatalf("PutAgentDocument: %s", err)
		}

		counts, err := tx.CountAgentDocumentsReading(source.AgentID, []string{"ziyan"})
		if err != nil {
			t.Fatalf("CountAgentDocumentsReading: %s", err)
		}
		if counts.Undecided != 1 {
			t.Fatalf("%d files nothing can read yet", counts.Undecided)
		}
		if counts.Waiting != 1 || counts.Read != 0 {
			t.Fatalf("%d waiting and %d read beside it", counts.Waiting, counts.Read)
		}
		if counts.Declined != 0 || counts.Described != 0 {
			t.Fatalf("and nothing decided about yet: %d declined, %d described", counts.Declined, counts.Described)
		}

		// And once something has made text of it, it is a document like
		// any other: waiting, then read, and counted as one of the files
		// the agent opened and read.
		if err := tx.ReplaceAgentChunks(attachment, []*models.AgentChunk{
			{Text: "a terminal showing: Container is empty", Segmented: true},
		}); err != nil {
			t.Fatalf("ReplaceAgentChunks: %s", err)
		}
		counts, err = tx.CountAgentDocumentsReading(source.AgentID, []string{"ziyan"})
		if err != nil {
			t.Fatalf("CountAgentDocumentsReading: %s", err)
		}
		if counts.Undecided != 0 || counts.Waiting != 2 || counts.Read != 0 {
			t.Fatalf("%d unreadable, %d waiting, %d read once it had text",
				counts.Undecided, counts.Waiting, counts.Read)
		}
		if counts.Described != 1 {
			t.Fatalf("%d files opened and read", counts.Described)
		}
		if err := tx.MarkAgentDocumentsDigested([]string{attachment.ID}, time.Now()); err != nil {
			t.Fatalf("MarkAgentDocumentsDigested: %s", err)
		}
		if counts, err = tx.CountAgentDocumentsReading(source.AgentID, []string{"ziyan"}); err != nil || counts.Read != 1 {
			t.Fatalf("%d read after the night read it: %v", counts.Read, err)
		}
	})
}

// A file the night decided against is neither waiting, nor read, nor
// still waiting for something that can read it.
//
// It is the fourth state, and it has to be its own: counted as waiting it
// is work that never moves, counted as read it is a lie, and counted with
// the ones nothing can read yet it says a reader is still owed for a file
// the agent has already decided about.
func TestAFileTheNightDeclinedIsCountedApartFromTheRest(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		source := knowledgeSource(t, tx)
		attachment, err := tx.PutAgentDocument(&models.AgentDocument{
			AgentID: source.AgentID, SourceID: source.ID,
			ExternalID: "posts.jsonl#" + strings.Repeat("d", 64),
			Kind:       models.DocumentAttachment, Title: "avatar.png",
			Hash: strings.Repeat("d", 64), Bytes: 3100, StorageKey: strings.Repeat("d", 64),
		})
		if err != nil {
			t.Fatalf("PutAgentDocument: %s", err)
		}

		waiting, err := tx.ListAgentAttachmentsToDecide(source.AgentID, 10)
		if err != nil {
			t.Fatalf("ListAgentAttachmentsToDecide: %s", err)
		}
		if len(waiting) != 1 || waiting[0].ID != attachment.ID {
			t.Fatalf("the file waits for a decision: %d offered", len(waiting))
		}

		const reason = "an avatar in a social channel, too small to hold readable text"
		if err := tx.MarkAgentDocumentsDeclined([]string{attachment.ID}, reason, time.Now()); err != nil {
			t.Fatalf("MarkAgentDocumentsDeclined: %s", err)
		}

		// Not offered again: the decision was paid for once.
		waiting, err = tx.ListAgentAttachmentsToDecide(source.AgentID, 10)
		if err != nil {
			t.Fatalf("ListAgentAttachmentsToDecide: %s", err)
		}
		if len(waiting) != 0 {
			t.Fatalf("a file that was decided about is not offered again: %d offered", len(waiting))
		}

		// The reason is on the row, in words, so a person can disagree.
		found, err := tx.GetAgentDocument(source.AgentID, attachment.ID)
		if err != nil {
			t.Fatalf("GetAgentDocument: %s", err)
		}
		if found.Declined() != reason {
			t.Fatalf("the row says why: %q", found.Declined())
		}

		counts, err := tx.CountAgentDocumentsReading(source.AgentID, []string{"ziyan"})
		if err != nil {
			t.Fatalf("CountAgentDocumentsReading: %s", err)
		}
		if counts.Declined != 1 {
			t.Fatalf("%d declined", counts.Declined)
		}
		if counts.Undecided != 0 || counts.Waiting != 0 || counts.Read != 0 || counts.Described != 0 {
			t.Fatalf("and nothing else: %d undecided, %d waiting, %d read, %d described",
				counts.Undecided, counts.Waiting, counts.Read, counts.Described)
		}

		// And it is still not something a night would read, because
		// nothing has read it.
		documents, backlog, err := tx.ListAgentDocumentsToDigest(source.AgentID, []string{"ziyan"}, 10)
		if err != nil {
			t.Fatalf("ListAgentDocumentsToDigest: %s", err)
		}
		if len(documents) != 0 || backlog != 0 {
			t.Fatalf("a declined file is not read either: %d offered, %d waiting", len(documents), backlog)
		}
	})
}

// A file whose bytes never arrived is not put to a model.
//
// The decision costs money and is made about a file that can then be
// opened; a document filed while the person's machine was busy has no key
// yet, and the next pass of its source fills one in.
func TestAFileWithNoBytesIsNotOfferedForADecision(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		source := knowledgeSource(t, tx)
		if _, err := tx.PutAgentDocument(&models.AgentDocument{
			AgentID: source.AgentID, SourceID: source.ID,
			ExternalID: "posts.jsonl#" + strings.Repeat("e", 64),
			Kind:       models.DocumentAttachment, Title: "shot.png",
			Hash: strings.Repeat("e", 64), Bytes: 40960,
		}); err != nil {
			t.Fatalf("PutAgentDocument: %s", err)
		}
		waiting, err := tx.ListAgentAttachmentsToDecide(source.AgentID, 10)
		if err != nil {
			t.Fatalf("ListAgentAttachmentsToDecide: %s", err)
		}
		if len(waiting) != 0 {
			t.Fatalf("a file with no stored bytes is not offered: %d offered", len(waiting))
		}
	})
}

// The bytes of a hash this agent already holds are not fetched again: the
// same picture pasted into four threads is one object in the store, and
// the key on any document that has it is the answer for all of them.
func TestTheKeyAnAttachmentsBytesAreKeptUnderIsFoundByItsHash(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		source := knowledgeSource(t, tx)
		hash := strings.Repeat("b", 64)
		if key, err := tx.AgentDocumentStorageKey(source.AgentID, hash); err != nil || key != "" {
			t.Fatalf("nothing holds it yet: %q %v", key, err)
		}

		// A document filed without its bytes -- the computer was busy --
		// is not an answer either, or the next pass would never fetch
		// them.
		if _, err := tx.PutAgentDocument(&models.AgentDocument{
			AgentID: source.AgentID, SourceID: source.ID, ExternalID: "one.jsonl#" + hash,
			Kind: models.DocumentAttachment, Title: "shot.png", Hash: hash,
		}); err != nil {
			t.Fatalf("PutAgentDocument: %s", err)
		}
		if key, err := tx.AgentDocumentStorageKey(source.AgentID, hash); err != nil || key != "" {
			t.Fatalf("a document with no key answered %q: %v", key, err)
		}

		if _, err := tx.PutAgentDocument(&models.AgentDocument{
			AgentID: source.AgentID, SourceID: source.ID, ExternalID: "two.jsonl#" + hash,
			Kind: models.DocumentAttachment, Title: "shot.png", Hash: hash, StorageKey: hash,
		}); err != nil {
			t.Fatalf("PutAgentDocument: %s", err)
		}
		if key, err := tx.AgentDocumentStorageKey(source.AgentID, hash); err != nil || key != hash {
			t.Fatalf("the key of the one that has it: %q %v", key, err)
		}
		if key, err := tx.AgentDocumentStorageKey(source.AgentID, strings.Repeat("c", 64)); err != nil || key != "" {
			t.Fatalf("a hash nothing holds: %q %v", key, err)
		}
	})
}

// A file nothing has read yet is not offered to a night.
//
// An attachment is filed before anything can read it, which is the point
// of keeping its bytes: the picture is there, waiting for something that
// can look at it. A night handed one would show the model a heading and
// silence, learn nothing from it, and mark it read -- and read is the one
// state it must not reach without having been read, because nothing goes
// back for it afterwards. It becomes eligible the moment it has passages.
func TestAFileNothingHasReadYetIsNotOfferedToANight(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		source := knowledgeSource(t, tx)
		attachment, err := tx.PutAgentDocument(&models.AgentDocument{
			AgentID: source.AgentID, SourceID: source.ID,
			ExternalID: "posts.jsonl#" + strings.Repeat("b", 64),
			Kind:       models.DocumentAttachment, Title: "shot.png",
			Hash: strings.Repeat("b", 64), Bytes: 4096, StorageKey: strings.Repeat("b", 64),
		})
		if err != nil {
			t.Fatalf("PutAgentDocument: %s", err)
		}

		documents, backlog, err := tx.ListAgentDocumentsToDigest(source.AgentID, []string{"ziyan"}, 10)
		if err != nil {
			t.Fatalf("ListAgentDocumentsToDigest: %s", err)
		}
		if len(documents) != 0 || backlog != 0 {
			t.Fatalf("a file with no passages is not offered: %d offered, %d in the backlog", len(documents), backlog)
		}

		// Once something has made text of it, it is read like anything else.
		if err := tx.ReplaceAgentChunks(attachment, []*models.AgentChunk{
			{Text: "a terminal showing: Container is empty", Segmented: true},
		}); err != nil {
			t.Fatalf("ReplaceAgentChunks: %s", err)
		}
		documents, backlog, err = tx.ListAgentDocumentsToDigest(source.AgentID, []string{"ziyan"}, 10)
		if err != nil {
			t.Fatalf("ListAgentDocumentsToDigest: %s", err)
		}
		if len(documents) != 1 || backlog != 1 {
			t.Fatalf("and once it has passages it is: %d offered, %d in the backlog", len(documents), backlog)
		}
	})
}

// A chat unit is read only when the person was in it, except a coding
// agent's: after one instruction the agent works on its own, and a
// subagent talks only with the session that started it, so those units
// name only the agent and are read all the same. Only a source of a coding
// agent's type counts: the same metadata in an ordinary archive does not.
func TestACodingSessionIsReadWithoutThePersonInIt(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		archive := knowledgeSource(test, transaction)
		coding, err := transaction.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: archive.AgentID, Kind: models.SourceComputer, Name: "coding transcripts", Enabled: true,
			Specification: models.AgentKnowledgeSpecification{
				Computer: "laptop", Format: models.FormatTyped, Type: "codex",
			},
		})
		if err != nil {
			test.Fatalf("PutAgentSource: %s", err)
		}
		put := func(source *models.AgentKnowledgeSource, externalId string, happenedAt time.Time, metadata map[string]any) {
			if _, err := transaction.PutAgentDocument(&models.AgentDocument{
				AgentID: source.AgentID, SourceID: source.ID, ExternalID: externalId,
				Kind: models.DocumentChat, Title: externalId, Hash: externalId + "-hash", Metadata: metadata,
				HappenedAt: &happenedAt,
			}); err != nil {
				test.Fatalf("PutAgentDocument %q: %s", externalId, err)
			}
		}
		now := time.Now()
		put(coding, "agent-alone", now, map[string]any{"participants": []string{"Coding Agent"}, "posts": 1, "assistant": "Coding Agent"})
		put(archive, "archive-with-assistant-field", now, map[string]any{"participants": []string{"Coding Agent"}, "posts": 1, "assistant": "Coding Agent"})
		put(archive, "channel-without-the-person", now, map[string]any{"participants": []string{"someone else"}, "posts": 4})
		journalAt := now.Add(-72 * time.Hour)
		if _, err := transaction.PutAgentDocument(&models.AgentDocument{
			AgentID: archive.AgentID, SourceID: archive.ID, ExternalID: "journal-entry-of-the-person",
			Kind: models.DocumentJournal, Title: "journal", Hash: "journal-hash", HappenedAt: &journalAt,
		}); err != nil {
			test.Fatalf("PutAgentDocument journal: %s", err)
		}
		put(archive, "with-the-person", now.Add(-48*time.Hour), map[string]any{"participants": []string{"fixture-person", "someone else"}, "posts": 2})

		documents, backlog, err := transaction.ListAgentDocumentsToDigest(archive.AgentID, []string{"fixture-person"}, 10)
		if err != nil {
			test.Fatalf("ListAgentDocumentsToDigest: %s", err)
		}
		var offered []string
		for _, document := range documents {
			offered = append(offered, document.ExternalID)
		}
		// The person's own material comes first, though it is older: the chat
		// they took part in, then their journal, then the coding session.
		if strings.Join(offered, " ") != "with-the-person journal-entry-of-the-person agent-alone" || backlog != 3 {
			test.Fatalf("offered %v, %d in the backlog", offered, backlog)
		}
		// And the reading's progress counts the same units as waiting.
		counts, err := transaction.CountAgentDocumentsReading(archive.AgentID, []string{"fixture-person"})
		if err != nil {
			test.Fatalf("CountAgentDocumentsReading: %s", err)
		}
		if counts.Waiting != 3 {
			test.Fatalf("progress counts %d waiting, want 3", counts.Waiting)
		}
	})
}

// Reading a document reads every copy of what it says: the same page from
// a template, the same file in two places. Each copy used to be read and
// filed again under its own name.
func TestReadingADocumentReadsItsCopies(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		put := func(externalId, hash string) *models.AgentDocument {
			document, err := tx.PutAgentDocument(&models.AgentDocument{
				AgentID: source.AgentID, SourceID: source.ID, ExternalID: externalId,
				Kind: models.DocumentFile, Title: externalId, Hash: hash,
			})
			if err != nil {
				test.Fatalf("PutAgentDocument %q: %s", externalId, err)
			}
			return document
		}
		read := put("templates/checklist.md", "hash-of-the-checklist")
		copied := put("teams/north/checklist.md", "hash-of-the-checklist")
		different := put("teams/south/notes.md", "hash-of-the-notes")
		empty := put("teams/south/empty.md", "")
		alsoEmpty := put("teams/north/empty.md", "")
		if err := tx.MarkAgentDocumentsDigested([]string{read.ID, empty.ID}, time.Now()); err != nil {
			test.Fatalf("MarkAgentDocumentsDigested: %s", err)
		}
		for _, each := range []struct {
			document *models.AgentDocument
			isRead   bool
			sameAs   string
		}{
			{copied, true, read.ID},
			{different, false, ""},
			{alsoEmpty, false, ""},
		} {
			found, err := tx.GetAgentDocumentByExternal(source.ID, each.document.ExternalID)
			if err != nil || found == nil {
				test.Fatalf("GetAgentDocumentByExternal %q: %v %s", each.document.ExternalID, found, err)
			}
			_, isRead := found.Metadata["digested"]
			sameAs, _ := found.Metadata["sameAs"].(string)
			if isRead != each.isRead || sameAs != each.sameAs {
				test.Errorf("%s: read %v as the copy of %q, want read %v as the copy of %q", found.ExternalID, isRead, sameAs, each.isRead, each.sameAs)
			}
		}
	})
}

// The narrow search puts a passage holding every word that matters first,
// then, for a short question, those missing one, and never one missing two.
func TestMostWordsPutsPassagesWithAllTheWordsFirst(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		document, err := tx.PutAgentDocument(&models.AgentDocument{
			AgentID: source.AgentID, SourceID: source.ID, ExternalID: "notes",
			Kind: models.DocumentChat, Title: "notes", Hash: "hash-of-notes",
		})
		if err != nil {
			test.Fatalf("PutAgentDocument: %s", err)
		}
		const (
			everyWord  = "the plumber sent an invoice after a long morning of work under the sink in the kitchen"
			withoutOne = "invoice invoice invoice plumber plumber plumber"
			withoutTwo = "the kitchen kitchen kitchen is painted green"
		)
		if err := tx.ReplaceAgentChunks(document, []*models.AgentChunk{
			{Text: withoutTwo, Segmented: true},
			{Text: withoutOne, Segmented: true},
			{Text: everyWord, Segmented: true},
		}); err != nil {
			test.Fatalf("ReplaceAgentChunks: %s", err)
		}
		for _, each := range []struct {
			query string
			texts []string
		}{
			{"where is the plumber invoice for the kitchen?", []string{everyWord, withoutOne}},
			// Two words: one of them alone would match far too much.
			{"plumber kitchen", []string{everyWord}},
			// The same word again is not another word.
			{"Plumber plumber kitchen.", []string{everyWord}},
			// A long question holds to every word.
			{"plumber invoice kitchen garden window ladder paint", nil},
		} {
			found, err := tx.SearchAgentChunksMostWords(source.AgentID, each.query, 10)
			if err != nil {
				test.Fatalf("SearchAgentChunksMostWords(%q): %s", each.query, err)
			}
			var texts []string
			for _, chunk := range found {
				texts = append(texts, chunk.Text)
			}
			if !slices.Equal(texts, each.texts) {
				test.Errorf("%q found %q, want %q", each.query, texts, each.texts)
			}
		}
	})
}

// The chunk texts of documents come back per document in order, for many at
// once, and none for none.
func TestTheChunkTextsOfDocumentsAreInOrder(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		first := knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#first")
		second := knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#second")
		if err := tx.ReplaceAgentChunks(first, []*models.AgentChunk{{Number: 0, Text: "one"}, {Number: 1, Text: "two"}}); err != nil {
			test.Fatal(err)
		}
		if err := tx.ReplaceAgentChunks(second, []*models.AgentChunk{{Number: 0, Text: "three"}}); err != nil {
			test.Fatal(err)
		}
		texts, err := tx.ListAgentDocumentChunkTexts(source.AgentID, []string{first.ID, second.ID})
		if err != nil || strings.Join(texts[first.ID], " ") != "one two" || strings.Join(texts[second.ID], " ") != "three" {
			test.Errorf("the texts: %v, %v", texts, err)
		}
		if empty, err := tx.ListAgentDocumentChunkTexts(source.AgentID, nil); err != nil || len(empty) != 0 {
			test.Errorf("no documents: %v, %v", empty, err)
		}
	})
}

// The posts of chat units are each line's clock and author, in the order
// written across chunks, read for many units at once; a line that only looks
// like a post with a clock past midnight is not one.
func TestThePostsOfChatUnitsAreTheirClocksAndAuthors(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		long := knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#long")
		quiet := knowledgeDocument(test, tx, source, "posts/dev/general.jsonl#quiet")
		chunks := []*models.AgentChunk{}
		for number, text := range []string{
			"09:05 ada: start the build\n09:06 Claude Code: started\nit runs: slowly",
			"25:00 ada: not a clock\n10:40 ada: thanks",
		} {
			chunks = append(chunks, &models.AgentChunk{Number: number, Text: text})
		}
		if err := tx.ReplaceAgentChunks(long, chunks); err != nil {
			test.Fatal(err)
		}
		if err := tx.ReplaceAgentChunks(quiet, []*models.AgentChunk{{Text: "no posts here"}}); err != nil {
			test.Fatal(err)
		}
		posts, err := tx.ListAgentChunkPosts(source.AgentID, []string{long.ID, quiet.ID})
		if err != nil {
			test.Fatal(err)
		}
		got := posts[long.ID]
		if len(got) != 3 || got[0].ClockMinutes != 9*60+5 || got[0].Author != "ada" ||
			got[1].Author != "Claude Code" || got[2].ClockMinutes != 10*60+40 || got[2].DocumentID != long.ID {
			test.Errorf("the posts of a unit of two chunks: %+v", got)
		}
		if got := posts[quiet.ID]; len(got) != 0 {
			test.Errorf("a unit with no posts: %+v", got)
		}
		if empty, err := tx.ListAgentChunkPosts(source.AgentID, nil); err != nil || len(empty) != 0 {
			test.Errorf("no documents: %v, %v", empty, err)
		}
	})
}

// The last session in a directory is the session's own unit: a subagent it
// started works in the same directory and is newer, but it is not the
// session a new one should be shown.
func TestTheLastCodingSessionInADirectoryIsNotASubagent(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		source := knowledgeSource(test, transaction)
		now := time.Now()
		put := func(externalId string, happenedAt time.Time, metadata map[string]any) {
			metadata["assistant"] = "Coding Agent"
			metadata["directory"] = "/work/garden-app"
			if _, err := transaction.PutAgentDocument(&models.AgentDocument{
				AgentID: source.AgentID, SourceID: source.ID, ExternalID: externalId,
				Kind: models.DocumentChat, Title: externalId, Hash: externalId + "-hash", Metadata: metadata,
				HappenedAt: &happenedAt,
			}); err != nil {
				test.Fatalf("PutAgentDocument %q: %s", externalId, err)
			}
		}
		put("session", now.Add(-time.Hour), map[string]any{})
		put("subagent", now, map[string]any{"subagentOf": "session"})

		documents, err := transaction.ListAgentCodingDocuments(source.AgentID, "/work/garden-app", nil, 10)
		if err != nil {
			test.Fatalf("ListAgentCodingDocuments: %s", err)
		}
		if len(documents) != 1 || documents[0].ExternalID != "session" {
			test.Fatalf("only the session's own unit is listed: %+v", documents)
		}
	})
}

// A document kept when gone is marked gone once, on the first pass that
// does not list its container, and unmarked when its container is listed
// again; the sweep leaves it while it is gone.
func TestAKeptDocumentIsMarkedGoneOnlyWhenItsContainerChanges(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	var source *models.AgentKnowledgeSource
	var present, deleted, hashed *models.AgentDocument
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source = knowledgeSource(test, tx)
		present = knowledgeDocument(test, tx, source, "sessions/present.jsonl#1")
		deleted = knowledgeDocument(test, tx, source, "sessions/deleted.jsonl#1")
		hashed = knowledgeDocument(test, tx, source, "sessions/a#b.jsonl#1")
		if err := tx.MarkAgentDocumentsKeptWhenGone(source.ID, []string{present.ExternalID, deleted.ExternalID, hashed.ExternalID}); err != nil {
			test.Fatalf("MarkAgentDocumentsKeptWhenGone: %s", err)
		}
	})
	markGone := func(listed ...string) int {
		var goneCount int
		dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
			var err error
			if goneCount, err = tx.MarkAgentDocumentsContainerGone(source.ID, listed); err != nil {
				test.Fatalf("MarkAgentDocumentsContainerGone: %s", err)
			}
		})
		return goneCount
	}
	row := func(document *models.AgentDocument, column string) string {
		return dbtest.QueryString(test, database, `SELECT `+column+`::text FROM agent_document WHERE id = '`+document.ID+`'`)
	}

	if goneCount := markGone("sessions/present.jsonl", "sessions/a#b.jsonl"); goneCount != 1 {
		test.Fatalf("one container is gone, %d said", goneCount)
	}
	if row(present, "is_container_gone") != "false" || row(hashed, "is_container_gone") != "false" || row(deleted, "is_container_gone") != "true" {
		test.Fatalf("gone marks: present %s, hashed %s, deleted %s", row(present, "is_container_gone"), row(hashed, "is_container_gone"), row(deleted, "is_container_gone"))
	}
	// Nothing changed, so nothing is written.
	written := row(deleted, "xmin")
	markGone("sessions/present.jsonl", "sessions/a#b.jsonl")
	if row(deleted, "xmin") != written {
		test.Fatal("a document already marked gone was written again")
	}

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		removed, err := tx.DeleteAgentDocumentsUnseen(source.ID, time.Now().Add(time.Minute), false, true)
		if err != nil || removed != 2 {
			test.Fatalf("the sweep should take the two whose containers are listed, took %d: %v", removed, err)
		}
		if still, err := tx.GetAgentDocument(source.AgentID, deleted.ID); err != nil || still == nil {
			test.Fatalf("the document whose container is gone was swept: %v", err)
		}
	})

	// Its file is back: it is no longer gone.
	markGone("sessions/deleted.jsonl")
	if row(deleted, "is_container_gone") != "false" {
		test.Fatal("a document whose container is listed again is still marked gone")
	}
}

func TestSourceCountsFollowChunkReplacement(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		other, err := tx.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: source.AgentID, Kind: models.SourceArchive, Name: "second archive", Enabled: true,
			Specification: source.Specification,
		})
		if err != nil {
			test.Fatal(err)
		}
		document := knowledgeDocument(test, tx, source, "shared")
		copyForOther := *document
		copyForOther.SourceID = other.ID
		copied, err := tx.PutAgentDocument(&copyForOther)
		if err != nil || copied.ID == document.ID {
			test.Fatalf("filing under another source must create a separate document: %v", err)
		}
		if err := tx.ReplaceAgentChunks(copied, []*models.AgentChunk{{Text: "other"}}); err != nil {
			test.Fatal(err)
		}
		original, err := tx.GetAgentDocument(source.AgentID, document.ID)
		if err != nil || original == nil || original.SourceID != source.ID {
			test.Fatalf("original document changed source: %v", err)
		}
		for _, chunks := range [][]*models.AgentChunk{{{Text: "first", SourceID: other.ID}, {Text: "second"}}, nil} {
			if err := tx.ReplaceAgentChunks(document, chunks); err != nil {
				test.Fatal(err)
			}
			stored, err := tx.ListAgentChunks(source.AgentID, document.ID)
			if err != nil || len(stored) != len(chunks) {
				test.Fatalf("got %d stored chunks, want %d: %v", len(stored), len(chunks), err)
			}
			for _, chunk := range stored {
				if chunk.SourceID != original.SourceID || chunk.AgentID != original.AgentID {
					test.Fatal("chunk did not inherit its document's source and agent")
				}
			}
			documentCount, chunkCount, err := tx.CountAgentSourceDocuments(source.ID)
			if err != nil || documentCount != 1 || chunkCount != len(chunks) {
				test.Fatalf("got %d documents and %d chunks, want 1 and %d: %v", documentCount, chunkCount, len(chunks), err)
			}
		}
	})
}

func TestChunkPostsMatchPostgres(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	var agentId, documentId string
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		document := knowledgeDocument(test, tx, source, "messages")
		agentId, documentId = source.AgentID, document.ID
		chunks := []*models.AgentChunk{
			{Text: "0:00 café: start\r\n23:59 文字: end\r\n1:02 🌱: \n"},
			{Text: "24:00 x: late\n2:60 y: invalid\n12:1 z: short\nprefix 12:34 z: inside\n08:00 : empty"},
			{Text: ""},
			{Text: "03:45 split:"},
			{Text: " continued\n04:56 " + strings.Repeat("字", 80) + ": fits\n05:01 " + strings.Repeat("🌱", 81) + ": long"},
			{Text: strings.Repeat("8:13 first: one\n09:14 second: two\n", 2000)},
		}
		if err := tx.ReplaceAgentChunks(document, chunks); err != nil {
			test.Fatal(err)
		}
	})

	expected := dbtest.QueryString(test, database, `
		SELECT json_agg(json_build_object('DocumentID', document_id,
			'ClockMinutes', post.match[1]::int * 60 + post.match[2]::int, 'Author', post.match[3])
			ORDER BY number, post.position)::text
		FROM agent_chunk, regexp_matches(text, '^(\d{1,2}):(\d{2}) ([^:\n]{1,80}): ', 'gn')
			WITH ORDINALITY AS post(match, position)
		WHERE post.match[1]::int < 24 AND post.match[2]::int < 60`)
	var want []models.AgentChunkPost
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		test.Fatal(err)
	}
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		posts, err := tx.ListAgentChunkPosts(agentId, []string{documentId})
		if err != nil {
			test.Fatal(err)
		}
		got := posts[documentId]
		if len(posts) != 1 || len(got) != len(want) {
			test.Fatalf("got %d documents and %d posts, want one document and %d posts", len(posts), len(got), len(want))
		}
		for index := range want {
			if got[index] != want[index] {
				test.Fatalf("post %d: got %+v, want %+v", index, got[index], want[index])
			}
		}
	})
}
