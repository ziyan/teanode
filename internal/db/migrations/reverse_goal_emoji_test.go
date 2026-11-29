package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db/dbtest"
)

// A conversation starts with no goal emoji, the column keeps what is stored,
// and the reverse file takes the column away.
func TestTheGoalEmojiMigrationStartsEmptyAndReverses(t *testing.T) {
	t.Parallel()

	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %s", err)
	}
	if got := dbtest.QueryString(t, database, `SELECT "column_default" || ' ' || "is_nullable" FROM information_schema.columns WHERE table_name = 'agent_conversation' AND column_name = 'goal_emoji'`); got != "''::text NO" {
		t.Errorf("the column is %q, expected an empty default that is not null", got)
	}

	reverse, err := os.ReadFile("0286_goal_emoji.reverse.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(reverse))
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM information_schema.columns WHERE table_name = 'agent_conversation' AND column_name = 'goal_emoji'`); got != "0" {
		t.Error("the agent_conversation table still has the column")
	}
}
