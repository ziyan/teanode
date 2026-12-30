package db_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestKnowledgeSearchTimeoutSaysWhatToTry(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	source := putNamedSource(test, database, agentId, "Atlas")
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		document, err := transaction.PutAgentDocument(&models.AgentDocument{
			AgentID: agentId, SourceID: source.ID, ExternalID: "fixture-note", Kind: models.DocumentFile, Title: "Fixture note",
		})
		if err != nil {
			test.Fatal(err)
		}
		if err := transaction.ReplaceAgentChunks(document, []*models.AgentChunk{{Text: "lantern", Segmented: true}}); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, database, `ALTER TABLE "agent_chunk" RENAME TO "fixture_search_chunks"`)
	dbtest.Exec(test, database, `CREATE FUNCTION fixture_search_delay() RETURNS boolean LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(1); RETURN true; END $$`)
	dbtest.Exec(test, database, `CREATE VIEW "agent_chunk" AS SELECT * FROM "fixture_search_chunks" WHERE fixture_search_delay()`)
	databaseName := dbtest.QueryString(test, database, `SELECT current_database()`)
	dbtest.Exec(test, database, fmt.Sprintf(`ALTER DATABASE %q SET statement_timeout = '100ms'`, databaseName))
	if err := database.(interface{ CloseIdleConnections() error }).CloseIdleConnections(); err != nil {
		test.Fatal(err)
	}
	for _, search := range []struct {
		name string
		run  func(db.Transaction) error
	}{
		{"ranked words", func(transaction db.Transaction) error {
			_, _, err := transaction.SearchAgentChunks(agentId, nil, "", "lantern", 40, time.Now().Add(time.Minute))
			return err
		}},
		{"most words", func(transaction db.Transaction) error {
			_, err := transaction.SearchAgentChunksMostWords(agentId, "lantern", 40)
			return err
		}},
	} {
		test.Run(search.name, func(test *testing.T) {
			err := database.TransactionContext(context.Background(), search.run)
			if err == nil || !strings.Contains(err.Error(), "knowledge search took too long") || strings.Contains(err.Error(), "canceling statement") {
				test.Fatalf("search timeout answered %v", err)
			}
		})
	}
}
