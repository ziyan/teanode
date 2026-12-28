package dbtest_test

import (
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

func TestAcquireDatabase(t *testing.T) {
	t.Parallel()
	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()

	if err := database.Migrate(); err != nil {
		t.Fatalf("failed to re-run migration: %s", err)
	}
}

func TestRunTransaction(t *testing.T) {
	t.Parallel()
	dbtest.RunTransaction(t, func(tx db.Transaction) {
		if err := tx.Commit(); err != nil {
			t.Fatalf("failed to commit transaction: %s", err)
		}
	})
}

// Every test's database is a copy of one template, so what one test writes
// must never be there for the next.
func TestDatabasesAreSeparateCopies(t *testing.T) {
	t.Parallel()
	first, releaseFirst := dbtest.AcquireDatabase(t)
	defer releaseFirst()
	dbtest.CreateUser(t, first, "someone")

	second, releaseSecond := dbtest.AcquireDatabase(t)
	defer releaseSecond()
	const userCount = `SELECT count(*)::text FROM "user" WHERE username = 'someone'`
	if count := dbtest.QueryString(t, first, userCount); count != "1" {
		t.Fatalf("the account is stored %s times in its own database, not once", count)
	}
	if count := dbtest.QueryString(t, second, userCount); count != "0" {
		t.Fatalf("a new database already has %s accounts of another test", count)
	}
}
