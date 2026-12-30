package agent

import (
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// keptWhenGoneFixture files, from an earlier pass, two conversations of a
// coding assistant's source (each from its own session file, kept when
// gone), a third whose session will be excluded, and a memory note (not
// kept when gone), all last seen long ago.
func keptWhenGoneFixture(test *testing.T) (db.Database, *Agent, *Run, *models.AgentKnowledgeSource) {
	database, worker, run, source := ingestionPageFixture(test)
	for _, entry := range []computer.ScanEntry{
		{ExternalID: "projects/demo/first.jsonl#turn-1", Kind: "chat", IsKeptWhenGone: true},
		{ExternalID: "projects/demo/second.jsonl#turn-1", Kind: "chat", IsKeptWhenGone: true},
		{ExternalID: "projects/other/third.jsonl#turn-1", Kind: "chat", IsKeptWhenGone: true},
		{ExternalID: "projects/demo/memory/notes.md#notes", Kind: "page"},
	} {
		entry.Hash, entry.Text = entry.ExternalID, "A conversation about the demo."
		if _, err := worker.fileDocument(test.Context(), run, source, entry, ""); err != nil {
			test.Fatal(err)
		}
	}
	dbtest.Exec(test, database, `UPDATE agent_document SET seen_at = '2000-01-01'`)
	return database, worker, run, source
}

// passWith files one page that both begins and ends a pass, then completes
// the pass, and answers the documents left.
func passWith(test *testing.T, database db.Database, worker *Agent, run *Run, source *models.AgentKnowledgeSource, page ingestPage) string {
	started := time.Now().Add(-time.Minute)
	page.IsComplete, page.IsFirstOfPass = true, true
	if _, _, err := worker.fileComputerPage(test.Context(), run, source, page, nil); err != nil {
		test.Fatal(err)
	}
	cursor := map[string]any{cursorPassSeen: len(page.Entries), cursorPassStarted: started.Format(time.RFC3339), cursorPassMarksGone: true}
	if _, err := worker.completeIngestPass(test.Context(), source, cursor, started, db.SourceCounts{}); err != nil {
		test.Fatal(err)
	}
	return dbtest.QueryString(test, database, `SELECT string_agg(external_id, ' ' ORDER BY external_id) FROM agent_document`)
}

// A conversation whose file was deleted from the computer outlives the
// file. A conversation whose file is still there but no longer read (the
// source's exclude setting now matches it) goes, and so does a memory
// note whose file was deleted, since only conversations are kept.
func TestAConversationOutlivesItsDeletedFile(test *testing.T) {
	test.Parallel()
	database, worker, run, source := keptWhenGoneFixture(test)
	left := passWith(test, database, worker, run, source, ingestPage{
		// The second session and the note were deleted; the third is
		// listed and excluded, so it has no entries.
		KeptContainers: []string{"projects/demo/first.jsonl", "projects/other/third.jsonl"},
		Entries: []computer.ScanEntry{
			{ExternalID: "projects/demo/first.jsonl#turn-1", Kind: "chat", Hash: "projects/demo/first.jsonl#turn-1", Unchanged: true, IsKeptWhenGone: true},
		},
	})
	if left != "projects/demo/first.jsonl#turn-1 projects/demo/second.jsonl#turn-1" {
		test.Fatalf("left %q", left)
	}
}

// A computer that lists none of the conversations' files -- the source
// moved to another computer, or its folder is not there -- keeps them all.
func TestAPassThatListsNoConversationKeepsThemAll(test *testing.T) {
	test.Parallel()
	database, worker, run, source := keptWhenGoneFixture(test)
	left := passWith(test, database, worker, run, source, ingestPage{Entries: []computer.ScanEntry{
		{ExternalID: "projects/elsewhere/new.jsonl#turn-1", Kind: "chat", Hash: "new", Text: "A conversation on the new computer.", IsKeptWhenGone: true},
	}})
	if left != "projects/demo/first.jsonl#turn-1 projects/demo/second.jsonl#turn-1 projects/elsewhere/new.jsonl#turn-1 projects/other/third.jsonl#turn-1" {
		test.Fatalf("left %q", left)
	}
}

// A computer running an older program says nothing about what outlives
// its container: what was marked stays marked and stays, and the rest is
// swept as it always was.
func TestAnOlderComputerTakesNoMarkBack(test *testing.T) {
	test.Parallel()
	database, worker, run, source := keptWhenGoneFixture(test)
	left := passWith(test, database, worker, run, source, ingestPage{Entries: []computer.ScanEntry{
		{ExternalID: "projects/demo/first.jsonl#turn-1", Kind: "chat", Hash: "changed", Text: "A conversation that went on."},
	}})
	if left != "projects/demo/first.jsonl#turn-1 projects/demo/second.jsonl#turn-1 projects/other/third.jsonl#turn-1" {
		test.Fatalf("left %q", left)
	}
	if marked := dbtest.QueryString(test, database, `SELECT count(*)::text FROM agent_document WHERE is_kept_when_gone`); marked != "3" {
		test.Fatalf("%s documents are kept when gone", marked)
	}
}

// Only the page that begins a pass says what the pass listed: a later
// page saying nothing does not keep anything.
func TestOnlyThePageThatBeginsAPassKeepsWhatIsGone(test *testing.T) {
	test.Parallel()
	database, worker, run, source := keptWhenGoneFixture(test)
	page := ingestPage{NextCursor: "", IsComplete: true, Entries: []computer.ScanEntry{
		{ExternalID: "projects/demo/first.jsonl#turn-1", Kind: "chat", Hash: "projects/demo/first.jsonl#turn-1", Unchanged: true, IsKeptWhenGone: true},
	}}
	if _, _, err := worker.fileComputerPage(test.Context(), run, source, page, nil); err != nil {
		test.Fatal(err)
	}
	if kept := dbtest.QueryString(test, database, `SELECT count(*)::text FROM agent_document WHERE seen_at > now() - interval '1 hour'`); kept != "1" {
		test.Fatalf("a later page marked %s documents seen", kept)
	}
}

// A pass begun by an older server, whose first page marked nothing gone,
// is finished by this one: its sweep spares every conversation kept when
// gone, and takes the rest it did not see as before.
func TestAPassBegunBeforeTheUpgradeSparesWhatIsKeptWhenGone(test *testing.T) {
	test.Parallel()
	database, worker, run, source := keptWhenGoneFixture(test)
	started := time.Now().Add(-time.Hour)
	page := ingestPage{IsComplete: true, Entries: []computer.ScanEntry{
		{ExternalID: "projects/demo/first.jsonl#turn-1", Kind: "chat", Hash: "projects/demo/first.jsonl#turn-1", Unchanged: true, IsKeptWhenGone: true},
	}}
	if _, _, err := worker.fileComputerPage(test.Context(), run, source, page, nil); err != nil {
		test.Fatal(err)
	}
	cursor := map[string]any{"after": "projects/demo/", cursorPassSeen: 40, cursorPassStarted: started.Format(time.RFC3339)}
	if _, err := worker.completeIngestPass(test.Context(), source, cursor, started, db.SourceCounts{}); err != nil {
		test.Fatal(err)
	}
	left := dbtest.QueryString(test, database, `SELECT string_agg(external_id, ' ' ORDER BY external_id) FROM agent_document`)
	if left != "projects/demo/first.jsonl#turn-1 projects/demo/second.jsonl#turn-1 projects/other/third.jsonl#turn-1" {
		test.Fatalf("left %q", left)
	}
}

// A pass this server begins says so in the cursor, and the mark goes when
// the pass is done.
func TestAPassThisServerBeginsMarksGone(test *testing.T) {
	test.Parallel()
	source := &models.AgentKnowledgeSource{Kind: models.SourceComputer}
	cursor := map[string]any{}
	if markPassStart(source, cursor, time.Now()).IsZero() || cursor[cursorPassMarksGone] != true {
		test.Fatalf("the pass is not marked: %v", cursor)
	}
	resumed := map[string]any{"after": "projects/demo/", cursorPassStarted: time.Now().Add(-time.Hour).Format(time.RFC3339)}
	markPassStart(source, resumed, time.Now())
	if _, ok := resumed[cursorPassMarksGone]; ok {
		test.Fatal("a pass begun elsewhere is marked as this server's")
	}
}

// Marking a named document kept when gone: an unchanged entry is not
// filed again, so the mark is written beside its seen time.
func TestAnUnchangedEntryIsMarkedKeptWhenGone(test *testing.T) {
	test.Parallel()
	database, worker, run, source := ingestionPageFixture(test)
	if _, err := worker.fileDocument(test.Context(), run, source, computer.ScanEntry{ExternalID: "projects/demo/first.jsonl#turn-1", Kind: "chat", Hash: "same", Text: "A conversation."}, ""); err != nil {
		test.Fatal(err)
	}
	page := ingestPage{NextCursor: "later", Entries: []computer.ScanEntry{
		{ExternalID: "projects/demo/first.jsonl#turn-1", Kind: "chat", Hash: "same", Unchanged: true, IsKeptWhenGone: true},
	}}
	if _, _, err := worker.fileComputerPage(test.Context(), run, source, page, nil); err != nil {
		test.Fatal(err)
	}
	if marked := dbtest.QueryString(test, database, `SELECT is_kept_when_gone::text FROM agent_document`); marked != "true" {
		test.Fatalf("the unchanged conversation is kept when gone: %s", marked)
	}
}
