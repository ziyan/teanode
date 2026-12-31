package memoryjobs

import (
	"fmt"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestRevisionRulesContinueAcrossBuildsAndDreams(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	var owner *models.User
	var agent *models.Agent
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		owner, err = transaction.CreateUser(&models.User{Username: "revision-owner"})
		if err != nil {
			test.Fatal(err)
		}
		agent, err = transaction.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		if err := transaction.EnsureAgentRoots(agent.ID); err != nil {
			test.Fatal(err)
		}
		for index := range 5 {
			page, err := transaction.PutAgentNode(&models.AgentNode{AgentID: agent.ID, Path: fmt.Sprintf("projects/revision-%d", index), Kind: models.NodeProject, Name: fmt.Sprintf("Garden %d", index)})
			if err != nil {
				test.Fatal(err)
			}
			if _, err := transaction.AddAgentFact(&models.AgentFact{AgentID: agent.ID, NodeID: page.ID, Text: fmt.Sprintf("Garden %d grows plum trees.", index)}); err != nil {
				test.Fatal(err)
			}
			if err := transaction.MarkAgentNodeConsolidated(page.ID, time.Now()); err != nil {
				test.Fatal(err)
			}
		}
	})
	worker := &Worker{}
	run := &DreamRun{Run: &Run{Agent: agent, Owner: owner}, Database: func() db.Database { return database }}
	revise := func(revision int) {
		test.Helper()
		worker.dreamRevise(test.Context(), run, &models.AgentDream{}, revision, 2)
	}
	factVersions := func() string {
		test.Helper()
		return dbtest.QueryString(test, database, `SELECT string_agg(id || ':' || xmin::text, ',' ORDER BY id) FROM agent_fact`)
	}
	duePages := func() string {
		test.Helper()
		return dbtest.QueryString(test, database, `SELECT count(*)::text FROM agent_node WHERE path LIKE 'projects/revision-%' AND consolidated_at IS NULL`)
	}
	before := factVersions()
	revise(db.AgentFactRulesRevision)
	if got := factVersions(); got != before || duePages() != "0" {
		test.Fatalf("the first build rewrote current facts or pages: %s, %s", got, duePages())
	}
	dbtest.Exec(test, database, `UPDATE agent_fact SET version = 'fixture-next-build'`)
	before = factVersions()
	revise(db.AgentFactRulesRevision)
	if got := factVersions(); got != before || duePages() != "0" {
		test.Fatalf("the next build rewrote facts under unchanged rules: %s, %s", got, duePages())
	}
	for index, wanted := range []string{"2", "4", "5"} {
		if index == 1 {
			dbtest.Exec(test, database, `UPDATE agent_fact SET version = 'fixture-later-build'`)
		}
		revise(db.AgentFactRulesRevision + 1)
		if got := duePages(); got != wanted {
			test.Fatalf("dream %d made %s pages due, want %s", index+1, got, wanted)
		}
	}
	if due := dbtest.QueryString(test, database, `SELECT count(*)::text FROM agent_fact WHERE rules_revision < 2`); due != "0" {
		test.Fatalf("the rule change left %s facts behind", due)
	}
	dbtest.Exec(test, database, `UPDATE agent_node SET consolidated_at = now() WHERE path LIKE 'projects/revision-%'`)
	before = factVersions()
	revise(db.AgentFactRulesRevision + 1)
	if got := factVersions(); got != before || duePages() != "0" {
		test.Fatalf("a finished revision rewrote facts or pages: %s, %s", got, duePages())
	}
}

func TestFactRulesRevisionDescribesCurrentWording(test *testing.T) {
	test.Parallel()
	if db.AgentFactRulesRevision != 1 {
		test.Fatalf("update the wording examples for revision %d", db.AgentFactRulesRevision)
	}
	for before, want := range map[string]string{
		"1 commits by 1 people, October 2018 to October 2018.": "1 commits by 1 person, October 2018.",
		"A gardener wrote 3 of them, October 2018.":            "A gardener wrote 3 of the commits, October 2018.",
		"The garden has a pond.":                               "The garden has a pond.",
	} {
		if got := ReviseWording(before); got != want {
			test.Fatalf("revision %d said %q for %q, want %q", db.AgentFactRulesRevision, got, before, want)
		}
	}
}
