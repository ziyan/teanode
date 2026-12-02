package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db/dbtest"
)

// The server keeps no agreement to the AI services any more, so the migrated
// user table has neither column, the reverse file adds them back empty, and
// the forward file takes them away again.
func TestTheAIConsentColumnsAreDroppedAndComeBackEmpty(t *testing.T) {
	t.Parallel()

	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %s", err)
	}
	columnCount := `SELECT count(*)::text FROM information_schema.columns WHERE table_name = 'user' AND column_name IN ('ai_consent_at', 'ai_consent_providers')`
	if got := dbtest.QueryString(t, database, columnCount); got != "0" {
		t.Fatalf("the user table still has %s of the columns", got)
	}
	userId := dbtest.CreateUser(t, database, "reverse-user")

	reverse, err := os.ReadFile("0290_user_ai_consent_dropped.reverse.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(reverse))
	if got := dbtest.QueryString(t, database, columnCount); got != "2" {
		t.Fatalf("the reverse file added %s of the two columns", got)
	}
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM "user" WHERE "id" = '`+userId+`' AND "ai_consent_at" IS NULL AND "ai_consent_providers" = ''`); got != "1" {
		t.Error("an existing account did not come back without an agreement")
	}

	forward, err := os.ReadFile("0290_user_ai_consent_dropped.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(forward))
	if got := dbtest.QueryString(t, database, columnCount); got != "0" {
		t.Error("the forward file left a column")
	}
}
