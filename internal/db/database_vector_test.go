package db_test

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/lib/pq"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestMailNearestFindsSmallMailboxBesideLargeOne(test *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	var largeMailbox, smallMailbox *models.Mailbox
	err := database.Transaction(func(transaction db.Transaction) error {
		owner, err := transaction.CreateUser(&models.User{Username: "fixture"})
		if err != nil {
			return err
		}
		largeMailbox, err = transaction.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Large"})
		if err != nil {
			return err
		}
		smallMailbox, err = transaction.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Small"})
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
	dbtest.Exec(test, database, `INSERT INTO mail (id) SELECT lpad(number::text, 32, '0') FROM generate_series(1, 3600) AS number`)
	const model = "fixture:scoped@3"
	dbtest.Exec(test, database, fmt.Sprintf(`INSERT INTO mail_embedding (mail_id, mailbox_id, model, vector, created_at)
		SELECT lpad(number::text, 32, '0'), %s, %s, ARRAY[1::real, 0::real, 0::real], now()
		FROM generate_series(1, 3500) AS number`, pq.QuoteLiteral(largeMailbox.ID), pq.QuoteLiteral(model)))
	dbtest.Exec(test, database, fmt.Sprintf(`INSERT INTO mail_embedding (mail_id, mailbox_id, model, vector, created_at)
		SELECT lpad(number::text, 32, '0'), %s, %s,
		ARRAY[1::real, ((number - 3500)::real / 1000), 0::real], now()
		FROM generate_series(3501, 3600) AS number`, pq.QuoteLiteral(smallMailbox.ID), pq.QuoteLiteral(model)))
	check := func(stage string) {
		test.Helper()
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			found, err := transaction.Nearest(db.MailEmbeddingTable, smallMailbox.ID, model, []float32{1, 0, 0}, 20, db.VectorQuery{Floor: 0.25})
			if err != nil || len(found) != 20 {
				test.Fatalf("%s: small mailbox returned %d rows: %v", stage, len(found), err)
			}
			if found[0].ID != "00000000000000000000000000003501" {
				test.Fatalf("%s: closest small-mailbox message is %s", stage, found[0].ID)
			}
			for _, row := range found {
				if row.ID < "00000000000000000000000000003501" || row.Score < 0.25 {
					test.Fatalf("%s: result escaped the mailbox or floor: %+v", stage, row)
				}
			}
			otherModel, err := transaction.Nearest(db.MailEmbeddingTable, smallMailbox.ID, "fixture:other@3", []float32{1, 0, 0}, 20, db.VectorQuery{})
			if err != nil || len(otherModel) != 0 {
				test.Fatalf("%s: other model returned %d rows: %v", stage, len(otherModel), err)
			}
			unrelated, err := transaction.Nearest(db.MailEmbeddingTable, smallMailbox.ID, model, []float32{-1, 0, 0}, 20, db.VectorQuery{Floor: 0.25})
			if err != nil || len(unrelated) != 0 {
				test.Fatalf("%s: unrelated query returned %d rows: %v", stage, len(unrelated), err)
			}
		})
	}
	check("without index")
	if err := database.EnsureVectorIndex(db.MailEmbeddingTable, model, 3); err != nil {
		test.Fatal(err)
	}
	check("with index")
}

// An empty vector has no direction: its distance is not a number, which
// PostgreSQL sorts above every score.
func TestMailNearestPutsEmptyVectorsLast(test *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	const model = "fixture:empty@3"
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		owner, err := transaction.CreateUser(&models.User{Username: "fixture"})
		if err != nil {
			test.Fatal(err)
		}
		mailbox, err := transaction.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Empty"})
		if err != nil {
			test.Fatal(err)
		}
		var ids []string
		for _, vector := range [][]float32{{0, 0, 0}, {1, 0.1, 0}} {
			mail, err := transaction.CreateMail(&models.Mail{}, nil)
			if err != nil {
				test.Fatal(err)
			}
			if err := transaction.PutMailEmbedding(mailbox.ID, mail.ID, model, vector); err != nil {
				test.Fatal(err)
			}
			ids = append(ids, mail.ID)
		}
		found, err := transaction.Nearest(db.MailEmbeddingTable, mailbox.ID, model, []float32{1, 0, 0}, 1, db.VectorQuery{Floor: 0.25})
		if err != nil || len(found) != 1 || found[0].ID != ids[1] {
			test.Fatalf("the closest message was not first: %+v %v", found, err)
		}
	})
}

func TestMailNearestRanksDenseVectorsExactly(test *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	var mailbox *models.Mailbox
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		owner, err := transaction.CreateUser(&models.User{Username: "fixture"})
		if err != nil {
			test.Fatal(err)
		}
		mailbox, err = transaction.CreateMailbox(&models.Mailbox{UserID: owner.ID, Name: "Dense"})
		if err != nil {
			test.Fatal(err)
		}
	})
	const dimension = 256
	const groupCount = 16
	const rowsPerGroup = 1024
	const model = "fixture:dense@256"
	dbtest.Exec(test, database, fmt.Sprintf(`INSERT INTO mail (id)
		SELECT lpad(number::text, 32, '0') FROM generate_series(1, %d) AS number`, groupCount*rowsPerGroup))
	type candidate struct {
		id     string
		vector []float32
	}
	groups := make([][]candidate, groupCount)
	queries := make([][]float32, groupCount)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		for group := 0; group < groupCount; group++ {
			generator := rand.New(rand.NewSource(int64(group + 1)))
			base := make([]float32, dimension)
			for index := range base {
				base[index] = float32(generator.NormFloat64())
			}
			queries[group] = base
			for member := 0; member < rowsPerGroup; member++ {
				id := fmt.Sprintf("%032d", group*rowsPerGroup+member+1)
				vector := make([]float32, dimension)
				const amplitude = float32(0.1)
				for index := range vector {
					vector[index] = base[index] + amplitude*float32(generator.NormFloat64())
				}
				if err := transaction.PutMailEmbedding(mailbox.ID, id, model, vector); err != nil {
					test.Fatal(err)
				}
				groups[group] = append(groups[group], candidate{id, vector})
			}
		}
	})
	if err := database.EnsureVectorIndex(db.MailEmbeddingTable, model, dimension); err != nil {
		test.Fatal(err)
	}
	dbtest.Exec(test, database, `ANALYZE mail_embedding`)
	for group, query := range queries {
		test.Run(fmt.Sprintf("group-%d", group), func(test *testing.T) {
			type ranked struct {
				id    string
				score float64
			}
			expected := make([]ranked, 0, rowsPerGroup)
			for _, row := range groups[group] {
				expected = append(expected, ranked{row.id, db.CosineSimilarity(query, row.vector)})
			}
			sort.Slice(expected, func(left, right int) bool {
				if expected[left].score != expected[right].score {
					return expected[left].score > expected[right].score
				}
				return expected[left].id < expected[right].id
			})
			best := make(map[string]bool, 20)
			for _, row := range expected[:20] {
				best[row.id] = true
			}
			dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
				found, err := transaction.Nearest(db.MailEmbeddingTable, mailbox.ID, model, query, 20, db.VectorQuery{Floor: 0.25})
				if err != nil || len(found) != 20 {
					test.Fatalf("nearest found %d rows: %v", len(found), err)
				}
				for _, row := range found {
					if !best[row.ID] {
						test.Fatalf("top 20 includes %s outside the exact top 20", row.ID)
					}
				}
			})
		})
	}
}

// The same question, asked of a database that can rank vectors and one
// that cannot, must come back with the same rows in the same order. That
// is the whole promise of keeping the column a plain array: the index is
// an optimization, never a different answer.
//
// Run against the stock image as well to prove the second half:
//
//	TEST_POSTGRES_IMAGE=postgres:17 make test
func TestVectorRanksTheSameEitherWay(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	indexing := database.VectorIndexing()
	t.Logf("vector indexing: %v", indexing)
	if expected := os.Getenv("TEANODE_TEST_VECTOR"); expected != "" {
		if (expected == "on") != indexing {
			t.Fatalf("this database was expected to have vector indexing %q, and has %v", expected, indexing)
		}
	}

	const width = 64
	const model = "test-embedding@64"

	// Vectors spread around a circle in the first two dimensions, so that
	// which is nearest to which is arithmetic rather than luck.
	made := func(angle float64) []float32 {
		vector := make([]float32, width)
		vector[0] = float32(math.Cos(angle))
		vector[1] = float32(math.Sin(angle))
		source := rand.New(rand.NewSource(int64(angle * 1000)))
		for index := 2; index < width; index++ {
			vector[index] = float32(source.NormFloat64()) * 0.001
		}
		return vector
	}

	var agent *models.Agent
	var nodeIds []string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent = graphAgent(t, tx)
		if err := database.EnsureVectorIndex(db.AgentNodeTable, model, width); err != nil {
			t.Fatalf("EnsureVectorIndex: %s", err)
		}
		for index := 0; index < 24; index++ {
			node, err := tx.PutAgentNode(&models.AgentNode{
				AgentID: agent.ID, Path: "topics/" + string(rune('a'+index)), Kind: models.NodeTopic,
				Name: "Topic " + string(rune('a'+index)),
			})
			if err != nil {
				t.Fatalf("PutAgentNode: %s", err)
			}
			nodeIds = append(nodeIds, node.ID)
			angle := float64(index) * math.Pi / 12
			if err := tx.PutAgentNodeVector(agent.ID, node.ID, model, made(angle)); err != nil {
				t.Fatalf("PutAgentNodeVector: %s", err)
			}
		}
		// The width is remembered, which is what lets the index be built
		// at start without anybody having to say how wide the model is.
		widths, err := tx.ListVectorModels()
		if err != nil {
			t.Fatalf("ListVectorModels: %s", err)
		}
		if widths[model] != width {
			t.Fatalf("the model's width was recorded: %v", widths)
		}
	})

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		// A query a hair off the first vector: its five nearest are the
		// five smallest angles either side of it.
		query := made(0.01)
		found, err := tx.Nearest(db.AgentNodeTable, agent.ID, model, query, 5, db.VectorQuery{Floor: 0.25})
		if err != nil {
			t.Fatalf("Nearest: %s", err)
		}
		if len(found) != 5 {
			t.Fatalf("five nearest, and got %d", len(found))
		}
		if found[0].ID != nodeIds[0] {
			t.Fatalf("the nearest is the one it was aimed at")
		}
		for index := 1; index < len(found); index++ {
			if found[index].Score > found[index-1].Score {
				t.Fatalf("best first: %v", found)
			}
		}
		// Every answer is above the floor, and the floor keeps out what is
		// merely least unrelated: a query at right angles to everything
		// finds nothing rather than the closest of the far away.
		away := make([]float32, width)
		away[2] = 1
		none, err := tx.Nearest(db.AgentNodeTable, agent.ID, model, away, 5, db.VectorQuery{Floor: 0.25})
		if err != nil {
			t.Fatalf("Nearest, away: %s", err)
		}
		if len(none) != 0 {
			t.Fatalf("nothing here is about that: %v", none)
		}
	})

	// Another agent's vectors are never ranked, whichever path runs.
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		other := graphAgent(t, tx)
		found, err := tx.Nearest(db.AgentNodeTable, other.ID, model, made(0.01), 5, db.VectorQuery{Floor: 0.25})
		if err != nil {
			t.Fatalf("Nearest for another agent: %s", err)
		}
		if len(found) != 0 {
			t.Fatalf("somebody else's graph is not searched: %v", found)
		}
	})
}

// Cosine is one function, used by the indexed path's floor and the
// server-side path's ranking alike.
func TestVectorCosine(t *testing.T) {
	t.Parallel()
	same := []float32{1, 0, 0}
	if score := db.CosineSimilarity(same, same); math.Abs(score-1) > 1e-6 {
		t.Fatalf("a vector is itself: %v", score)
	}
	if score := db.CosineSimilarity([]float32{1, 0}, []float32{0, 1}); math.Abs(score) > 1e-6 {
		t.Fatalf("at right angles: %v", score)
	}
	if score := db.CosineSimilarity([]float32{1, 0}, []float32{2, 0}); math.Abs(score-1) > 1e-6 {
		t.Fatalf("length does not matter: %v", score)
	}
	if score := db.CosineSimilarity([]float32{1, 0}, []float32{1, 0, 0}); score != 0 {
		t.Fatalf("two widths are not comparable: %v", score)
	}
	if score := db.CosineSimilarity([]float32{0, 0}, []float32{1, 0}); score != 0 {
		t.Fatalf("a vector of nothing is near nothing: %v", score)
	}
}

func TestVectorIndexesKeepCollidingModelNames(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	if !database.VectorIndexing() {
		test.Skip("vector extension is not installed")
	}
	// A legacy index must survive while distinct new names receive their own indexes.
	dbtest.Exec(test, database, `CREATE INDEX fixture_legacy_vector ON agent_node_vector USING hnsw ((vector::vector(32)) vector_cosine_ops) WHERE model = 'fixture:a'`)
	modelNames := []string{"fixture:a", "fixture-a", "FIXTURE:a", strings.Repeat("prefix", 20) + "a", strings.Repeat("prefix", 20) + "b"}
	for repeat := 0; repeat < 2; repeat++ {
		for _, modelName := range modelNames {
			if err := database.EnsureVectorIndex(db.AgentNodeTable, modelName, 32); err != nil {
				test.Fatal(err)
			}
		}
	}
	// The legacy index serves its own model, so no second one is built
	// beside it; each of the other four names gets its own.
	indexCount := dbtest.QueryString(test, database, `SELECT count(*)::text FROM pg_indexes WHERE tablename = 'agent_node_vector' AND indexdef LIKE '%USING hnsw%'`)
	if indexCount != "5" {
		test.Fatalf("wanted the retained legacy index and four new ones, got %s", indexCount)
	}
	for _, modelName := range modelNames {
		covered := dbtest.QueryString(test, database, `SELECT count(*)::text FROM pg_indexes WHERE tablename = 'agent_node_vector' AND indexdef LIKE '%USING hnsw%' AND indexdef LIKE '%= ' || quote_literal('`+modelName+`') || '::text)'`)
		if covered != "1" {
			test.Fatalf("%q is covered by %s indexes, not one", modelName, covered)
		}
	}
}

// An index for another distance, or another width, is not the index a
// cosine search needs, whatever its predicate says: the right one is built
// beside it.
func TestAVectorIndexForAnotherDistanceIsNotTaken(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	if !database.VectorIndexing() {
		test.Skip("vector extension is not installed")
	}
	dbtest.Exec(test, database, `CREATE INDEX fixture_l2_vector ON agent_node_vector USING hnsw ((vector::vector(32)) vector_l2_ops) WHERE model = 'fixture:l2'`)
	dbtest.Exec(test, database, `CREATE INDEX fixture_wide_vector ON agent_node_vector USING hnsw ((vector::vector(64)) vector_cosine_ops) WHERE model = 'fixture:l2'`)
	if err := database.EnsureVectorIndex(db.AgentNodeTable, "fixture:l2", 32); err != nil {
		test.Fatal(err)
	}
	cosine := dbtest.QueryString(test, database, `SELECT count(*)::text FROM pg_indexes WHERE tablename = 'agent_node_vector' AND indexdef LIKE '%vector(32)) vector_cosine_ops)%' AND indexdef LIKE '%''fixture:l2''::text)'`)
	if cosine != "1" {
		test.Fatalf("a cosine index of width 32 is built beside the other two, and there are %s", cosine)
	}
}

func TestMemoryVectorSearchUsesAndRestoresTableSearchSize(test *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	if !database.VectorIndexing() {
		test.Skip("vector extension is not installed")
	}
	if db.AgentNodeTable.HNSWSearchSize != 200 || db.AgentFactTable.HNSWSearchSize != 200 ||
		db.AgentChunkTable.HNSWSearchSize != 0 || db.AgentOverviewSectionTable.HNSWSearchSize != 0 || db.PhotoVectorTable.HNSWSearchSize != 0 {
		test.Fatal("only page and fact searches should use the larger HNSW search size")
	}
	const dimension = 256
	const groupCount = 4
	const rowsPerGroup = 128
	const model = "fixture:memory@256"
	type candidate struct {
		nodeID string
		factID string
		vector []float32
	}
	groups := make([][]candidate, groupCount)
	queries := make([][]float32, groupCount)
	var agentID string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		agentID = graphAgent(test, transaction).ID
		for group := 0; group < groupCount; group++ {
			generator := rand.New(rand.NewSource(int64(group + 1)))
			base := make([]float32, dimension)
			for index := range base {
				base[index] = float32(generator.NormFloat64())
			}
			queries[group] = base
			for member := 0; member < rowsPerGroup; member++ {
				vector := make([]float32, dimension)
				for index := range vector {
					vector[index] = base[index] + 0.1*float32(generator.NormFloat64())
				}
				node, err := transaction.PutAgentNode(&models.AgentNode{
					AgentID: agentID, Path: fmt.Sprintf("topics/%d-%d", group, member), Kind: models.NodeTopic, Name: "Fixture",
				})
				if err != nil {
					test.Fatal(err)
				}
				fact, err := transaction.AddAgentFact(&models.AgentFact{AgentID: agentID, NodeID: node.ID, Kind: models.FactPlain, Text: "Invented fact."})
				if err != nil {
					test.Fatal(err)
				}
				if err := transaction.PutAgentNodeVector(agentID, node.ID, model, vector); err != nil {
					test.Fatal(err)
				}
				if err := transaction.PutAgentFactVector(agentID, fact.ID, model, vector); err != nil {
					test.Fatal(err)
				}
				groups[group] = append(groups[group], candidate{node.ID, fact.ID, vector})
			}
		}
	})
	for _, table := range []db.VectorTable{db.AgentNodeTable, db.AgentFactTable} {
		if err := database.EnsureVectorIndex(table, model, dimension); err != nil {
			test.Fatal(err)
		}
		dbtest.Exec(test, database, `ANALYZE `+table.Table)
	}
	for group, query := range queries {
		test.Run(fmt.Sprintf("group-%d", group), func(test *testing.T) {
			expected := append([]candidate(nil), groups[group]...)
			sort.Slice(expected, func(left, right int) bool {
				return db.CosineSimilarity(query, expected[left].vector) > db.CosineSimilarity(query, expected[right].vector)
			})
			bestNodes := make(map[string]bool, 20)
			bestFacts := make(map[string]bool, 20)
			for _, row := range expected[:20] {
				bestNodes[row.nodeID] = true
				bestFacts[row.factID] = true
			}
			dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
				for _, table := range []struct {
					vectorTable db.VectorTable
					best        map[string]bool
				}{
					{db.AgentNodeTable, bestNodes},
					{db.AgentFactTable, bestFacts},
				} {
					found, err := transaction.Nearest(table.vectorTable, agentID, model, query, 20,
						db.VectorQuery{Where: []string{"current_setting('hnsw.ef_search') = '200'"}})
					if err != nil || len(found) != 20 {
						test.Fatalf("%s search returned %d rows at size 200: %v", table.vectorTable.Table, len(found), err)
					}
					// The index is approximate and its build partly random.
					matchCount := 0
					for _, row := range found {
						if table.best[row.ID] {
							matchCount++
						}
					}
					if matchCount < 18 {
						test.Fatalf("%s search found %d of the exact top 20", table.vectorTable.Table, matchCount)
					}
					withoutOverride := db.AgentNodeTable
					if table.vectorTable.Table == db.AgentNodeTable.Table {
						withoutOverride = db.AgentFactTable
					}
					withoutOverride.HNSWSearchSize = 0
					unchanged, err := transaction.Nearest(withoutOverride, agentID, model, query, 1,
						db.VectorQuery{Where: []string{"current_setting('hnsw.ef_search') <> '200'"}})
					if err != nil || len(unchanged) != 1 {
						test.Fatalf("the next search inherited the larger size: %v, %v", unchanged, err)
					}
				}
			})
		})
	}
}

// A connection that has not used a vector yet does not know the setting.
func TestMemoryVectorSearchOnANewConnection(test *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if found, err := transaction.Nearest(db.AgentFactTable, "nobody", "fixture:memory@3", []float32{1, 0, 0}, 20, db.VectorQuery{}); err != nil || len(found) != 0 {
			test.Fatalf("the first search of a connection returned %d rows: %v", len(found), err)
		}
	})
}
