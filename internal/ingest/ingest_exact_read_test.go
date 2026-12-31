package ingest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

type exactReadDevice struct {
	test   *testing.T
	pages  []computer.ScanResult
	isAway bool
}

func (self *exactReadDevice) Find(string, string) Device {
	if self.isAway {
		return nil
	}
	return self
}
func (self *exactReadDevice) Claim(string, string, *time.Time) (bool, bool, string) {
	return true, false, ""
}
func (self *exactReadDevice) Release(string, string) {}
func (self *exactReadDevice) Ask(context.Context, string, any, time.Duration) (json.RawMessage, error) {
	self.test.Helper()
	if len(self.pages) == 0 {
		self.test.Fatal("the source read an unexpected page")
	}
	page := self.pages[0]
	self.pages = self.pages[1:]
	encoded, err := json.Marshal(page)
	if err != nil {
		self.test.Fatal(err)
	}
	return encoded, nil
}

type exactReadModel struct{}

func (exactReadModel) EmbeddingModel() (string, bool) { return "", false }
func (exactReadModel) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, nil
}

func exactReadFixture(test *testing.T, pages ...computer.ScanResult) (db.Database, *Service, *Run, *models.AgentKnowledgeSource, *exactReadDevice) {
	test.Helper()
	database, worker, run, source := ingestionPageFixture(test)
	device := &exactReadDevice{test: test, pages: pages}
	worker.devices = device
	worker.model = exactReadModel{}
	worker.helpers.NextRun = func(*models.AgentKnowledgeSource, *models.User) time.Time {
		return time.Now().Add(24 * time.Hour)
	}
	return database, worker, run, source, device
}

func reloadExactReadSource(test *testing.T, database db.Database, source *models.AgentKnowledgeSource) *models.AgentKnowledgeSource {
	test.Helper()
	var current *models.AgentKnowledgeSource
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		current, err = transaction.GetAgentSource(source.AgentID, source.ID)
		if err != nil {
			test.Fatal(err)
		}
	})
	return current
}

func TestASyncDuringAPassRunsTheNextPassAtOnce(test *testing.T) {
	test.Parallel()
	page := computer.ScanResult{Entries: []computer.ScanEntry{{ExternalID: "present", Kind: "file", Unchanged: true}}}
	database, worker, run, source, device := exactReadFixture(test, page, page)
	for _, name := range []string{"present", "gone"} {
		if _, err := worker.fileDocument(test.Context(), run, source, computer.ScanEntry{ExternalID: name, Kind: "file", Text: "An invented document."}, ""); err != nil {
			test.Fatal(err)
		}
	}
	dbtest.Exec(test, database, "UPDATE agent_document SET seen_at = now() - interval '1 hour'")
	cursor := map[string]any{cursorPassStarted: time.Now().Add(-time.Minute).Format(time.RFC3339), "after": "middle", cursorPassSeen: 1}
	source.Cursor = cursor
	RequestExactScan(source)
	if err := worker.MarkSource(test.Context(), source, source.Cursor, db.SourceCounts{}, true, "", time.Now().Add(24*time.Hour)); err != nil {
		test.Fatal(err)
	}
	source = reloadExactReadSource(test, database, source)
	if err := worker.Read(test.Context(), run, source); err != nil {
		test.Fatal(err)
	}
	source = reloadExactReadSource(test, database, source)
	if source.Cursor[cursorExactRequested] != true || source.NextRunAt == nil || source.NextRunAt.After(time.Now().Add(time.Minute)) {
		test.Fatalf("the requested pass was not due after this pass: %+v", source)
	}
	if left := dbtest.QueryString(test, database, "SELECT count(*)::text FROM agent_document"); left != "2" {
		test.Fatalf("the scheduled pass removed %s documents", left)
	}
	device.isAway = true
	if err := worker.Read(test.Context(), run, source); err != nil {
		test.Fatal(err)
	}
	source = reloadExactReadSource(test, database, source)
	if source.Cursor[cursorPassExact] != true || source.NextRunAt == nil || source.NextRunAt.Before(time.Now().Add(time.Minute)) {
		test.Fatalf("the absent computer retried immediately: %+v", source)
	}
	device.isAway = false
	if err := worker.Read(test.Context(), run, source); err != nil {
		test.Fatal(err)
	}
	if left := dbtest.QueryString(test, database, "SELECT external_id FROM agent_document"); left != "present" {
		test.Fatalf("the requested exact pass left %q", left)
	}
	if len(device.pages) != 0 {
		test.Fatal("the requested pass did not read the next page")
	}
}

func TestAnUnfinishedExactPassGetsOnlyOneExactRetry(test *testing.T) {
	test.Parallel()
	unfinished := computer.ScanResult{Entries: []computer.ScanEntry{{ExternalID: "present", Kind: "file", Unchanged: true}}, IsUnfinished: true}
	finished := computer.ScanResult{Entries: []computer.ScanEntry{{ExternalID: "present", Kind: "file", Unchanged: true}}}
	database, worker, run, source, device := exactReadFixture(test, unfinished, unfinished, finished)
	for _, name := range []string{"present", "gone"} {
		if _, err := worker.fileDocument(test.Context(), run, source, computer.ScanEntry{ExternalID: name, Kind: "file", Text: "An invented document."}, ""); err != nil {
			test.Fatal(err)
		}
	}
	dbtest.Exec(test, database, "UPDATE agent_document SET seen_at = now() - interval '1 hour'")
	RequestExactScan(source)
	for pass := range 3 {
		if err := worker.Read(test.Context(), run, source); err != nil {
			test.Fatal(err)
		}
		source = reloadExactReadSource(test, database, source)
		switch pass {
		case 0:
			if source.Cursor[cursorExactRequested] != true || source.Cursor[cursorExactRetry] != true {
				test.Fatalf("the first unfinished pass lost its one exact retry: %v", source.Cursor)
			}
		case 1:
			if source.Cursor[cursorExactRequested] != nil || source.Cursor[cursorExactRetry] != nil {
				test.Fatalf("the second unfinished pass kept asking for exact scans: %v", source.Cursor)
			}
		}
	}
	if left := dbtest.QueryString(test, database, "SELECT count(*)::text FROM agent_document"); left != "2" {
		test.Fatalf("an unfinished pass removed a document: %s", left)
	}
	if len(device.pages) != 0 {
		test.Fatal("the third pass was not read")
	}
}

func TestAFailedExactRequestKeepsItsScheduledRetry(test *testing.T) {
	test.Parallel()
	database, worker, _, source, _ := exactReadFixture(test)
	RequestExactScan(source)
	retry := time.Now().Add(5 * time.Minute)
	if err := worker.MarkSource(test.Context(), source, source.Cursor, db.SourceCounts{}, false, "fixture failure", retry); err != nil {
		test.Fatal(err)
	}
	current := reloadExactReadSource(test, database, source)
	if current.NextRunAt == nil || current.NextRunAt.Before(retry.Add(-time.Second)) || current.NextRunAt.After(retry.Add(time.Second)) {
		test.Fatalf("the failed source retried immediately: %+v", current.NextRunAt)
	}
}
