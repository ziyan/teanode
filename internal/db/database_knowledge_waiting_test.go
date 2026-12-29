package db_test

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

// What waits for a vector is every passage of the agent whose marker is not
// the model: never embedded, or embedded by another whose name sorts before
// or after it. Another agent's passages are not in it.
func TestPassagesWaitingForAVectorAreThoseOfAnyOtherModel(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source, other := knowledgeSource(test, tx), knowledgeSource(test, tx)
		embedded := func(externalId, model string) string {
			document := knowledgeDocument(test, tx, source, externalId)
			chunks, err := tx.ListAgentChunks(source.AgentID, document.ID)
			if err != nil || len(chunks) != 1 {
				test.Fatalf("ListAgentChunks: %d, %v", len(chunks), err)
			}
			if model != "" {
				if err := tx.PutAgentChunkVector(source.AgentID, source.ID, chunks[0].ID, model, []float32{1, 0}); err != nil {
					test.Fatalf("PutAgentChunkVector: %s", err)
				}
			}
			return chunks[0].ID
		}
		embedded("done", "p:middle@2")
		wanted := []string{embedded("never", ""), embedded("before", "p:alpha@2"), embedded("after", "p:omega@2")}
		knowledgeDocument(test, tx, other, "somebody else's")

		for _, step := range []struct{ limit, count int }{{0, 3}, {2, 2}, {1, 1}} {
			chunks, err := tx.ListAgentChunksWithoutVector(source.AgentID, "p:middle@2", step.limit)
			if err != nil || len(chunks) != step.count {
				test.Fatalf("a limit of %d listed %d, %v", step.limit, len(chunks), err)
			}
			if step.limit > 0 {
				continue
			}
			found := []string{}
			for _, chunk := range chunks {
				found = append(found, chunk.ID)
				if chunk.Text == "" || chunk.SourceID != source.ID {
					test.Errorf("the passage came back whole: %+v", chunk)
				}
			}
			sort.Strings(found)
			sort.Strings(wanted)
			if strings.Join(found, ",") != strings.Join(wanted, ",") {
				test.Errorf("waiting are %v, wanted %v", found, wanted)
			}
		}
		if count, err := tx.CountAgentChunksWithoutVector(source.AgentID, "p:middle@2"); err != nil || count != 3 {
			test.Errorf("%d are waiting, %v", count, err)
		}
	})
}

// With nearly everything embedded the question is looked up in the index.
// Written with "<>" it read the whole table each time.
func TestPassagesWaitingForAVectorAreLookedUpNotScannedFor(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	var agentId string
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		source := knowledgeSource(test, tx)
		knowledgeDocument(test, tx, source, "long")
		agentId = source.AgentID
	})
	dbtest.Exec(test, database, fmt.Sprintf(`
		INSERT INTO "agent_chunk" ("id", "agent_id", "document_id", "source_id", "number", "text", "segmented", "created_at", "vector_model")
		SELECT 'filler-' || filler, "agent_id", "document_id", "source_id", filler + 100, repeat('words of a passage ', 20), true, now(),
			CASE WHEN filler %% 1000 = 0 THEN '' ELSE 'p:middle@2' END
		FROM "agent_chunk", generate_series(1, 5000) AS filler WHERE "agent_id" = '%s'`, agentId))
	dbtest.Exec(test, database, `ANALYZE "agent_chunk"`)
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		listPlan, countPlan, err := db.ExplainAgentChunksWithoutVectorForTest(tx, agentId, "p:middle@2", 100)
		if err != nil {
			test.Fatalf("EXPLAIN: %s", err)
		}
		for name, plan := range map[string]string{"the list": listPlan, "the count": countPlan} {
			if strings.Contains(plan, "Seq Scan") || strings.Count(plan, "agent_chunk_vector_model") != 2 || strings.Contains(plan, "Filter:") {
				test.Errorf("%s is not two ranges of the index:\n%s", name, plan)
			}
		}
	})
}
