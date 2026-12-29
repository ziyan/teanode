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
	test.Parallel()
	database, worker, run, source := ingestionPageFixture(test)
	run.Agent = &models.Agent{ID: source.AgentID}
	// What is waiting is counted from the documents, whatever a night's
	// row says: the card's number is this, not a night's backlog.
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		for _, name := range []string{"first", "second", "third"} {
			document, err := transaction.PutAgentDocument(&models.AgentDocument{AgentID: source.AgentID, SourceID: source.ID, ExternalID: name, Kind: models.DocumentFile, Title: name, Hash: "hash-of-" + name})
			if err != nil {
				test.Fatal(err)
			}
			if err := transaction.ReplaceAgentChunks(document, []*models.AgentChunk{{Text: "Words of " + name + ".", Segmented: true}}); err != nil {
				test.Fatal(err)
			}
		}
	})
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
	if body != "The last 2 nights read 55 documents between them, and 3 are waiting. The last one stopped because the model did not answer." {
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

// A night that read nothing and stopped on nothing, with documents still
// waiting, leaves the card open; one that finds nothing waiting resolves it.
// The card is resolved the way every other resolution is, so the open feeds
// are told.
func TestDreamStallCardResolvesOnlyWhenNothingIsWaitingOrSomethingWasRead(test *testing.T) {
	test.Parallel()
	database, worker, run, source := ingestionPageFixture(test)
	run.Agent = &models.Agent{ID: source.AgentID}
	var document *models.AgentDocument
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		document, err = transaction.PutAgentDocument(&models.AgentDocument{AgentID: source.AgentID, SourceID: source.ID, ExternalID: "only", Kind: models.DocumentFile, Title: "only", Hash: "hash-of-only"})
		if err != nil {
			test.Fatal(err)
		}
		if err := transaction.ReplaceAgentChunks(document, []*models.AgentChunk{{Text: "Words of the only document, long enough to be read.", Segmented: true}}); err != nil {
			test.Fatal(err)
		}
	})
	night := func(lastError string, digested int) {
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			record, err := transaction.StartAgentDream(&models.AgentDream{AgentID: source.AgentID, StartedAt: time.Now()})
			if err != nil {
				test.Fatal(err)
			}
			finished := time.Now()
			record.FinishedAt, record.LastError, record.Backlog, record.Digested = &finished, lastError, 100, digested
			if err := transaction.FinishAgentDream(record); err != nil {
				test.Fatal(err)
			}
		})
		worker.noteDreamStall(test.Context(), run)
	}
	resolved := func() string {
		return dbtest.QueryString(test, database, `SELECT count(*) FILTER (WHERE "resolved_at" IS NOT NULL)::text FROM "agent_feed_item" WHERE "coalesce_key" = 'dreams-stalled'`)
	}
	const silent = "the model did not answer; the reading stops here"
	night(silent, 0)
	night(silent, 0)
	night("", 0)
	if got := resolved(); got != "0" {
		test.Fatalf("a night that read nothing with a document waiting resolved the card: %s", got)
	}
	if got := dbtest.QueryString(test, database, `SELECT count(*)::text FROM "agent_feed_item" WHERE "coalesce_key" = 'dreams-stalled'`); got != "1" {
		test.Fatalf("two stopped nights left %s cards, want 1", got)
	}
	dbtest.Exec(test, database, `DELETE FROM agent_document`)
	// Nothing waiting resolves the card even when the latest nights stopped.
	night(silent, 0)
	if got := resolved(); got != "1" {
		test.Fatalf("nothing waiting left the card open: %s", got)
	}
	night("", 0)
	if got := resolved(); got != "1" {
		test.Fatalf("a healthy night disturbed the resolved card: %s", got)
	}
}
