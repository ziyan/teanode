package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

func TestLessonIndexMigration(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	apply := func(file string) {
		t.Helper()
		statement, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		dbtest.Exec(t, database, string(statement))
	}
	const forward = "0298_lesson_index.sql"
	const reverse = "0298_lesson_index.reverse.sql"
	apply(reverse)
	if dbtest.QueryString(t, database, "SELECT (to_regclass('agent_fact_lesson') IS NULL)::text") != "true" {
		t.Fatal("lesson index survived rollback")
	}
	// The migration also runs on installations without pgvector.
	dbtest.Exec(t, database, "DROP EXTENSION IF EXISTS vector")
	apply(forward)
	if !database.VectorIndexing() {
		t.Skip("vector extension unavailable")
	}
	apply(reverse)
	if err := database.EnsureVectorIndex(db.AgentNodeTable, "sample", 3); err != nil {
		t.Fatal(err)
	}
	const indexes = `SELECT string_agg(indexname, ',' ORDER BY indexname) FROM pg_indexes
		WHERE tablename IN ('agent_node_vector','agent_fact_vector') AND indexdef LIKE '%USING hnsw%'`
	for _, definition := range []string{
		"agent_node_vector_v_wide ON agent_node_vector USING hnsw ((vector::vector(4)) vector_cosine_ops) WHERE model = 'sample'",
		"agent_node_vector_v_other ON agent_node_vector USING hnsw ((vector::vector(3)) vector_cosine_ops) WHERE model = 'other'",
		"agent_node_vector_v_distance ON agent_node_vector USING hnsw ((vector::vector(3)) vector_l2_ops) WHERE model = 'sample'",
		"agent_node_vector_v_options ON agent_node_vector USING hnsw ((vector::vector(3)) vector_cosine_ops) WITH (m = 8) WHERE model = 'sample'",
		"agent_fact_vector_v_sample ON agent_fact_vector USING hnsw ((vector::vector(3)) vector_cosine_ops) WHERE model = 'sample'",
	} {
		dbtest.Exec(t, database, "CREATE INDEX "+definition)
	}
	keep := dbtest.QueryString(t, database, indexes)
	dbtest.Exec(t, database, `CREATE INDEX agent_node_vector_v_sample ON agent_node_vector USING hnsw ((vector::vector(3)) vector_cosine_ops) WHERE model = 'sample'`)
	apply(forward)
	if got := dbtest.QueryString(t, database, indexes); got != keep {
		t.Fatalf("got %s, want %s", got, keep)
	}
	apply(reverse)
	if got := dbtest.QueryString(t, database, indexes); got != keep {
		t.Fatalf("after rollback got %s, want %s", got, keep)
	}
}
