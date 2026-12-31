package db_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func searchDocument(test *testing.T) (db.Database, string, string, string) {
	test.Helper()
	database, agentId := sourceNameDatabase(test)
	source := putNamedSource(test, database, agentId, "Invented notes")
	var documentId string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		document, err := transaction.PutAgentDocument(&models.AgentDocument{
			AgentID: agentId, SourceID: source.ID, ExternalID: "invented/search.txt",
			Kind: models.DocumentFile, Title: "Invented search notes",
		})
		if err != nil {
			test.Fatal(err)
		}
		documentId = document.ID
	})
	return database, agentId, source.ID, documentId
}

func insertSearchPassages(test *testing.T, database db.Database, agentId, sourceId, documentId string, first, count int, words string) {
	test.Helper()
	// The fields come from this test's invented database, not an external source.
	statement := fmt.Sprintf(`INSERT INTO "agent_chunk"
		("id", "agent_id", "source_id", "document_id", "number", "text", "segmented", "created_at", "search")
		SELECT lpad(number::text, 32, '0'), %s, %s, %s, number, %s, true, now(), to_tsvector('simple', %s)
		FROM generate_series(%d, %d) AS number`, pq.QuoteLiteral(agentId), pq.QuoteLiteral(sourceId), pq.QuoteLiteral(documentId), pq.QuoteLiteral(words), pq.QuoteLiteral(words), first, first+count-1)
	dbtest.Exec(test, database, statement)
}

func TestKnowledgeSearchKeepsTheAllWordsTierAheadOfBroaderMatches(test *testing.T) {
	database, agentId, sourceId, documentId := searchDocument(test)
	insertSearchPassages(test, database, agentId, sourceId, documentId, 1, 4, "copper silver")
	insertSearchPassages(test, database, agentId, sourceId, documentId, 5, 40, "copper")
	dbtest.Exec(test, database, `ANALYZE "agent_chunk"`)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		chunks, isPartial, err := transaction.SearchAgentChunks(agentId, nil, "", "copper silver", 40, time.Now().Add(time.Minute))
		if err != nil {
			test.Fatal(err)
		}
		if isPartial || len(chunks) != 40 {
			test.Fatalf("the search returned %d passages, partial %v", len(chunks), isPartial)
		}
		for _, chunk := range chunks[:4] {
			if chunk.Text != "copper silver" {
				test.Fatalf("a broad match came before the all-words tier: %q", chunk.Text)
			}
		}
	})
}

func TestMostWordsRanksBoundedCandidatesAndKeepsTheNarrowFallback(test *testing.T) {
	database, agentId, sourceId, documentId := searchDocument(test)
	insertSearchPassages(test, database, agentId, sourceId, documentId, 1, 40000, "orchard maple pine")
	insertSearchPassages(test, database, agentId, sourceId, documentId, 50000, 1099, "amber birch cedar")
	insertSearchPassages(test, database, agentId, sourceId, documentId, 60000, 1099, "dune elm fir")
	insertSearchPassages(test, database, agentId, sourceId, documentId, 70000, 1, "dune elm fir orchard maple pine")
	dbtest.Exec(test, database, `ANALYZE "agent_chunk"`)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		below, err := transaction.SearchAgentChunksMostWords(agentId, "amber birch cedar orchard maple pine", 20)
		if err != nil {
			test.Fatal(err)
		}
		if len(below) != 20 {
			test.Fatalf("the bounded search returned %d passages, want 20", len(below))
		}
		for _, chunk := range below {
			if chunk.Text != "amber birch cedar" {
				test.Fatalf("a passage with the informative words was missed: %q", chunk.Text)
			}
		}
		atBound, err := transaction.SearchAgentChunksMostWords(agentId, "dune elm fir orchard maple pine", 20)
		if err != nil {
			test.Fatal(err)
		}
		if len(atBound) != 1 || atBound[0].Text != "dune elm fir orchard maple pine" {
			test.Fatalf("the capped search widened beyond the old narrow tier: %v", atBound)
		}
	})
}

func TestKnowledgeSearchLeavesAnAbsentWordOutOfTheCandidateGroups(test *testing.T) {
	database, agentId, sourceId, documentId := searchDocument(test)
	insertSearchPassages(test, database, agentId, sourceId, documentId, 1, 40, "copper")
	dbtest.Exec(test, database, `ANALYZE "agent_chunk"`)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		chunks, isPartial, err := transaction.SearchAgentChunks(agentId, nil, "", "copper misspelledfixtureword", 40, time.Now().Add(time.Minute))
		if err != nil || isPartial || len(chunks) != 40 {
			test.Fatalf("the known word returned %d passages, partial %v, error %v", len(chunks), isPartial, err)
		}
	})
}

func TestKnowledgeSearchWidensWhenTheNarrowTierHasTooFewPassages(test *testing.T) {
	database, agentId, sourceId, documentId := searchDocument(test)
	insertSearchPassages(test, database, agentId, sourceId, documentId, 1, 1, "amber birch cedar dune elm fir")
	insertSearchPassages(test, database, agentId, sourceId, documentId, 2, 50, "amber birch cedar")
	dbtest.Exec(test, database, `ANALYZE "agent_chunk"`)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		chunks, isPartial, err := transaction.SearchAgentChunks(agentId, nil, "", "amber birch cedar dune elm fir", 40, time.Now().Add(time.Minute))
		if err != nil || isPartial || len(chunks) != 40 {
			test.Fatalf("the widened search returned %d passages, partial %v, error %v", len(chunks), isPartial, err)
		}
		if chunks[0].Text != "amber birch cedar dune elm fir" {
			test.Fatalf("the all-words passage lost first place: %q", chunks[0].Text)
		}
	})
}

func TestKnowledgeSearchCapsCandidatesAndMarksTheAnswerPartial(test *testing.T) {
	database, agentId, sourceId, documentId := searchDocument(test)
	insertSearchPassages(test, database, agentId, sourceId, documentId, 1, 2101, "commonfixtureword")
	dbtest.Exec(test, database, `ANALYZE "agent_chunk"`)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		chunks, isPartial, err := transaction.SearchAgentChunks(agentId, nil, "", "commonfixtureword", 40, time.Now().Add(time.Minute))
		if err != nil || !isPartial || len(chunks) != 40 {
			test.Fatalf("the capped search returned %d passages, partial %v, error %v", len(chunks), isPartial, err)
		}
		for _, chunk := range chunks {
			if !strings.Contains(chunk.Text, "commonfixtureword") {
				test.Fatalf("the capped search returned %q", chunk.Text)
			}
		}
	})
}

func TestKnowledgeSearchKeepsCappedTwoWordMatchesAheadOfOneWordMatches(test *testing.T) {
	database, agentId, sourceId, documentId := searchDocument(test)
	insertSearchPassages(test, database, agentId, sourceId, documentId, 1, 2101, strings.Repeat("copper ", 50))
	insertSearchPassages(test, database, agentId, sourceId, documentId, 3000, 2101, "copper silver")
	dbtest.Exec(test, database, `ANALYZE "agent_chunk"`)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		chunks, isPartial, err := transaction.SearchAgentChunks(agentId, nil, "", "copper silver", 40, time.Now().Add(time.Minute))
		if err != nil || !isPartial || len(chunks) != 40 {
			test.Fatalf("the capped search returned %d passages, partial %v, error %v", len(chunks), isPartial, err)
		}
		for _, chunk := range chunks {
			if chunk.Text != "copper silver" {
				test.Fatalf("a capped two-word search returned a one-word passage: %q", chunk.Text)
			}
		}
	})
}

func TestKnowledgeSearchCountsCandidatesInsideTheRequestedScope(test *testing.T) {
	for _, scope := range []string{"source", "document prefix"} {
		test.Run(scope, func(test *testing.T) {
			database, agentId, sourceId, documentId := searchDocument(test)
			insertSearchPassages(test, database, agentId, sourceId, documentId, 1, 3, "copper silver")
			otherSourceId := sourceId
			if scope == "source" {
				otherSourceId = putNamedSource(test, database, agentId, "Other invented notes").ID
			}
			var otherDocumentId string
			dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
				document, err := transaction.PutAgentDocument(&models.AgentDocument{
					AgentID: agentId, SourceID: otherSourceId, ExternalID: "elsewhere/other.txt",
					Kind: models.DocumentFile, Title: "Other invented note",
				})
				if err != nil {
					test.Fatal(err)
				}
				otherDocumentId = document.ID
			})
			insertSearchPassages(test, database, agentId, otherSourceId, otherDocumentId, 10000, 2101, "copper")
			dbtest.Exec(test, database, `ANALYZE "agent_chunk"`)
			var sourceIds []string
			var documentPrefix string
			if scope == "source" {
				sourceIds = []string{sourceId}
			} else {
				documentPrefix = "invented/"
			}
			dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
				chunks, isPartial, err := transaction.SearchAgentChunks(agentId, sourceIds, documentPrefix, "copper silver", 40, time.Now().Add(time.Minute))
				if err != nil || isPartial || len(chunks) != 3 {
					test.Fatalf("the scoped search returned %d passages, partial %v, error %v", len(chunks), isPartial, err)
				}
				for _, chunk := range chunks {
					if chunk.DocumentID != documentId {
						test.Fatalf("the scoped search included document %s", chunk.DocumentID)
					}
				}
			})
		})
	}
}
