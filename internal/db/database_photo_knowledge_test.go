package db_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// describeAs describes a photo as the kind, as the description job does.
func describeAs(test *testing.T, database db.Database, userId, photoId string, documentKind models.PhotoDocumentKind) {
	test.Helper()
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		if err := tx.SetPhotoDescription(userId, photoId, &db.PhotoDescription{PhotoDescription: "A page of writing.", ModelName: "test-model", PhotoDocumentKind: documentKind}); err != nil {
			test.Fatal(err)
		}
	})
}

// photoKnowledgeDocument is the document the agent has for the photo, nil
// when there is none, with the number of its chunks.
func photoKnowledgeDocument(test *testing.T, database db.Database, agentId, photoId string) (*models.AgentDocument, int) {
	test.Helper()
	var document *models.AgentDocument
	chunkCount := 0
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		sources, err := tx.ListAgentSources(agentId)
		if err != nil {
			test.Fatal(err)
		}
		for _, source := range sources {
			if source.Kind != models.SourcePhoto {
				continue
			}
			if document, err = tx.GetAgentDocumentByExternal(source.ID, "photo:"+photoId); err != nil {
				test.Fatal(err)
			}
		}
		if document != nil {
			chunks, err := tx.ListAgentChunks(agentId, document.ID)
			if err != nil {
				test.Fatal(err)
			}
			chunkCount = len(chunks)
		}
	})
	return document, chunkCount
}

// A person's agent has one photos source, switched on and without a
// schedule, made the first time it is asked for.
func TestThePhotoSourceIsMadeOncePerAgent(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		user, err := tx.CreateUser(&models.User{Username: "photo-source"})
		if err != nil {
			test.Fatal(err)
		}
		agent, err := tx.EnsureAgent(user.ID)
		if err != nil {
			test.Fatal(err)
		}
		source, err := tx.EnsurePhotoSource(agent.ID)
		if err != nil || source.Kind != models.SourcePhoto || !source.Enabled || source.Cron != "" || source.Name != "photos" || source.RootPath != "" {
			test.Fatalf("the first call makes a source that is on and has no schedule: %+v, %v", source, err)
		}
		again, err := tx.EnsurePhotoSource(agent.ID)
		if err != nil || again.ID != source.ID {
			test.Fatalf("the second call finds the same source: %+v, %v", again, err)
		}
		if !source.Kind.IsMadeByLinking() {
			test.Error("a photos source is made by the server, never by hand")
		}
	})
}

// A kept photo carries its title and text, is a private document of the
// agent's photos source named photo:<id> with its words in chunks, is found
// by a word of the transcription and listed as a document; moving it to the
// Trash takes the document away and putting it back files it again; a new
// description that says it is no document clears all of it.
func TestAKeptPhotoIsADocumentUntilItIsTrashedOrNoLongerOne(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	ownerId := dbtest.CreateUser(test, database, "photo-keeper")
	var agentId string
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		agent, err := tx.EnsureAgent(ownerId)
		if err != nil {
			test.Fatal(err)
		}
		agentId = agent.ID
	})
	taken := time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)
	board := newTestPhoto(test, database, ownerId, "board", &taken)
	earlier := taken.Add(-time.Hour)
	plain := newTestPhoto(test, database, ownerId, "plain", &earlier)
	describeAs(test, database, ownerId, board.ID, models.PhotoDocumentWhiteboard)
	describeAs(test, database, ownerId, plain.ID, models.PhotoDocumentNone)

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		if err := tx.SetPhotoDocument(ownerId, plain.ID, &db.PhotoDocument{Title: "Nothing", Text: "words"}); !errors.Is(err, db.ErrInvalidArguments) {
			test.Errorf("a photo that is no kept kind keeps no document: %v", err)
		}
		if err := tx.SetPhotoDocument(ownerId, board.ID, &db.PhotoDocument{Title: "", Text: "words"}); !errors.Is(err, db.ErrInvalidArguments) {
			test.Errorf("a document needs a title: %v", err)
		}
		documentDate := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
		if err := tx.SetPhotoDocument(ownerId, board.ID, &db.PhotoDocument{Title: "Launch plan", Text: "# Launch plan\n\n- ship the kayak\n- order paddles", DocumentDate: &documentDate}); err != nil {
			test.Fatal(err)
		}
	})
	kept := readPhotoOf(test, database, ownerId, board.ID)
	if kept.DocumentTitle != "Launch plan" || !strings.Contains(kept.DocumentText, "paddles") || kept.DocumentKeptAt == nil {
		test.Fatalf("the photo carries what was read: %+v", kept)
	}
	document, chunkCount := photoKnowledgeDocument(test, database, agentId, board.ID)
	if document == nil || document.Kind != models.DocumentFile || !document.Private || document.URL != "/photos/"+board.ID || document.Title != "Launch plan" || chunkCount != 1 {
		test.Fatalf("the photo is a private document with one chunk: %+v, %d", document, chunkCount)
	}
	if document.HappenedAt == nil || !document.HappenedAt.Equal(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)) || document.Metadata["photoId"] != board.ID || document.Metadata["documentKind"] != "whiteboard" {
		test.Errorf("the document is of the date it says, and names the photo: %+v", document)
	}
	// Written again, it is the same document.
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		if err := tx.SetPhotoDocument(ownerId, board.ID, &db.PhotoDocument{Title: "Launch plan", Text: "- ship the kayak\n- order paddles and vests"}); err != nil {
			test.Fatal(err)
		}
	})
	if again, _ := photoKnowledgeDocument(test, database, agentId, board.ID); again == nil || again.ID != document.ID {
		test.Errorf("a photo kept again keeps its document: %+v", again)
	}
	if found := searchPhotoIds(test, database, ownerId, "paddles", nil); !equalIds(found, []string{board.ID}) {
		test.Errorf("the photo is found by a word of its transcription: %v", found)
	}

	isDocument, isNotDocument := true, false
	listed := func(isDocumentFilter *bool) []string {
		var photoIds []string
		dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
			photos, err := tx.ListPhotos(ownerId, &db.PhotoFilter{PageSize: 50, IsDocument: isDocumentFilter})
			if err != nil {
				test.Fatal(err)
			}
			photoIds = photoIdsOf(photos)
			count, err := tx.CountPhotos(ownerId, &db.PhotoFilter{PageSize: 50, IsDocument: isDocumentFilter})
			if err != nil || count != len(photoIds) {
				test.Errorf("the count agrees with the list: %d, %v", count, err)
			}
		})
		return photoIds
	}
	if got := listed(&isDocument); !equalIds(got, []string{board.ID}) {
		test.Errorf("the documents are the kept photos only: %v", got)
	}
	if got := listed(&isNotDocument); !equalIds(got, []string{plain.ID}) {
		test.Errorf("the rest are not documents: %v", got)
	}

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		if count, err := tx.TrashPhotos(ownerId, []string{board.ID}); err != nil || count != 1 {
			test.Fatalf("TrashPhotos: %d, %v", count, err)
		}
	})
	if trashed, _ := photoKnowledgeDocument(test, database, agentId, board.ID); trashed != nil {
		test.Error("a photo in the Trash is no document of the person's knowledge")
	}
	if inTrash := readPhotoOf(test, database, ownerId, board.ID); inTrash.DocumentTitle != "Launch plan" {
		test.Errorf("the Trash keeps the transcription on the photo: %+v", inTrash)
	}
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		if count, err := tx.RestorePhotos(ownerId, []string{board.ID}); err != nil || count != 1 {
			test.Fatalf("RestorePhotos: %d, %v", count, err)
		}
	})
	restored, chunkCount := photoKnowledgeDocument(test, database, agentId, board.ID)
	if restored == nil || restored.Title != "Launch plan" || chunkCount != 1 || !strings.Contains(restored.URL, board.ID) {
		test.Fatalf("a photo put back is a document again: %+v, %d", restored, chunkCount)
	}

	describeAs(test, database, ownerId, board.ID, models.PhotoDocumentNone)
	if cleared, _ := photoKnowledgeDocument(test, database, agentId, board.ID); cleared != nil {
		test.Error("a photo described as no document is no document")
	}
	if after := readPhotoOf(test, database, ownerId, board.ID); after.DocumentTitle != "" || after.DocumentText != "" || after.DocumentKeptAt != nil {
		test.Errorf("what was read is cleared: %+v", after)
	}
	if got := listed(&isDocument); len(got) != 0 {
		test.Errorf("no photo is kept: %v", got)
	}
}

// Moving a photo takes away its description and with it what was read as a
// document, and the document of the knowledge goes too.
func TestMovingAKeptPhotoClearsItsDocument(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	ownerId := dbtest.CreateUser(test, database, "photo-mover")
	var agentId string
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		agent, err := tx.EnsureAgent(ownerId)
		if err != nil {
			test.Fatal(err)
		}
		agentId = agent.ID
	})
	taken := time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)
	letter := newTestPhoto(test, database, ownerId, "letter", &taken)
	describeAs(test, database, ownerId, letter.ID, models.PhotoDocumentDocument)
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		if err := tx.SetPhotoDocument(ownerId, letter.ID, &db.PhotoDocument{Title: "A letter", Text: "Dear neighbor, the party is on Friday."}); err != nil {
			test.Fatal(err)
		}
		if _, err := tx.SetPhotoLocation(ownerId, []string{letter.ID}, &db.PhotoLocation{Latitude: 10, Longitude: 20, PlaceName: "Elsewhere"}); err != nil {
			test.Fatal(err)
		}
	})
	if gone, _ := photoKnowledgeDocument(test, database, agentId, letter.ID); gone != nil {
		test.Error("the document is gone with the description")
	}
	moved := readPhotoOf(test, database, ownerId, letter.ID)
	if moved.DocumentTitle != "" || moved.DocumentKeptAt != nil || moved.DescribedAt != nil || moved.PhotoDocumentKind != "" {
		test.Errorf("what was read is cleared: %+v", moved)
	}
}

// readPhotoOf reads a photo of a person.
func readPhotoOf(test *testing.T, database db.Database, userId, photoId string) *models.Photo {
	test.Helper()
	var found *models.Photo
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		var err error
		if found, err = tx.GetPhoto(userId, photoId); err != nil {
			test.Fatal(err)
		}
	})
	return found
}

// The one-time pass claims a person once, and lists only the photos
// described before the claim whose words or description suggest a document.
func TestThePhotoDocumentsPassClaimsOnceAndListsCandidates(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	ownerId := dbtest.CreateUser(test, database, "photo-pass")
	otherId := dbtest.CreateUser(test, database, "photo-pass-other")
	taken := time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)
	hours1, hours2, hours3, hours4 := taken.Add(-time.Hour), taken.Add(-2*time.Hour), taken.Add(-3*time.Hour), taken.Add(-4*time.Hour)
	longText := newTestPhoto(test, database, ownerId, "long-text", &taken)
	named := newTestPhoto(test, database, ownerId, "named", &hours1)
	boring := newTestPhoto(test, database, ownerId, "boring", &hours2)
	keptAlready := newTestPhoto(test, database, ownerId, "kept", &hours3)
	notDescribed := newTestPhoto(test, database, ownerId, "not-described", &hours4)
	somebodyElses := newTestPhoto(test, database, otherId, "somebody-elses", &taken)
	for _, photoId := range []string{longText.ID, named.ID, boring.ID, keptAlready.ID, notDescribed.ID, somebodyElses.ID} {
		dbtest.MarkPhotoReady(test, database, photoId)
	}
	describe := func(userId, photoId, photoDescription, visibleText string, documentKind models.PhotoDocumentKind) {
		dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
			if err := tx.SetPhotoDescription(userId, photoId, &db.PhotoDescription{PhotoDescription: photoDescription, VisibleText: visibleText, ModelName: "test-model", PhotoDocumentKind: documentKind}); err != nil {
				test.Fatal(err)
			}
		})
	}
	describe(ownerId, longText.ID, "A table with a sheet on it.", strings.Repeat("word ", 20), models.PhotoDocumentNone)
	describe(ownerId, named.ID, "A handwritten list on a kitchen counter.", "", models.PhotoDocumentNone)
	describe(ownerId, boring.ID, "A dog on a beach.", "SALE", models.PhotoDocumentNone)
	describe(ownerId, keptAlready.ID, "A whiteboard.", strings.Repeat("word ", 20), models.PhotoDocumentWhiteboard)
	describe(otherId, somebodyElses.ID, "A letter on a desk.", "", models.PhotoDocumentNone)

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		before, err := tx.GetPhotoDocumentsBackfilledAt(ownerId)
		if err != nil || before != nil {
			test.Fatalf("the pass has not begun: %v, %v", before, err)
		}
		claimedAt := time.Now().Add(time.Minute)
		if claimed, err := tx.ClaimPhotoDocumentsBackfill(ownerId, claimedAt); err != nil || !claimed {
			test.Fatalf("the first claim is made: %v, %v", claimed, err)
		}
		if claimed, err := tx.ClaimPhotoDocumentsBackfill(ownerId, claimedAt.Add(time.Hour)); err != nil || claimed {
			test.Fatalf("a person is claimed once: %v, %v", claimed, err)
		}
		if at, err := tx.GetPhotoDocumentsBackfilledAt(ownerId); err != nil || at == nil || at.Sub(claimedAt).Abs() > time.Second {
			test.Errorf("the first claim is the one kept: %v, %v", at, err)
		}
		candidates, err := tx.ListPhotosToReadAgainAsDocuments(ownerId, claimedAt, "", 10)
		if err != nil || !equalIds(photoIdsOf(candidates), []string{longText.ID, named.ID}) {
			test.Fatalf("the candidates are what read much or names a document, newest first: %v, %v", photoIdsOf(candidates), err)
		}
		next, err := tx.ListPhotosToReadAgainAsDocuments(ownerId, claimedAt, longText.ID, 10)
		if err != nil || !equalIds(photoIdsOf(next), []string{named.ID}) {
			test.Fatalf("a batch continues after the last photo of the one before: %v, %v", photoIdsOf(next), err)
		}
		if before, err := tx.ListPhotosToReadAgainAsDocuments(ownerId, taken, "", 10); err != nil || len(before) != 0 {
			test.Fatalf("a photo described after the claim is not a candidate: %v, %v", photoIdsOf(before), err)
		}
		if err := tx.RequestPhotoDescription(ownerId, longText.ID); err != nil {
			test.Fatal(err)
		}
		waiting, err := tx.ListPhotosToReadAgainAsDocuments(ownerId, claimedAt, "", 10)
		if err != nil || !equalIds(photoIdsOf(waiting), []string{named.ID}) {
			test.Fatalf("a photo waiting for its description is not a candidate: %v, %v", photoIdsOf(waiting), err)
		}
	})
}
