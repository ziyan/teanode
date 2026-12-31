package db_test

import (
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestFactRulesSelectOnlyOldLiveFacts(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	var agentId string
	var older, newer, struck, superseded, replacement *models.AgentFact
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent := graphAgent(t, tx)
		agentId = agent.ID
		page, err := tx.PutAgentNode(&models.AgentNode{AgentID: agentId, Path: "projects/garden", Kind: models.NodeProject, Name: "Garden"})
		if err != nil {
			t.Fatal(err)
		}
		add := func(text string) *models.AgentFact {
			t.Helper()
			fact, err := tx.AddAgentFact(&models.AgentFact{AgentID: agentId, NodeID: page.ID, Text: text})
			if err != nil {
				t.Fatal(err)
			}
			return fact
		}
		older, newer = add("The garden has apricot trees."), add("The garden has a pond.")
		struck, superseded = add("An obsolete map was filed."), add("An earlier list was filed.")
		replacement = add("A current list was filed.")
	})
	for _, fact := range []*models.AgentFact{older, newer, struck, superseded} {
		dbtest.Exec(t, database, `UPDATE agent_fact SET rules_revision = 0 WHERE id = '`+fact.ID+`'`)
	}
	dbtest.Exec(t, database, `UPDATE agent_fact SET dormant = true WHERE id = '`+struck.ID+`'`)
	dbtest.Exec(t, database, `UPDATE agent_fact SET superseded_by = '`+replacement.ID+`' WHERE id = '`+superseded.ID+`'`)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		first, err := tx.ListAgentFactsToRevise(agentId, db.AgentFactRulesRevision, 1)
		if err != nil || len(first) != 1 || first[0].ID != older.ID {
			t.Fatalf("first due fact: %+v, %v", first, err)
		}
		if err := tx.MarkAgentFactsRevised(agentId, []string{older.ID}, db.AgentFactRulesRevision); err != nil {
			t.Fatal(err)
		}
		second, err := tx.ListAgentFactsToRevise(agentId, db.AgentFactRulesRevision, 10)
		if err != nil || len(second) != 1 || second[0].ID != newer.ID {
			t.Fatalf("remaining due fact: %+v, %v", second, err)
		}
		if err := tx.MarkAgentFactsRevised(agentId, []string{newer.ID}, db.AgentFactRulesRevision); err != nil {
			t.Fatal(err)
		}
		last, err := tx.ListAgentFactsToRevise(agentId, db.AgentFactRulesRevision, 10)
		if err != nil || len(last) != 0 {
			t.Fatalf("new, struck or superseded facts became due: %+v, %v", last, err)
		}
	})
}

func TestFactSearchIsWrittenWithItsInsertAndEdit(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	dbtest.Exec(t, database, `CREATE TABLE fact_update_count (updates integer NOT NULL)`)
	dbtest.Exec(t, database, `INSERT INTO fact_update_count VALUES (0)`)
	dbtest.Exec(t, database, `CREATE FUNCTION count_fact_update() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN UPDATE fact_update_count SET updates = updates + 1; RETURN NEW; END $$`)
	dbtest.Exec(t, database, `CREATE TRIGGER count_fact_update AFTER UPDATE ON agent_fact FOR EACH ROW EXECUTE FUNCTION count_fact_update()`)
	var agentId string
	var fact *models.AgentFact
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent := graphAgent(t, tx)
		agentId = agent.ID
		page, err := tx.PutAgentNode(&models.AgentNode{AgentID: agentId, Path: "projects/garden", Kind: models.NodeProject, Name: "Garden"})
		if err != nil {
			t.Fatal(err)
		}
		fact, err = tx.AddAgentFact(&models.AgentFact{AgentID: agentId, NodeID: page.ID, Text: "Orchard tools are kept here."})
		if err != nil {
			t.Fatal(err)
		}
	})
	if writes := dbtest.QueryString(t, database, `SELECT updates::text FROM fact_update_count`); writes != "0" {
		t.Fatalf("inserting a fact made %s extra updates", writes)
	}
	if matches := dbtest.QueryString(t, database, `SELECT count(*)::text FROM agent_fact WHERE search @@ plainto_tsquery('simple', 'orchard')`); matches != "1" {
		t.Fatalf("the inserted fact was not searchable: %s", matches)
	}
	dbtest.Exec(t, database, `UPDATE agent_fact SET rules_revision = 0 WHERE id = '`+fact.ID+`'`)
	dbtest.Exec(t, database, `UPDATE fact_update_count SET updates = 0`)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if _, err := tx.UpdateAgentFact(agentId, fact.ID, func(existing *models.AgentFact) error {
			existing.Text = "Willow tools are kept here."
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
	if writes := dbtest.QueryString(t, database, `SELECT updates::text FROM fact_update_count`); writes != "1" {
		t.Fatalf("editing a fact made %s updates", writes)
	}
	if found := dbtest.QueryString(t, database, `SELECT rules_revision::text || ':' || (search @@ plainto_tsquery('simple', 'willow'))::text || ':' || (search @@ plainto_tsquery('simple', 'orchard'))::text FROM agent_fact`); found != "1:true:false" {
		t.Fatalf("the edited fact has the wrong revision or search: %s", found)
	}
}

func TestFactUseIsWrittenAtMostOncePerTouchInterval(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	var fact *models.AgentFact
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent := graphAgent(t, tx)
		page, err := tx.PutAgentNode(&models.AgentNode{AgentID: agent.ID, Path: "projects/garden", Kind: models.NodeProject, Name: "Garden"})
		if err != nil {
			t.Fatal(err)
		}
		fact, err = tx.AddAgentFact(&models.AgentFact{AgentID: agent.ID, NodeID: page.ID, Text: "The garden has a pond."})
		if err != nil {
			t.Fatal(err)
		}
	})
	first := time.Now().UTC().Truncate(time.Microsecond)
	touch := func(at time.Time) {
		t.Helper()
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			if err := tx.TouchAgentFacts([]string{fact.ID}, at); err != nil {
				t.Fatal(err)
			}
		})
	}
	version := func() string {
		return dbtest.QueryString(t, database, `SELECT xmin::text FROM agent_fact WHERE id = '`+fact.ID+`'`)
	}
	touch(first)
	written := version()
	touch(first.Add(db.TouchInterval / 2))
	if got := version(); got != written {
		t.Fatalf("a second use inside the interval rewrote the fact: %s to %s", written, got)
	}
	touch(first.Add(db.TouchInterval + time.Second))
	if got := version(); got == written {
		t.Fatal("use after the interval did not update the fact")
	}
}
