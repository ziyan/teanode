package db_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestGraphWordSearchKeepsShortQueriesAndPagesTheLongOnes(test *testing.T) {
	database, release := dbtest.AcquireDatabase(test)
	defer release()
	var agentId, targetNodeId, targetFactId string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		agent := graphAgent(test, transaction)
		agentId = agent.ID
		node, err := transaction.PutAgentNode(&models.AgentNode{
			AgentID: agentId, Path: "projects/orchid-lantern", Kind: models.NodeProject, Name: "Orchid Lantern",
		})
		if err != nil {
			test.Fatal(err)
		}
		targetNodeId = node.ID
		fact, err := transaction.AddAgentFact(&models.AgentFact{
			AgentID: agentId, NodeID: node.ID, Kind: models.FactPlain, Text: "Orchid lantern",
		})
		if err != nil {
			test.Fatal(err)
		}
		targetFactId = fact.ID
	})
	// Many common-word rows make the statistics useful, while the target has
	// both a rare word and a project word found in about five percent of rows.
	dbtest.Exec(test, database, fmt.Sprintf(`INSERT INTO "agent_fact"
		("id", "agent_id", "node_id", "number", "kind", "text", "created_at", "modified_at", "search")
		SELECT 'fixture-fact-' || lpad(number::text, 5, '0'), '%s', '%s', number + 1, 'fact',
		'Fixture fact', now(), now(), to_tsvector('simple', CASE
			WHEN number <= 200 THEN 'lantern'
			WHEN number <= 700 THEN 'orchid orchard s'
			ELSE 'orchard basil cedar maple s' END)
		FROM generate_series(1, 10000) AS number`, agentId, targetNodeId))
	dbtest.Exec(test, database, fmt.Sprintf(`INSERT INTO "agent_node"
		("id", "agent_id", "path", "kind", "name", "created_at", "modified_at", "search")
		SELECT 'fixture-node-' || lpad(number::text, 5, '0'), '%s',
		'projects/fixture-' || number, 'project', 'Fixture', now(), now(),
		to_tsvector('simple', CASE
			WHEN number <= 200 THEN 'lantern'
			WHEN number <= 700 THEN 'orchid orchard s'
			ELSE 'orchard basil cedar maple s' END)
		FROM generate_series(1, 10000) AS number`, agentId))
	dbtest.Exec(test, database, fmt.Sprintf(`UPDATE "agent_node" SET "search" = to_tsvector('simple', 'lantern orchid') WHERE "id" = '%s'`, targetNodeId))
	dbtest.Exec(test, database, fmt.Sprintf(`UPDATE "agent_fact" SET "search" = to_tsvector('simple', 'lantern orchid') WHERE "id" = '%s'`, targetFactId))
	dbtest.Exec(test, database, `ANALYZE "agent_node"`)
	dbtest.Exec(test, database, `ANALYZE "agent_fact"`)

	var shortNodes, firstNodes, secondNodes, wholeNodes, unknownNodes []*models.AgentNode
	var shortFacts, firstFacts, secondFacts, wholeFacts, unknownFacts, scriptFacts, commonFacts []*models.AgentFact
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		firstNodes, firstFacts, err = transaction.SearchAgentGraphFrom(agentId, "lantern orchid orchard basil cedar maple", 0, 10)
		if err != nil {
			test.Fatal(err)
		}
		secondNodes, secondFacts, err = transaction.SearchAgentGraphFrom(agentId, "lantern orchid orchard basil cedar maple", 10, 10)
		if err != nil {
			test.Fatal(err)
		}
		wholeNodes, wholeFacts, err = transaction.SearchAgentGraphFrom(agentId, "lantern orchid orchard basil cedar maple", 0, 20)
		if err != nil {
			test.Fatal(err)
		}
		unknownNodes, unknownFacts, err = transaction.SearchAgentGraph(agentId, "unheard orchard basil cedar", 20)
		if err != nil {
			test.Fatal(err)
		}
		if len(firstNodes) == 0 || firstNodes[0].ID != targetNodeId || len(firstFacts) == 0 || firstFacts[0].ID != targetFactId {
			test.Fatal("the fact and page with the project word did not lead")
		}
		if len(secondFacts) != 10 || len(secondNodes) != 10 ||
			graphFactIds(append(firstFacts, secondFacts...)) != graphFactIds(wholeFacts) ||
			graphNodeIds(append(firstNodes, secondNodes...)) != graphNodeIds(wholeNodes) {
			test.Fatal("the next page repeated or changed the first page")
		}
	})
	var mixedApostropheFacts []*models.AgentFact
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		_, mixedApostropheFacts, err = transaction.SearchAgentGraph(agentId, "lantern orchid orchard’s basil cedar maple", 20)
		if err != nil {
			test.Fatal(err)
		}
	})
	if len(mixedApostropheFacts) == 0 || mixedApostropheFacts[0].ID != targetFactId {
		test.Error("a typographic apostrophe prevented the informative words from leading")
	}
	// Repeated rare words can lead the kept-word rank despite another fact
	// holding both query words. Two-word questions retain the old query.
	dbtest.Exec(test, database, fmt.Sprintf(`INSERT INTO "agent_fact"
		("id", "agent_id", "node_id", "number", "kind", "text", "created_at", "modified_at", "search")
		SELECT 'fixture-repeat-' || lpad(number::text, 5, '0'), '%s', '%s', number + 10001,
		'fact', 'Fixture fact', now(), now(), to_tsvector('simple', repeat('lantern ', 8))
		FROM generate_series(1, 25) AS number`, agentId, targetNodeId))
	dbtest.Exec(test, database, fmt.Sprintf(`INSERT INTO "agent_fact"
		("id", "agent_id", "node_id", "number", "kind", "text", "created_at", "modified_at", "search")
		VALUES ('fixture-both', '%s', '%s', 10027, 'fact', 'Fixture fact', now(), now(),
		to_tsvector('simple', 'lantern orchard'))`, agentId, targetNodeId))
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		shortNodes, shortFacts, err = transaction.SearchAgentGraph(agentId, "lantern orchard", 20)
		if err != nil {
			test.Fatal(err)
		}
		_, scriptFacts, err = transaction.SearchAgentGraph(agentId, "lantern orchard basil 織物", 20)
		if err != nil {
			test.Fatal(err)
		}
		_, commonFacts, err = transaction.SearchAgentGraph(agentId, "orchard basil cedar maple", 20)
		if err != nil {
			test.Fatal(err)
		}
	})
	if len(shortFacts) == 0 || shortFacts[0].ID != "fixture-both" {
		test.Fatal("the two-word fixture does not distinguish the rankings")
	}
	read := database.(interface{ RawQueryString(string) (string, error) })
	oldNodeIds, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, importance DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", 'lantern | orchard'::tsquery) AS score, "importance"
		FROM "agent_node" WHERE "agent_id" = '%s' AND "search" @@ 'lantern | orchard'::tsquery
		ORDER BY score DESC, "importance" DESC, "id" ASC LIMIT 20) AS ranked`, agentId))
	if err != nil {
		test.Fatal(err)
	}
	oldFactIds, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, modified_at DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", 'lantern | orchard'::tsquery) AS score, "modified_at"
		FROM "agent_fact" WHERE "agent_id" = '%s' AND NOT "dormant" AND "superseded_by" IS NULL
		AND "search" @@ 'lantern | orchard'::tsquery
		ORDER BY score DESC, "modified_at" DESC, "id" ASC LIMIT 20) AS ranked`, agentId))
	if err != nil {
		test.Fatal(err)
	}
	if graphNodeIds(shortNodes) != oldNodeIds || graphFactIds(shortFacts) != oldFactIds {
		test.Fatal("a two-word query changed its ranking")
	}
	oldLongFact, err := read.RawQueryString(fmt.Sprintf(`SELECT "id" FROM "agent_fact"
		WHERE "agent_id" = '%s' AND NOT "dormant" AND "superseded_by" IS NULL
		AND "search" @@ 'lantern | orchid | orchard | basil | cedar | maple'::tsquery
		ORDER BY ts_rank("search", 'lantern | orchid | orchard | basil | cedar | maple'::tsquery) DESC,
		"modified_at" DESC, "id" ASC LIMIT 1`, agentId))
	if err != nil {
		test.Fatal(err)
	}
	if oldLongFact == targetFactId {
		test.Fatal("the fixture does not distinguish the new ranking")
	}
	unknownQuery := "unheard | orchard | basil | cedar"
	oldUnknownFacts, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, modified_at DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", '%s'::tsquery) AS score, "modified_at"
		FROM "agent_fact" WHERE "agent_id" = '%s' AND NOT "dormant" AND "superseded_by" IS NULL
		AND "search" @@ '%s'::tsquery ORDER BY score DESC, "modified_at" DESC, "id" ASC LIMIT 20) AS ranked`,
		unknownQuery, agentId, unknownQuery))
	if err != nil {
		test.Fatal(err)
	}
	oldUnknownNodes, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, importance DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", '%s'::tsquery) AS score, "importance"
		FROM "agent_node" WHERE "agent_id" = '%s' AND "search" @@ '%s'::tsquery
		ORDER BY score DESC, "importance" DESC, "id" ASC LIMIT 20) AS ranked`,
		unknownQuery, agentId, unknownQuery))
	if err != nil {
		test.Fatal(err)
	}
	if graphFactIds(unknownFacts) != oldUnknownFacts || graphNodeIds(unknownNodes) != oldUnknownNodes {
		test.Fatal("an absent rare word changed the common-word fallback")
	}
	var punctuatedFacts, unpunctuatedFacts, apostropheFacts, accentedFacts []*models.AgentFact
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		_, unpunctuatedFacts, err = transaction.SearchAgentGraph(agentId, "lantern orchid basil cedar maple orchard", 20)
		if err != nil {
			test.Fatal(err)
		}
		_, punctuatedFacts, err = transaction.SearchAgentGraph(agentId, "lantern orchid basil cedar maple orchard.", 20)
		if err != nil {
			test.Fatal(err)
		}
		_, apostropheFacts, err = transaction.SearchAgentGraph(agentId, "orchard’s basil cedar maple", 20)
		if err != nil {
			test.Fatal(err)
		}
	})
	if graphFactIds(punctuatedFacts) != graphFactIds(unpunctuatedFacts) {
		test.Error("a full stop changed the ranking of the same words")
	}
	oldApostropheFacts, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, modified_at DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", words.query) AS score, "modified_at"
		FROM "agent_fact", (SELECT replace(plainto_tsquery('simple', 'orchard’s basil cedar maple')::text,
		' & ', ' | ')::tsquery AS query) AS words
		WHERE "agent_id" = '%s' AND NOT "dormant" AND "superseded_by" IS NULL
		AND "search" @@ words.query ORDER BY score DESC, "modified_at" DESC, "id" ASC LIMIT 20) AS ranked`, agentId))
	if err != nil {
		test.Fatal(err)
	}
	if graphFactIds(apostropheFacts) != oldApostropheFacts {
		test.Fatal("a word made only of common lexemes changed the old ranking")
	}
	dbtest.Exec(test, database, fmt.Sprintf(`UPDATE "agent_fact" SET "search" = to_tsvector('simple', 'lantern orchid café') WHERE "id" = '%s'`, targetFactId))
	dbtest.Exec(test, database, fmt.Sprintf(`UPDATE "agent_node" SET "search" = to_tsvector('simple', 'lantern orchid café') WHERE "id" = '%s'`, targetNodeId))
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		_, accentedFacts, err = transaction.SearchAgentGraph(agentId, "café orchard basil cedar maple", 20)
		if err != nil {
			test.Fatal(err)
		}
	})
	if len(accentedFacts) == 0 || accentedFacts[0].ID != targetFactId {
		test.Error("an accented word did not take the informative-word path")
	}
	oldScriptFacts, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, modified_at DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", words.query) AS score, "modified_at"
		FROM "agent_fact", (SELECT replace(plainto_tsquery('simple', 'lantern orchard basil 織物')::text,
		' & ', ' | ')::tsquery AS query) AS words
		WHERE "agent_id" = '%s' AND NOT "dormant" AND "superseded_by" IS NULL
		AND "search" @@ words.query ORDER BY score DESC, "modified_at" DESC, "id" ASC LIMIT 20) AS ranked`, agentId))
	if err != nil {
		test.Fatal(err)
	}
	if graphFactIds(scriptFacts) != oldScriptFacts {
		test.Fatalf("a query in another script changed its ranking: got %s, want %s", graphFactIds(scriptFacts), oldScriptFacts)
	}
	oldCommonFacts, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, modified_at DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", 'orchard | basil | cedar | maple'::tsquery) AS score, "modified_at"
		FROM "agent_fact" WHERE "agent_id" = '%s' AND NOT "dormant" AND "superseded_by" IS NULL
		AND "search" @@ 'orchard | basil | cedar | maple'::tsquery
		ORDER BY score DESC, "modified_at" DESC, "id" ASC LIMIT 20) AS ranked`, agentId))
	if err != nil {
		test.Fatal(err)
	}
	if graphFactIds(commonFacts) != oldCommonFacts {
		test.Fatal("an all-common question changed its ranking")
	}
	var minorityAgentId string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		agent := graphAgent(test, transaction)
		minorityAgentId = agent.ID
		node, err := transaction.PutAgentNode(&models.AgentNode{
			AgentID: agent.ID, Path: "projects/other", Kind: models.NodeProject, Name: "Other",
		})
		if err != nil {
			test.Fatal(err)
		}
		for _, words := range []string{"orchard basil cedar maple", "lantern"} {
			if _, err := transaction.AddAgentFact(&models.AgentFact{
				AgentID: agent.ID, NodeID: node.ID, Kind: models.FactPlain, Text: words,
			}); err != nil {
				test.Fatal(err)
			}
		}
	})
	dbtest.Exec(test, database, `ANALYZE "agent_fact"`)
	var minorityFacts []*models.AgentFact
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		_, minorityFacts, err = transaction.SearchAgentGraph(minorityAgentId, "lantern orchid orchard basil cedar maple", 20)
		if err != nil {
			test.Fatal(err)
		}
	})
	oldMinorityFacts, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, modified_at DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", 'lantern | orchid | orchard | basil | cedar | maple'::tsquery) AS score, "modified_at"
		FROM "agent_fact" WHERE "agent_id" = '%s' AND NOT "dormant" AND "superseded_by" IS NULL
		AND "search" @@ 'lantern | orchid | orchard | basil | cedar | maple'::tsquery
		ORDER BY score DESC, "modified_at" DESC, "id" ASC LIMIT 20) AS ranked`, minorityAgentId))
	if err != nil {
		test.Fatal(err)
	}
	if graphFactIds(minorityFacts) != oldMinorityFacts {
		test.Fatal("the global word frequencies changed a minority agent's results")
	}
}

func graphNodeIds(nodes []*models.AgentNode) string {
	ids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		ids = append(ids, node.ID)
	}
	return strings.Join(ids, ",")
}

func graphFactIds(facts []*models.AgentFact) string {
	ids := make([]string, 0, len(facts))
	for _, fact := range facts {
		ids = append(ids, fact.ID)
	}
	return strings.Join(ids, ",")
}

func TestGraphWordSearchKeepsSmallTablesUnchanged(test *testing.T) {
	database, release := dbtest.AcquireDatabase(test)
	defer release()
	var agentId, nodeId string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		agent := graphAgent(test, transaction)
		agentId = agent.ID
		node, err := transaction.PutAgentNode(&models.AgentNode{
			AgentID: agent.ID, Path: "projects/fixture", Kind: models.NodeProject, Name: "Fixture",
		})
		if err != nil {
			test.Fatal(err)
		}
		nodeId = node.ID
	})
	dbtest.Exec(test, database, fmt.Sprintf(`INSERT INTO "agent_fact"
		("id", "agent_id", "node_id", "number", "kind", "text", "created_at", "modified_at", "search")
		SELECT 'small-fact-' || number, '%s', '%s', number, 'fact', 'Fixture fact',
		now(), now(), to_tsvector('simple', CASE
			WHEN number = 1 THEN 'lantern'
			WHEN number <= 4 THEN 'orchid'
			WHEN number <= 29 THEN 'orchard basil cedar'
			ELSE 'basil cedar' END)
		FROM generate_series(1, 50) AS number`, agentId, nodeId))
	dbtest.Exec(test, database, `ANALYZE "agent_fact"`)
	var facts []*models.AgentFact
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		_, facts, err = transaction.SearchAgentGraph(agentId, "lantern orchid orchard basil", 20)
		if err != nil {
			test.Fatal(err)
		}
	})
	read := database.(interface{ RawQueryString(string) (string, error) })
	oldFacts, err := read.RawQueryString(fmt.Sprintf(`SELECT string_agg("id", ',' ORDER BY score DESC, modified_at DESC, "id" ASC)
		FROM (SELECT "id", ts_rank("search", 'lantern | orchid | orchard | basil'::tsquery) AS score, "modified_at"
		FROM "agent_fact" WHERE "agent_id" = '%s' AND "search" @@ 'lantern | orchid | orchard | basil'::tsquery
		ORDER BY score DESC, "modified_at" DESC, "id" ASC LIMIT 20) AS ranked`, agentId))
	if err != nil {
		test.Fatal(err)
	}
	if graphFactIds(facts) != oldFacts {
		test.Fatal("frequencies from a small table changed its search")
	}
}
