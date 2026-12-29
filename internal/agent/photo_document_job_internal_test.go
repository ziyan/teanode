package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

const (
	whiteboardPhotoAnswer = `{"photoDescription": "A whiteboard covered in a plan for a kayak launch, with an arrow between two boxes.", "visibleText": "LAUNCH PLAN", "documentKind": "whiteboard"}`
	whiteboardTranscript  = `{"documentTitle": "Kayak launch plan", "documentText": "# Launch plan\n\n- order paddles\n- book the dock\n\n_Arrow from Order to Book_", "documentDate": "2026-05-01"}`
	paymentCardAnswer     = `{"photoDescription": "A payment card from Example Bank lying on a desk, number 4000 0000 0000 0002.", "visibleText": "EXAMPLE BANK\n4000 0000 0000 0002\nROBIN EXAMPLE", "documentKind": "paymentCard"}`
	noneAnswer            = `{"photoDescription": "A dog on a beach.", "visibleText": "", "documentKind": "none"}`
)

// photoDocumentCount is how many documents of the fixture's agent a photo
// has in the photos source, and how many chunks they have.
func (self *photoJobFixture) photoDocumentCount(test *testing.T, photo *models.Photo) (string, string) {
	test.Helper()
	return dbtest.QueryString(test, self.database, `SELECT count(*)::text FROM "agent_document" WHERE "external_id" = 'photo:`+photo.ID+`'`),
		dbtest.QueryString(test, self.database, `SELECT count(*)::text FROM "agent_chunk" JOIN "agent_document" ON "agent_document"."id" = "agent_chunk"."document_id" WHERE "agent_document"."external_id" = 'photo:`+photo.ID+`'`)
}

// feedCardCount is how many cards of the fixture's agent have the key.
func (self *photoJobFixture) feedCardCount(test *testing.T, coalesceKey string) string {
	test.Helper()
	return dbtest.QueryString(test, self.database, `SELECT count(*)::text FROM "agent_feed_item" WHERE "coalesce_key" = '`+coalesceKey+`'`)
}

// A photo the description says is a whiteboard queues the transcription,
// which keeps a title and text on the photo, files the document of the
// person's knowledge with its chunks, and posts one quiet card; the job run
// again changes nothing more, the Trash takes the document away and putting
// the photo back files it again.
func TestAWhiteboardPhotoIsTranscribedKeptAndAnnouncedOnce(test *testing.T) {
	test.Parallel()
	fixture := newPhotoReadingFixture(test, whiteboardPhotoAnswer, whiteboardTranscript, whiteboardTranscript)
	fixture.request(test, fixture.photo)
	if err := fixture.worker.runDescribePhoto(test.Context(), fixture.run(fixture.photo)); err != nil {
		test.Fatalf("runDescribePhoto: %s", err)
	}
	if read := fixture.read(test, fixture.photo); read.PhotoDocumentKind != models.PhotoDocumentWhiteboard || read.DocumentKeptAt != nil {
		test.Fatalf("the photo is described as a whiteboard and not kept yet: %+v", read)
	}
	if got := fixture.queuedJobCount(test, models.AgentJobTranscribePhotoDocument, fixture.photo.ID); got != "1" {
		test.Fatalf("%s transcription jobs, want 1", got)
	}
	if got := fixture.queuedJobCount(test, models.AgentJobReadReceipt, fixture.photo.ID); got != "0" {
		test.Errorf("a whiteboard is not handed to finance: %s", got)
	}
	if fixture.documentOf(test, fixture.photo) != nil {
		test.Error("a whiteboard makes no copy for the finance jobs")
	}

	for attempt := range 2 {
		if err := fixture.worker.runTranscribePhotoDocument(test.Context(), fixture.jobRun(models.AgentJobTranscribePhotoDocument, fixture.photo.ID)); err != nil {
			test.Fatalf("runTranscribePhotoDocument, attempt %d: %s", attempt, err)
		}
		kept := fixture.read(test, fixture.photo)
		if kept.DocumentTitle != "Kayak launch plan" || !strings.Contains(kept.DocumentText, "- book the dock") || kept.DocumentKeptAt == nil {
			test.Fatalf("the photo keeps the title and the text: %+v", kept)
		}
		if documents, chunks := fixture.photoDocumentCount(test, fixture.photo); documents != "1" || chunks != "1" {
			test.Fatalf("the photo is one document with one chunk: %s, %s", documents, chunks)
		}
		if got := fixture.feedCardCount(test, "photo-document:"+fixture.photo.ID); got != "1" {
			test.Fatalf("%s cards, want 1", got)
		}
	}
	card := dbtest.QueryString(test, fixture.database, `SELECT "title" || '|' || "body" || '|' || "feed_urgency" || '|' || "feed_stack_key" || '|' || "feed_stack_title" || '|' || "picture_symbol" FROM "agent_feed_item" WHERE "coalesce_key" = 'photo-document:`+fixture.photo.ID+`'`)
	// The stack key carries the day the card was posted on, so a day's kept
	// documents stack together and never with another day's.
	cardParts := strings.Split(card, "|")
	if len(cardParts) != 6 || !strings.HasPrefix(cardParts[3], "photo-documents@") {
		test.Errorf("the card's stack key: %q", card)
	} else if cardParts[3] = "photo-documents"; strings.Join(cardParts, "|") != "Kayak launch plan|A whiteboard covered in a plan for a kayak launch, with an arrow between two boxes.|whenever|photo-documents|Kept documents|doc.text.viewfinder" {
		test.Errorf("the card: %q", card)
	}
	media := dbtest.QueryString(test, fixture.database, `SELECT "feed_media"::text FROM "agent_feed_item" WHERE "coalesce_key" = 'photo-document:`+fixture.photo.ID+`'`)
	if !strings.Contains(media, fixture.photo.ID) {
		test.Errorf("the card shows the photo: %s", media)
	}
	if found := fixture.search(test, "paddles"); len(found) != 1 || found[0] != fixture.photo.ID {
		test.Errorf("the photo is found by the words in it: %v", found)
	}
	isDocument := true
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		photos, err := tx.ListPhotos(fixture.owner.ID, &db.PhotoFilter{PageSize: 10, IsDocument: &isDocument})
		if err != nil || len(photos) != 1 || photos[0].ID != fixture.photo.ID {
			test.Errorf("the Documents view lists the photo: %v, %v", photos, err)
		}
	})

	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if count, err := tx.TrashPhotos(fixture.owner.ID, []string{fixture.photo.ID}); err != nil || count != 1 {
			test.Fatalf("TrashPhotos: %d, %v", count, err)
		}
	})
	if documents, _ := fixture.photoDocumentCount(test, fixture.photo); documents != "0" {
		test.Errorf("a photo in the Trash is no document: %s", documents)
	}
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if count, err := tx.RestorePhotos(fixture.owner.ID, []string{fixture.photo.ID}); err != nil || count != 1 {
			test.Fatalf("RestorePhotos: %d, %v", count, err)
		}
	})
	if documents, chunks := fixture.photoDocumentCount(test, fixture.photo); documents != "1" || chunks != "1" {
		test.Errorf("the photo put back is a document again: %s, %s", documents, chunks)
	}
}

// A payment card is recognized and kept as nothing: the words read in it are
// stored empty whatever the model said, no digits of its number stay in the
// description or in the run's messages, and no transcription is queued.
func TestAPaymentCardPhotoKeepsNothingFromTheCard(test *testing.T) {
	test.Parallel()
	fixture := newPhotoReadingFixture(test, paymentCardAnswer)
	fixture.request(test, fixture.photo)
	if err := fixture.worker.runDescribePhoto(test.Context(), fixture.run(fixture.photo)); err != nil {
		test.Fatalf("runDescribePhoto: %s", err)
	}
	read := fixture.read(test, fixture.photo)
	if read.PhotoDocumentKind != models.PhotoDocumentPaymentCard || read.DescriptionVisibleText != "" || strings.Contains(read.PhotoDescription, "4000") || !strings.Contains(read.PhotoDescription, "payment card") {
		test.Fatalf("the card is recognized and nothing is kept from it: %+v", read)
	}
	if got := dbtest.QueryString(test, fixture.database, `SELECT count(*)::text FROM "agent_job" WHERE "kind" <> 'describe_photo'`); got != "0" {
		test.Errorf("%s jobs were queued for a payment card", got)
	}
	if fixture.documentOf(test, fixture.photo) != nil {
		test.Error("a payment card makes no copy for the finance jobs")
	}
	if got := dbtest.QueryString(test, fixture.database, `SELECT count(*)::text FROM "agent_message" WHERE "content" LIKE '%4000 0000%'`); got != "0" {
		test.Errorf("%s messages of the run still say the number", got)
	}
	if found := fixture.search(test, "4000"); len(found) != 0 {
		test.Errorf("the number is found: %v", found)
	}
}

// A photo described as none queues nothing and keeps nothing.
func TestAPhotoDescribedAsNoneQueuesNoTranscription(test *testing.T) {
	test.Parallel()
	fixture := newPhotoReadingFixture(test, noneAnswer)
	fixture.request(test, fixture.photo)
	if err := fixture.worker.runDescribePhoto(test.Context(), fixture.run(fixture.photo)); err != nil {
		test.Fatalf("runDescribePhoto: %s", err)
	}
	if got := dbtest.QueryString(test, fixture.database, `SELECT count(*)::text FROM "agent_job" WHERE "kind" <> 'describe_photo'`); got != "0" {
		test.Errorf("%s jobs were queued for a photo described as none", got)
	}
	if documents, _ := fixture.photoDocumentCount(test, fixture.photo); documents != "0" {
		test.Errorf("a photo described as none is no document: %s", documents)
	}
	// Transcribing it anyway, as a stale job would, keeps nothing and asks the model nothing.
	if err := fixture.worker.runTranscribePhotoDocument(test.Context(), fixture.jobRun(models.AgentJobTranscribePhotoDocument, fixture.photo.ID)); err != nil {
		test.Fatalf("runTranscribePhotoDocument: %s", err)
	}
	if fixture.read(test, fixture.photo).DocumentKeptAt != nil {
		test.Error("a photo that is no document was kept")
	}
	if got := fixture.provider.chatCount(); got != 1 {
		test.Errorf("the model was asked %d times, want only the description", got)
	}
}

// A transcription the model answers badly keeps nothing and does not ask
// again; a photo described again as something else while it was read is left
// alone.
func TestATranscriptionThatCannotBeReadKeepsNothing(test *testing.T) {
	test.Parallel()
	fixture := newPhotoReadingFixture(test, whiteboardPhotoAnswer, `I could not read it.`)
	fixture.request(test, fixture.photo)
	if err := fixture.worker.runDescribePhoto(test.Context(), fixture.run(fixture.photo)); err != nil {
		test.Fatalf("runDescribePhoto: %s", err)
	}
	if err := fixture.worker.runTranscribePhotoDocument(test.Context(), fixture.jobRun(models.AgentJobTranscribePhotoDocument, fixture.photo.ID)); err != nil {
		test.Fatalf("runTranscribePhotoDocument: %s", err)
	}
	if fixture.read(test, fixture.photo).DocumentKeptAt != nil {
		test.Error("an answer that could not be read kept the photo")
	}
	if got := fixture.feedCardCount(test, "photo-document:"+fixture.photo.ID); got != "0" {
		test.Errorf("%s cards for a photo that was not kept", got)
	}
}

// photoDocumentCardBody is the first sentence of the photo's description, cut
// at 300.
func TestThePhotoDocumentCardBodyIsTheDescriptionsFirstSentence(test *testing.T) {
	test.Parallel()
	if got := photoDocumentCardBody("A whiteboard with a plan  for a fair. Two people stand in front of it."); got != "A whiteboard with a plan for a fair." {
		test.Errorf("the body is %q", got)
	}
	if got := photoDocumentCardBody("一张白板。上面写着计划。"); got != "一张白板。" {
		test.Errorf("a Chinese body is %q", got)
	}
	long := photoDocumentCardBody(strings.Repeat("word ", 200))
	if length := len([]rune(long)); length > photoDocumentCardCharacters || !strings.HasSuffix(long, "…") {
		test.Errorf("a long body is cut and marked: %d characters", length)
	}
}

// The one-time pass queues the description of the candidates only, once
// each, claims the person the first time, and leaves a person whose switch
// is off alone.
func TestThePhotoDocumentsPassQueuesOnlyCandidatesAndClaimsOnce(test *testing.T) {
	test.Parallel()
	fixture := newPhotoReadingFixture(test, noneAnswer)
	fixture.read(test, fixture.photo)
	describe := func(photo *models.Photo, photoDescription, visibleText string) {
		fixture.ready(test, photo, time.Now().Add(-90*24*time.Hour))
		dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
			if err := tx.SetPhotoDescription(fixture.owner.ID, photo.ID, &db.PhotoDescription{PhotoDescription: photoDescription, VisibleText: visibleText, ModelName: "test-model", PhotoDocumentKind: models.PhotoDocumentNone}); err != nil {
				test.Fatal(err)
			}
		})
	}
	longText := fixture.photo
	describe(longText, "A table with a sheet on it.", strings.Repeat("word ", 20))
	named := fixture.addPhoto(test, "named-one", "", true)
	describe(named, "A handwritten note on a fridge.", "")
	plain := fixture.addPhoto(test, "plain-one", "", true)
	describe(plain, "A dog on a beach.", "SALE")
	undescribed := fixture.addPhoto(test, "undescribed-one", "", true)
	fixture.ready(test, undescribed, time.Now().Add(-90*24*time.Hour))

	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if err := tx.SetPhotoReading(fixture.owner.ID, false); err != nil {
			test.Fatal(err)
		}
	})
	now := time.Now()
	fixture.worker.queuePhotoDocumentBackfills(test.Context(), now)
	if got := dbtest.QueryString(test, fixture.database, `SELECT count(*)::text FROM "agent_job"`); got != "0" {
		test.Fatalf("%s jobs while the switch is off", got)
	}
	if got := dbtest.QueryString(test, fixture.database, `SELECT COALESCE(photo_documents_backfilled_at::text, 'none') FROM "user" WHERE "id" = '`+fixture.owner.ID+`'`); got != "none" {
		test.Fatalf("the person was claimed while the switch is off: %s", got)
	}
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if err := tx.SetPhotoReading(fixture.owner.ID, true); err != nil {
			test.Fatal(err)
		}
	})

	fixture.worker.queuePhotoDocumentBackfills(test.Context(), now.Add(2*photoReadingEvery))
	for photo, want := range map[*models.Photo]string{longText: "1", named: "1", plain: "0", undescribed: "0"} {
		if got := fixture.queuedJobCount(test, models.AgentJobDescribePhoto, photo.ID); got != want {
			test.Errorf("%s describe jobs for %s, want %s", got, photo.ClientPhotoID, want)
		}
	}
	claimed := dbtest.QueryString(test, fixture.database, `SELECT photo_documents_backfilled_at::text FROM "user" WHERE "id" = '`+fixture.owner.ID+`'`)
	if claimed == "" {
		test.Fatal("the person was not claimed")
	}

	// Described again, they are not candidates again, whether it is this
	// process that looks or one started since.
	for _, photo := range []*models.Photo{longText, named} {
		dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
			if err := tx.SetPhotoDescription(fixture.owner.ID, photo.ID, &db.PhotoDescription{PhotoDescription: "Another table.", VisibleText: strings.Repeat("word ", 20), ModelName: "test-model", PhotoDocumentKind: models.PhotoDocumentNone}); err != nil {
				test.Fatal(err)
			}
		})
	}
	dbtest.Exec(test, fixture.database, `DELETE FROM "agent_job"`)
	fixture.worker.queuePhotoDocumentBackfills(test.Context(), now.Add(4*photoReadingEvery))
	restarted := New(fixture.worker.settings)
	restarted.queuePhotoDocumentBackfills(test.Context(), now.Add(6*photoReadingEvery))
	if got := dbtest.QueryString(test, fixture.database, `SELECT count(*)::text FROM "agent_job"`); got != "0" {
		test.Errorf("%s jobs queued by a second look", got)
	}
	if got := dbtest.QueryString(test, fixture.database, `SELECT photo_documents_backfilled_at::text FROM "user" WHERE "id" = '`+fixture.owner.ID+`'`); got != claimed {
		test.Errorf("the claim changed: %s, was %s", got, claimed)
	}
}
