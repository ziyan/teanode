package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db/dbtest"
)

// A stack posted before stacks held one day each is split by the day of each
// card in the person's zone, an idea goes in its day's stack of ideas titled
// in the person's language, a day's coding questions and a card of no stack
// are left alone, and the reverse file puts every card back.
func TestTheStacksByDayMigrationSplitsStacksByDayAndReverses(t *testing.T) {
	t.Parallel()

	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %s", err)
	}
	japaneseUserId := dbtest.CreateUser(t, database, "stack-day-japanese")
	unzonedUserId := dbtest.CreateUser(t, database, "stack-day-unzoned")
	card := func(id, agentId, userId, kind, stackKey, stackTitle, createdAt string) string {
		return `INSERT INTO "agent_feed_item" ("id", "agent_id", "user_id", "feed_item_kind", "feed_source_kind", "feed_stack_key", "feed_stack_title", "created_at", "updated_at")
			VALUES ('` + id + `', '` + agentId + `', '` + userId + `', '` + kind + `', 'agent', '` + stackKey + `', '` + stackTitle + `', '` + createdAt + `', now())`
	}
	for _, statement := range []string{
		`UPDATE "user" SET "timezone" = 'Asia/Tokyo', "locale" = 'ja-JP' WHERE "id" = '` + japaneseUserId + `'`,
		`UPDATE "user" SET "timezone" = 'Nowhere/Unknown' WHERE "id" = '` + unzonedUserId + `'`,
		`INSERT INTO "agent" ("id", "created_at", "modified_at", "user_id", "name") VALUES ('stack-day-agent-1', now(), now(), '` + japaneseUserId + `', 'Agent')`,
		`INSERT INTO "agent" ("id", "created_at", "modified_at", "user_id", "name") VALUES ('stack-day-agent-2', now(), now(), '` + unzonedUserId + `', 'Agent')`,
		// 23:30 UTC on a Wednesday is already Thursday morning in Tokyo.
		card("stack-day-tokyo-idea", "stack-day-agent-1", japaneseUserId, "idea", "", "", "2026-03-04 23:30:00+00"),
		card("stack-day-wednesday", "stack-day-agent-2", unzonedUserId, "news", "goal:goal-1", "Robot news", "2026-03-04 10:00:00+00"),
		card("stack-day-thursday", "stack-day-agent-2", unzonedUserId, "news", "goal:goal-1", "", "2026-03-05 10:00:00+00"),
		card("stack-day-idea", "stack-day-agent-2", unzonedUserId, "idea", "", "", "2026-03-04 23:30:00+00"),
		card("stack-day-coding", "stack-day-agent-2", unzonedUserId, "decision", "coding:2026-03-04", "Coding sessions, Wed Mar 4", "2026-03-04 10:00:00+00"),
		card("stack-day-alone", "stack-day-agent-2", unzonedUserId, "update", "", "", "2026-03-04 10:00:00+00"),
	} {
		dbtest.Exec(t, database, statement)
	}
	forward, err := os.ReadFile("0289_agent_feed_stacks_by_day.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(forward))
	stackOf := func(itemId string) string {
		return dbtest.QueryString(t, database, `SELECT "feed_stack_key" || ' / ' || "feed_stack_title" FROM "agent_feed_item" WHERE "id" = '`+itemId+`'`)
	}
	for itemId, expected := range map[string]string{
		"stack-day-tokyo-idea": "idea@2026-03-05 / アイデア、3月5日(木)",
		"stack-day-wednesday":  "goal:goal-1@2026-03-04 / Robot news",
		"stack-day-thursday":   "goal:goal-1@2026-03-05 / ",
		"stack-day-idea":       "idea@2026-03-04 / Ideas, Wed Mar 4",
		"stack-day-coding":     "coding:2026-03-04 / Coding sessions, Wed Mar 4",
		"stack-day-alone":      " / ",
	} {
		if got := stackOf(itemId); got != expected {
			t.Errorf("%s: %q, expected %q", itemId, got, expected)
		}
	}

	reverse, err := os.ReadFile("0289_agent_feed_stacks_by_day.reverse.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(reverse))
	for itemId, expected := range map[string]string{
		"stack-day-tokyo-idea": " / ",
		"stack-day-wednesday":  "goal:goal-1 / Robot news",
		"stack-day-thursday":   "goal:goal-1 / ",
		"stack-day-coding":     "coding:2026-03-04 / Coding sessions, Wed Mar 4",
	} {
		if got := stackOf(itemId); got != expected {
			t.Errorf("after the reverse file, %s: %q, expected %q", itemId, got, expected)
		}
	}
}
