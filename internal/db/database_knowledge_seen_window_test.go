package db_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func seenWindowFixture(test *testing.T, names ...string) (db.Database, *models.AgentKnowledgeSource, map[string]*models.AgentDocument) {
	test.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	test.Cleanup(closeDatabase)
	var source *models.AgentKnowledgeSource
	documents := make(map[string]*models.AgentDocument, len(names))
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		source = knowledgeSource(test, transaction)
		for _, name := range names {
			documents[name] = knowledgeDocument(test, transaction, source, name)
		}
	})
	return database, source, documents
}

func setSeenTime(test *testing.T, database db.Database, document *models.AgentDocument, at time.Time) {
	test.Helper()
	dbtest.Exec(test, database, fmt.Sprintf("UPDATE agent_document SET seen_at = '%s' WHERE id = '%s'", at.UTC().Format(time.RFC3339Nano), document.ID))
}

func seenRowVersion(test *testing.T, database db.Database, document *models.AgentDocument) string {
	test.Helper()
	return dbtest.QueryString(test, database, "SELECT xmin::text FROM agent_document WHERE id = '"+document.ID+"'")
}

func TestScheduledPassDoesNotRewritePresentDocumentsWithinThreeDays(test *testing.T) {
	test.Parallel()
	database, source, documents := seenWindowFixture(test, "present")
	document := documents["present"]
	seen := time.Now().UTC().Truncate(time.Second).Add(-96 * time.Hour)
	setSeenTime(test, database, document, seen)
	version := seenRowVersion(test, database, document)
	for _, started := range []time.Time{seen.Add(24 * time.Hour), seen.Add(48 * time.Hour), seen.Add(72 * time.Hour)} {
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			if err := transaction.MarkAgentDocumentsSeen(source.ID, []string{document.ExternalID}, started, false); err != nil {
				test.Fatal(err)
			}
			if removed, err := transaction.DeleteAgentDocumentsUnseen(source.ID, started, false, false); err != nil || removed != 0 {
				test.Fatalf("present document was removed: %d, %v", removed, err)
			}
		})
		if got := seenRowVersion(test, database, document); got != version {
			test.Fatalf("scheduled pass rewrote a recent document at %v", started)
		}
	}
	started := seen.Add(72*time.Hour + time.Second)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if err := transaction.MarkAgentDocumentsSeen(source.ID, []string{document.ExternalID}, started, false); err != nil {
			test.Fatal(err)
		}
		if removed, err := transaction.DeleteAgentDocumentsUnseen(source.ID, started, false, false); err != nil || removed != 0 {
			test.Fatalf("present document was removed after refresh: %d, %v", removed, err)
		}
	})
	if got := seenRowVersion(test, database, document); got == version {
		test.Fatal("a document older than three days was not refreshed")
	}
}

func TestScheduledPassRemovesGoneDocumentsAfterThreeDays(test *testing.T) {
	test.Parallel()
	database, source, documents := seenWindowFixture(test, "gone")
	seen := time.Now().UTC().Truncate(time.Second).Add(-96 * time.Hour)
	setSeenTime(test, database, documents["gone"], seen)
	for _, started := range []time.Time{seen.Add(24 * time.Hour), seen.Add(72 * time.Hour)} {
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			if removed, err := transaction.DeleteAgentDocumentsUnseen(source.ID, started, false, false); err != nil || removed != 0 {
				test.Fatalf("gone document was removed before three days: %d, %v", removed, err)
			}
		})
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if removed, err := transaction.DeleteAgentDocumentsUnseen(source.ID, seen.Add(72*time.Hour+time.Second), false, false); err != nil || removed != 1 {
			test.Fatalf("gone document was not removed by the next completed pass: %d, %v", removed, err)
		}
	})
}

func TestAHandStartedPassWritesAndRemovesExactly(test *testing.T) {
	test.Parallel()
	database, source, documents := seenWindowFixture(test, "present", "gone")
	started := time.Now().UTC().Truncate(time.Second)
	for _, document := range documents {
		setSeenTime(test, database, document, started.Add(-time.Hour))
	}
	version := seenRowVersion(test, database, documents["present"])
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if err := transaction.MarkAgentDocumentsSeen(source.ID, []string{documents["present"].ExternalID}, started, true); err != nil {
			test.Fatal(err)
		}
		if removed, err := transaction.DeleteAgentDocumentsUnseen(source.ID, started, false, true); err != nil || removed != 1 {
			test.Fatalf("exact pass removed %d documents: %v", removed, err)
		}
	})
	if seenRowVersion(test, database, documents["present"]) == version {
		test.Fatal("exact pass did not write the present document")
	}
}

func TestAComputerReturningAfterAWeekKeepsWhatItStillHas(test *testing.T) {
	test.Parallel()
	database, source, documents := seenWindowFixture(test, "present", "gone")
	for _, document := range documents {
		setSeenTime(test, database, document, time.Now().Add(-7*24*time.Hour))
	}
	version := seenRowVersion(test, database, documents["present"])
	started := time.Now()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if err := transaction.MarkAgentDocumentsSeen(source.ID, []string{documents["present"].ExternalID}, started, false); err != nil {
			test.Fatal(err)
		}
		if removed, err := transaction.DeleteAgentDocumentsUnseen(source.ID, started, false, false); err != nil || removed != 1 {
			test.Fatalf("returning computer removed %d documents: %v", removed, err)
		}
	})
	if seenRowVersion(test, database, documents["present"]) == version {
		test.Fatal("returning computer did not refresh its present document")
	}
}
