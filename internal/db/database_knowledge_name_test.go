package db_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func sourceNameDatabase(test *testing.T) (db.Database, string) {
	test.Helper()
	database, release := dbtest.AcquireDatabase(test)
	test.Cleanup(release)
	ownerId := dbtest.CreateUser(test, database, "source-name-owner")
	var agentId string
	if err := database.Transaction(func(transaction db.Transaction) error {
		agent, err := transaction.CreateAgent(&models.Agent{UserID: ownerId, Enabled: true, Name: "Fixture Agent"})
		if err == nil {
			agentId = agent.ID
		}
		return err
	}); err != nil {
		test.Fatal(err)
	}
	return database, agentId
}

func putNamedSource(test *testing.T, database db.Database, agentId, name string) *models.AgentKnowledgeSource {
	test.Helper()
	var source *models.AgentKnowledgeSource
	if err := database.Transaction(func(transaction db.Transaction) (err error) {
		source, err = transaction.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: agentId, Kind: models.SourceArchive, Name: name, Enabled: true,
			Specification: models.AgentKnowledgeSpecification{
				Computer: "fixture-computer", Path: "~/fixture-records", Format: models.FormatRecords,
			},
		})
		return err
	}); err != nil {
		test.Fatal(err)
	}
	return source
}

func TestAgentSourceNameLookupRefusesAmbiguity(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	first := putNamedSource(test, database, agentId, "Atlas")
	second := putNamedSource(test, database, agentId, "Other")
	// Existing rows can predate the name check. Keep both and require an exact selection.
	dbtest.Exec(test, database, `UPDATE "agent_source" SET "name" = 'atlas' WHERE "name" = 'Other'`)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		for _, expected := range []struct {
			name string
			id   string
		}{{"Atlas", first.ID}, {"atlas", second.ID}} {
			source, err := transaction.GetAgentSourceByName(agentId, expected.name)
			if err != nil || source == nil || source.ID != expected.id {
				test.Errorf("exact name %q selected %v, error %v; want %s", expected.name, source, err, expected.id)
			}
		}
		source, err := transaction.GetAgentSourceByName(agentId, "ATLAS")
		if source != nil || err == nil {
			test.Fatalf("ambiguous name selected %v, error %v", source, err)
		}
		for _, required := range []string{"Atlas", "atlas", "archive", first.ID, second.ID} {
			if !strings.Contains(err.Error(), required) {
				test.Errorf("ambiguity omits %q: %s", required, err)
			}
		}
		byId, err := transaction.GetAgentSourceByIDOrName(agentId, second.ID)
		if err != nil || byId == nil || byId.ID != second.ID {
			test.Errorf("identifier selected %v, error %v; want %s", byId, err, second.ID)
		}
		exact, err := transaction.GetAgentSourceByExactName(agentId, "ATLAS")
		if err != nil || exact != nil {
			test.Errorf("generated name selected %v, error %v; want no source", exact, err)
		}
	})
}

func TestAgentSourceNameWriteRefusesCaseFoldedDuplicate(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	putNamedSource(test, database, agentId, "Atlas")
	err := database.Transaction(func(transaction db.Transaction) error {
		_, err := transaction.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: agentId, Kind: models.SourceArchive, Name: "atlas", Enabled: true,
			Specification: models.AgentKnowledgeSpecification{
				Computer: "fixture-computer", Path: "~/fixture-records", Format: models.FormatRecords,
			},
		})
		return err
	})
	if err == nil {
		test.Fatal("a second source took the same name without case")
	}
}

func TestAgentSourceRenameRefusesCaseFoldedDuplicate(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	putNamedSource(test, database, agentId, "Atlas")
	second := putNamedSource(test, database, agentId, "Other")
	second.Name = "atlas"
	err := database.Transaction(func(transaction db.Transaction) error {
		_, err := transaction.PutAgentSource(second)
		return err
	})
	if err == nil {
		test.Fatal("renaming a source took another source's case-folded name")
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		stored, err := transaction.GetAgentSource(agentId, second.ID)
		if err != nil || stored == nil || stored.Name != "Other" {
			test.Errorf("refused rename changed the source: %v, %v", stored, err)
		}
	})
}

func TestAgentSourceNameConcurrentWritesStayUnique(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	start := make(chan struct{})
	var wait sync.WaitGroup
	errors := make(chan error, 2)
	for _, name := range []string{"Atlas", "atlas"} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			errors <- database.Transaction(func(transaction db.Transaction) error {
				_, err := transaction.PutAgentSource(&models.AgentKnowledgeSource{
					AgentID: agentId, Kind: models.SourceArchive, Name: name, Enabled: true,
					Specification: models.AgentKnowledgeSpecification{
						Computer: "fixture-computer", Path: "~/fixture-records", Format: models.FormatRecords,
					},
				})
				return err
			})
		}()
	}
	close(start)
	wait.Wait()
	close(errors)
	succeeded := 0
	for err := range errors {
		if err == nil {
			succeeded++
		}
	}
	if succeeded != 1 {
		test.Errorf("%d of two case-folded writes succeeded; want one", succeeded)
	}
}

func TestGeneratedSourceTakesTheNextFreeName(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	putNamedSource(test, database, agentId, "Riverbank")
	for _, wanted := range []string{"Riverbank (2)", "Riverbank (3)"} {
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			created, err := transaction.PutGeneratedAgentSource(&models.AgentKnowledgeSource{
				AgentID: agentId, Kind: models.SourceFinance, Name: "Riverbank", Enabled: true,
				Specification: models.AgentKnowledgeSpecification{Type: "fixture"},
			})
			if err != nil || created.Name != wanted {
				test.Fatalf("generated source was %v, %v; want %q", created, err, wanted)
			}
			selected, err := transaction.GetAgentSourceByName(agentId, wanted)
			if err != nil || selected == nil || selected.ID != created.ID {
				test.Fatalf("%q selected %v, %v", wanted, selected, err)
			}
		})
	}
}

func TestConcurrentGeneratedSourcesTakeDifferentNames(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	start := make(chan struct{})
	results := make(chan *models.AgentKnowledgeSource, 2)
	errors := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			var source *models.AgentKnowledgeSource
			err := database.Transaction(func(transaction db.Transaction) (err error) {
				source, err = transaction.PutGeneratedAgentSource(&models.AgentKnowledgeSource{
					AgentID: agentId, Kind: models.SourceFinance, Name: "Riverbank", Enabled: true,
					Specification: models.AgentKnowledgeSpecification{Type: "fixture"},
				})
				return err
			})
			results <- source
			errors <- err
		}()
	}
	close(start)
	names := map[string]bool{}
	for range 2 {
		if err := <-errors; err != nil {
			test.Fatal(err)
		}
		if source := <-results; source != nil {
			names[source.Name] = true
		}
	}
	if !names["Riverbank"] || !names["Riverbank (2)"] {
		test.Fatalf("generated names: %v", names)
	}
}

func TestExistingSourcesWithTheSameNameCanStillBeSaved(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	first := putNamedSource(test, database, agentId, "Atlas")
	second := putNamedSource(test, database, agentId, "Other")
	dbtest.Exec(test, database, `UPDATE "agent_source" SET "name" = 'Atlas' WHERE "id" = '`+second.ID+`'`)
	for _, sourceId := range []string{first.ID, second.ID} {
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			source, err := transaction.GetAgentSource(agentId, sourceId)
			if err != nil || source == nil {
				test.Fatalf("source %s: %v, %v", sourceId, source, err)
			}
			source.Enabled = !source.Enabled
			if _, err := transaction.PutAgentSource(source); err != nil {
				test.Fatalf("saving source %s without a rename: %s", sourceId, err)
			}
		})
	}
}

func TestPhotoSourceKeepsAPersonsChosenName(test *testing.T) {
	database, agentId := sourceNameDatabase(test)
	chosen := putNamedSource(test, database, agentId, "photos")
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		generated, err := transaction.EnsurePhotoSource(agentId)
		if err != nil || generated == nil || generated.Name != "photos (2)" {
			test.Fatalf("photo source: %v, %v", generated, err)
		}
		for name, wantedId := range map[string]string{"photos": chosen.ID, "photos (2)": generated.ID} {
			selected, err := transaction.GetAgentSourceByName(agentId, name)
			if err != nil || selected == nil || selected.ID != wantedId {
				test.Fatalf("%q selected %v, %v; want %s", name, selected, err, wantedId)
			}
		}
	})
}
