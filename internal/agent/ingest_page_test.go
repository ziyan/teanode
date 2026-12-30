package agent

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/ingest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func ingestionPageFixture(test *testing.T) (db.Database, *Agent, *Run, *models.AgentKnowledgeSource) {
	database, closeDatabase := dbtest.AcquireDatabase(test)
	test.Cleanup(closeDatabase)
	settings := &Settings{Database: database, Storage: &fakeFiles{files: map[string][]byte{}}}
	var source *models.AgentKnowledgeSource
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		owner, err := transaction.CreateUser(&models.User{Username: "fixture-owner"})
		if err != nil {
			test.Fatal(err)
		}
		person, err := transaction.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		source, err = transaction.PutAgentSource(&models.AgentKnowledgeSource{AgentID: person.ID, Name: "Fixture source", Kind: models.SourceArchive, Enabled: true, Specification: models.AgentKnowledgeSpecification{Computer: "fixture-computer", Path: "/fixture", Format: models.FormatRecords}})
		if err != nil {
			test.Fatal(err)
		}
	})
	return database, &Agent{settings: settings}, &Run{settings: settings}, source
}

// An ingest job may run for as long as its slowest page waits.
//
// The first page of a records source runs the folder's refresh script and
// waits thirty-five minutes for it, but the wait selects on the job's own
// context and the job was given ten minutes: the scan was abandoned on
// the deadline every time, and the source never got past its first page.
func TestAnIngestJobOutlastsTheRefreshWait(t *testing.T) {
	t.Parallel()
	if jobTimeout(models.AgentJobIngest) <= ingest.RefreshWait {
		t.Fatalf("an ingest job (%s) outlasts the refresh it waits for (%s)",
			jobTimeout(models.AgentJobIngest), ingest.RefreshWait)
	}
	// And the ordinary wait for a device is well inside it, so a page
	// that is merely slow is not cut short either.
	if jobTimeout(models.AgentJobIngest) <= ingest.DeviceWait {
		t.Fatalf("and outlasts an ordinary scan (%s)", ingest.DeviceWait)
	}
}

var checkoutLine = ingest.CheckoutLine
var componentLine = ingest.ComponentLine
var putKeyedRepositoryFact = ingest.PutKeyedRepositoryFact

func TestIngestionResumesFromStoredPageAfterRestart(t *testing.T) {
	t.Parallel()
	database, _, _, source := ingestionPageFixture(t)
	read := func(isRestart bool) *models.AgentKnowledgeSource {
		configuration := config.Default()
		configuration.Agent.Enabled = true
		settings := &Settings{Database: database, Configuration: func() *config.Configuration { return configuration }, Instance: "test"}
		worker := New(settings)
		run := &Run{settings: settings, Agent: &models.Agent{ID: source.AgentID}, Owner: &models.User{Timezone: "UTC"}, Job: &models.AgentJob{SubjectID: source.ID}}
		device := &fakeComputer{agent: worker, agentId: source.AgentID, answers: func(action string, arguments json.RawMessage) (bool, string) {
			var request computer.ScanArguments
			if action != "scan" || json.Unmarshal(arguments, &request) != nil {
				t.Error("expected scan")
				return false, "invalid request"
			}
			if !isRestart && request.After == "" {
				return true, `{"entries":[{"id":"one","kind":"file","hash":"one","text":"first"}],"next":"page-two"}`
			}
			if request.After != "page-two" {
				t.Errorf("unexpected cursor %q", request.After)
				return false, "wrong cursor"
			}
			if !isRestart {
				return true, `{}`
			}
			return true, `{"entries":[{"id":"two","kind":"file","hash":"two","text":"second"}]}`
		}}
		worker.AttachComputer(source.AgentID, device, ComputerIdentity{Name: source.Specification.Computer, System: "linux", Home: "~"})
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		if err := worker.runIngest(ctx, run); err != nil {
			t.Fatal(err)
		}
		var stored *models.AgentKnowledgeSource
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			var err error
			stored, err = tx.GetAgentSource(source.AgentID, source.ID)
			if err != nil {
				t.Fatal(err)
			}
		})
		return stored
	}
	interrupted := read(false)
	before := errorprefix.ForPerson(errorprefix.Errorf("agent: the computer's answer is not readable: %w", errorprefix.New("agent: source page has no entries field")))
	if interrupted.LastError != before || !interrupted.More || interrupted.Cursor["after"] != "page-two" || interrupted.DocumentCount != 1 {
		t.Fatalf("interrupted at %v with %d documents and %q, expected %q", interrupted.Cursor, interrupted.DocumentCount, interrupted.LastError, before)
	}
	chunkIdFor := func(externalId, text string) string {
		t.Helper()
		var chunkId string
		dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
			document, err := tx.GetAgentDocumentByExternal(source.ID, externalId)
			if err != nil || document == nil {
				t.Fatalf("missing document %q: %v", externalId, err)
			}
			chunks, err := tx.ListAgentChunks(source.AgentID, document.ID)
			if err != nil || len(chunks) != 1 || chunks[0].Text != text {
				t.Fatalf("expected one intact chunk for %q: %v", externalId, err)
			}
			chunkId = chunks[0].ID
		})
		return chunkId
	}
	firstChunkId := chunkIdFor("one", "first")
	finished := read(true)
	if finished.LastError != "" || finished.More || finished.Cursor["after"] != nil || finished.DocumentCount != 2 || finished.ChunkCount != 2 {
		t.Fatalf("finished at %v with %d documents, %d chunks and %q", finished.Cursor, finished.DocumentCount, finished.ChunkCount, finished.LastError)
	}
	if chunkIdFor("one", "first") != firstChunkId || chunkIdFor("two", "second") == firstChunkId {
		t.Fatal("the restart must retain the first chunk and file each document once")
	}
}
