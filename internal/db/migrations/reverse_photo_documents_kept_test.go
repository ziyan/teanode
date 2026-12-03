package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db/dbtest"
)

// A photo's document kind may be one of the kept kinds or a payment card, a
// new photo keeps nothing, and the reverse file sets the new kinds back to
// none, restores the old list of kinds and takes the columns away.
func TestThePhotoDocumentsKeptMigrationReverses(t *testing.T) {
	t.Parallel()

	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %s", err)
	}
	for _, columnName := range [][2]string{{"agent_job", "kind"}, {"agent_usage", "kind"}, {"agent_conversation", "job_kind"}, {"agent_conversation", "surface"}} {
		if got := dbtest.QueryString(t, database, `SELECT character_maximum_length::text FROM information_schema.columns WHERE table_name = '`+columnName[0]+`' AND column_name = '`+columnName[1]+`'`); got != "40" {
			t.Errorf("%s.%s holds %s characters, want 40, so that transcribe_photo_document fits", columnName[0], columnName[1], got)
		}
	}
	userId := dbtest.CreateUser(t, database, "reverse-photo-documents-user")
	dbtest.Exec(t, database, `INSERT INTO "photo" ("id", "user_id", "created_at", "updated_at", "client_photo_id", "photo_kind", "photo_source", "photo_processing_state")
		VALUES ('photo-documents-1', '`+userId+`', now(), now(), 'client-1', 'picture', 'iphone', 'ready')`)
	if got := dbtest.QueryString(t, database, `SELECT "document_title" || "document_text" || COALESCE("document_kept_at"::text, 'null') FROM "photo" WHERE "id" = 'photo-documents-1'`); got != "null" {
		t.Errorf("a new photo keeps nothing: %q", got)
	}
	if got := dbtest.QueryString(t, database, `SELECT COALESCE("photo_documents_backfilled_at"::text, 'null') FROM "user" WHERE "id" = '`+userId+`'`); got != "null" {
		t.Errorf("no account has had the pass: %q", got)
	}
	for _, documentKind := range []string{"none", "whiteboard", "notes", "document", "paymentCard"} {
		dbtest.Exec(t, database, `UPDATE "photo" SET "photo_document_kind" = '`+documentKind+`' WHERE "id" = 'photo-documents-1'`)
	}
	if err := execute(database, `UPDATE "photo" SET "photo_document_kind" = 'invoice' WHERE "id" = 'photo-documents-1'`); err == nil {
		t.Error("the database accepted a kind it does not know")
	}
	dbtest.Exec(t, database, `UPDATE "photo" SET "photo_document_kind" = 'whiteboard', "document_title" = 'Plan', "document_text" = 'words', "document_kept_at" = now() WHERE "id" = 'photo-documents-1'`)

	reverse, err := os.ReadFile("0291_photo_documents_kept.reverse.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(reverse))
	if got := dbtest.QueryString(t, database, `SELECT "photo_document_kind" FROM "photo" WHERE "id" = 'photo-documents-1'`); got != "none" {
		t.Errorf("a kept kind is none after the reverse: %q", got)
	}
	if err := execute(database, `UPDATE "photo" SET "photo_document_kind" = 'whiteboard' WHERE "id" = 'photo-documents-1'`); err == nil {
		t.Error("the old list of kinds was not restored")
	}
	for _, columnName := range [][2]string{{"agent_job", "kind"}, {"agent_conversation", "job_kind"}, {"agent_conversation", "surface"}} {
		if got := dbtest.QueryString(t, database, `SELECT character_maximum_length::text FROM information_schema.columns WHERE table_name = '`+columnName[0]+`' AND column_name = '`+columnName[1]+`'`); got != "16" {
			t.Errorf("%s.%s holds %s characters after the reverse, want 16", columnName[0], columnName[1], got)
		}
	}
	for _, columnName := range [][2]string{{"photo", "document_title"}, {"photo", "document_text"}, {"photo", "document_kept_at"}, {"user", "photo_documents_backfilled_at"}} {
		if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM information_schema.columns WHERE table_name = '`+columnName[0]+`' AND column_name = '`+columnName[1]+`'`); got != "0" {
			t.Errorf("the %s table still has %s", columnName[0], columnName[1])
		}
	}
}
