package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db/dbtest"
)

// No account has agreed to the AI provider before it is asked, an agreement
// is a time that can be taken back, and the reverse file takes the column
// away.
func TestTheAIConsentMigrationStartsEmptyAndReverses(t *testing.T) {
	t.Parallel()

	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %s", err)
	}
	userId := dbtest.CreateUser(t, database, dbtest.UnconsentedUsernamePrefix+"reverse-user")
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM "user" WHERE "id" = '`+userId+`' AND "ai_consent_at" IS NULL`); got != "1" {
		t.Error("a new account has already agreed")
	}
	dbtest.Exec(t, database, `UPDATE "user" SET "ai_consent_at" = now() WHERE "id" = '`+userId+`'`)
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM "user" WHERE "id" = '`+userId+`' AND "ai_consent_at" IS NOT NULL`); got != "1" {
		t.Error("the agreement was not kept")
	}
	dbtest.Exec(t, database, `UPDATE "user" SET "ai_consent_at" = NULL WHERE "id" = '`+userId+`'`)
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM "user" WHERE "id" = '`+userId+`' AND "ai_consent_at" IS NULL`); got != "1" {
		t.Error("the agreement was not taken back")
	}

	reverse, err := os.ReadFile("0288_user_ai_consent.reverse.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(reverse))
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM information_schema.columns WHERE table_name = 'user' AND column_name IN ('ai_consent_at', 'ai_consent_providers')`); got != "0" {
		t.Error("the user table still has the column")
	}
}
