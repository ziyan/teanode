package agent

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

func TestLessonSearchPlans(t *testing.T) {
	t.Parallel()
	world := newMergeWorld(t)
	database := world.database
	dbtest.Exec(t, database, `INSERT INTO agent_fact (id, agent_id, node_id, number, kind, text, created_at, modified_at)
		SELECT md5(number::text), '`+world.agent.ID+`', '`+world.page.ID+`', number,
		CASE WHEN number % 2000 = 0 THEN 'lesson' ELSE 'plain' END, 'sample', now(), now()
		FROM generate_series(1, 10000) AS number`)
	dbtest.Exec(t, database, `INSERT INTO agent_fact_vector (fact_id, agent_id, model, vector, created_at)
		SELECT id, agent_id, 'sample', ARRAY[1,2,3]::real[], now() FROM agent_fact`)
	dbtest.Exec(t, database, "ANALYZE agent_fact")
	dbtest.Exec(t, database, "ANALYZE agent_fact_vector")
	orderBy := "created_at DESC"
	if database.VectorIndexing() {
		if err := database.EnsureVectorIndex(db.AgentFactTable, "sample", 3); err != nil {
			t.Fatal(err)
		}
		orderBy = "vector::vector(3) <=> '[1,2,3]'::vector(3)"
	}
	for _, query := range []struct {
		predicate string
		limit     string
	}{{knownLesson, "1"}, {liveLesson, "2"}} {
		plan := dbtest.QueryString(t, database, `EXPLAIN (FORMAT JSON) SELECT fact_id FROM agent_fact_vector
		WHERE agent_id = '`+world.agent.ID+`' AND model = 'sample' AND `+query.predicate+`
		ORDER BY `+orderBy+" LIMIT "+query.limit)
		if !strings.Contains(plan, `"Index Name": "agent_fact_lesson"`) || strings.Contains(plan, `"Node Type": "Seq Scan"`) {
			t.Errorf("lesson search should use the partial index: %s", plan)
		}
	}
}
