package agent

import (
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// Two nights in a row whose reading stopped tell the feed, once, and the
// first night that reads again resolves what was said. One such night, or
// nights the server restarted under, say nothing.
func TestDreamsThatStopReadingAreToldInTheFeed(test *testing.T) {
	database, worker, run, source := ingestionPageFixture(test)
	run.Agent = &models.Agent{ID: source.AgentID}
	night := func(lastError string, backlog, digested int) {
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			record, err := transaction.StartAgentDream(&models.AgentDream{AgentID: source.AgentID, StartedAt: time.Now()})
			if err != nil {
				test.Fatal(err)
			}
			finished := time.Now()
			record.FinishedAt, record.LastError, record.Backlog, record.Digested = &finished, lastError, backlog, digested
			if err := transaction.FinishAgentDream(record); err != nil {
				test.Fatal(err)
			}
		})
		worker.noteDreamStall(test.Context(), run)
	}
	cards := func() string {
		return dbtest.QueryString(test, database, `SELECT count(*)::text || '/' || count(*) FILTER (WHERE "resolved_at" IS NOT NULL)::text FROM "agent_feed_item" WHERE "coalesce_key" = 'dreams-stalled'`)
	}
	const silent = "the model did not answer; the reading stops here"
	night("the server restarted before the dream was over", 5000, 10)
	night(silent, 5000, 30)
	if got := cards(); got != "0/0" {
		test.Fatalf("one stopped night told the feed: %s", got)
	}
	night(silent, 5200, 25)
	if got := cards(); got != "1/0" {
		test.Fatalf("two stopped nights: %s cards (all/resolved), want 1/0", got)
	}
	body := dbtest.QueryString(test, database, `SELECT "body" FROM "agent_feed_item" WHERE "coalesce_key" = 'dreams-stalled'`)
	if body != "The last 2 nights read 55 documents between them, and 5175 are waiting. The last one stopped because the model did not answer." {
		test.Errorf("body %q", body)
	}
	night(silent, 5400, 20)
	if got := cards(); got != "1/0" {
		test.Fatalf("a third stopped night: %s, want the same card", got)
	}
	night("", 5400, 1800)
	if got := cards(); got != "1/1" {
		test.Fatalf("a night that read again: %s, want the card resolved", got)
	}
}
