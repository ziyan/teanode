package ingest

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestAnExactPassStaysExactWhenItsNextPageRunsAfterAStop(test *testing.T) {
	test.Parallel()
	database, worker, run, source := ingestionPageFixture(test)
	for _, name := range []string{"present", "gone"} {
		if _, err := worker.fileDocument(test.Context(), run, source, computer.ScanEntry{ExternalID: name, Kind: "file", Text: "An invented document."}, ""); err != nil {
			test.Fatal(err)
		}
	}
	dbtest.Exec(test, database, "UPDATE agent_document SET seen_at = now() - interval '1 hour'")
	RequestExactScan(source)
	cursor := source.Cursor
	started := markPassStart(source, cursor, time.Now())
	if cursor[cursorPassExact] != true || cursor[cursorExactRequested] != nil {
		test.Fatalf("the pass did not take the exact request: %v", cursor)
	}
	page := Page{NextCursor: "next-page", Entries: []computer.ScanEntry{{ExternalID: "present", Kind: "file", Unchanged: true}}}
	if next, _, err := worker.FileComputerPage(test.Context(), run, source, page, nil); err != nil || next != page.NextCursor {
		test.Fatalf("first page: %q, %v", next, err)
	}
	cursor["after"] = page.NextCursor
	cursor[cursorPassSeen] = 1
	if err := worker.MarkSource(test.Context(), source, cursor, db.SourceCounts{}, true, "", time.Time{}); err != nil {
		test.Fatal(err)
	}
	var resumed *models.AgentKnowledgeSource
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		resumed, err = transaction.GetAgentSource(source.AgentID, source.ID)
		if err != nil {
			test.Fatal(err)
		}
	})
	if resumedAt := markPassStart(resumed, resumed.Cursor, started.Add(time.Hour)); !resumedAt.Equal(started) || resumed.Cursor[cursorPassExact] != true {
		test.Fatalf("resumed pass lost exact mode: %v, %v", resumedAt, resumed.Cursor)
	}
	completion, err := worker.completeIngestPass(test.Context(), resumed, resumed.Cursor, started, db.SourceCounts{})
	if err != nil || completion == nil {
		test.Fatalf("exact pass did not finish: %+v, %v", completion, err)
	}
	if completion.Cursor[cursorPassExact] != nil {
		test.Fatalf("exact pass did not finish: %+v, %v", completion, err)
	}
	if left := dbtest.QueryString(test, database, "SELECT external_id FROM agent_document"); left != "present" {
		test.Fatalf("exact resumed pass left %q", left)
	}
}

func TestPassStartCursorsAreSafeAcrossServerVersions(test *testing.T) {
	test.Parallel()
	now := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	source := &models.AgentKnowledgeSource{Kind: models.SourceComputer}
	current := map[string]any{}
	if started := markPassStart(source, current, now); started.IsZero() {
		test.Fatal("the new pass has no start")
	}
	current["after"] = "next-page"
	encoded, err := json.Marshal(current)
	if err != nil {
		test.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(encoded, &saved); err != nil {
		test.Fatal(err)
	}
	if saved[cursorLegacyPassStarted] != nil || saved["after"] == "" {
		test.Fatalf("an older server could sweep this mid-tree pass: %v", saved)
	}
	if position, err := readDeviceCursor(saved, now.Add(time.Minute)); err != nil || position.PassStartedAt.IsZero() {
		test.Fatalf("the new server cannot resume its own cursor: %+v, %v", position, err)
	}

	legacy := map[string]any{cursorLegacyPassStarted: now.Format(time.RFC3339), "after": "next-page", cursorPassSeen: 1}
	if position, err := readDeviceCursor(legacy, now.Add(time.Minute)); err != nil || position.PassStartedAt.IsZero() {
		test.Fatalf("the new server cannot read an old cursor: %+v, %v", position, err)
	}
	if started := markPassStart(source, legacy, now.Add(time.Minute)); !started.IsZero() || legacy[cursorLegacyPassStarted] != nil {
		test.Fatalf("the old pass could still sweep: %v, %v", started, legacy)
	}
	delete(legacy, "after")
	if started := markPassStart(source, legacy, now.Add(2*time.Minute)); started.IsZero() || legacy[cursorPassStarted] == nil {
		test.Fatalf("the following pass did not gain the new key: %v, %v", started, legacy)
	}
}

func TestARequestDuringAPassIsExactOnlyOnTheNextPass(test *testing.T) {
	test.Parallel()
	source := &models.AgentKnowledgeSource{Kind: models.SourceComputer, Cursor: map[string]any{cursorPassStarted: "2030-01-01T00:00:00Z", "after": "next-page"}}
	RequestExactScan(source)
	if started := markPassStart(source, source.Cursor, time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)); started.IsZero() || source.Cursor[cursorPassExact] != nil || source.Cursor[cursorExactRequested] != true {
		test.Fatalf("an existing pass took a later request: %v, %v", started, source.Cursor)
	}
	delete(source.Cursor, cursorPassStarted)
	delete(source.Cursor, "after")
	if started := markPassStart(source, source.Cursor, time.Date(2030, 1, 3, 0, 0, 0, 0, time.UTC)); started.IsZero() || source.Cursor[cursorPassExact] != true {
		test.Fatalf("the next pass did not take the request: %v, %v", started, source.Cursor)
	}
}

// A pass over a tree writes down when it began, on its first page and
// only there: every page after it reads back what that one wrote, because
// the time the sweep at the end compares against has to be the time the
// walk started and not the time it finished.
func TestAPassWritesDownWhenItBegan(t *testing.T) {
	t.Parallel()
	source := &models.AgentKnowledgeSource{ID: "one", Kind: models.SourceArchive}
	cursor := map[string]any{}

	began := time.Now()
	started := markPassStart(source, cursor, began)
	if started.IsZero() || started.After(began) {
		t.Fatalf("the first page of a pass began at %v, not %v", started, began)
	}
	if cursor[cursorPassStarted] != started.Format(time.RFC3339) {
		t.Fatalf("the cursor says the pass began at %v", cursor[cursorPassStarted])
	}

	// The second page, an hour later and halfway down the tree.
	cursor["after"] = "posts/dev/general.jsonl"
	if again := markPassStart(source, cursor, began.Add(time.Hour)); !again.Equal(started) {
		t.Fatalf("the second page moved the pass's start to %v", again)
	}

	// And the same after the cursor has been through the database, where
	// it is JSON and nothing keeps its Go type.
	stored := map[string]any{cursorPassStarted: cursor[cursorPassStarted], "after": "posts/dev/general.jsonl"}
	if again := markPassStart(source, stored, began.Add(2*time.Hour)); !again.Equal(started) {
		t.Fatalf("a cursor read back from the database began at %v", again)
	}
	if stored[cursorPassExact] != nil {
		t.Fatal("an older cursor unexpectedly became exact")
	}
}

// A pass that was already halfway down the tree when nothing had written
// a start -- the pass running across the upgrade that added this -- takes
// nothing, and leaves the sweeping to the next one, which starts at the
// top.
func TestAPassAlreadyHalfwayDownTakesNothing(t *testing.T) {
	t.Parallel()
	source := &models.AgentKnowledgeSource{ID: "one", Kind: models.SourceComputer}
	cursor := map[string]any{"after": "src/main.go"}
	if started := markPassStart(source, cursor, time.Now()); !started.IsZero() {
		t.Fatalf("a pass resumed mid-tree with nothing written down began at %v", started)
	}
	if _, written := cursor[cursorPassStarted]; written {
		t.Fatalf("it wrote a start down anyway")
	}
}

// Only a source whose pass walks a whole tree may have anything taken
// from it. Sent mail walks backwards through time and stops when the run
// is over, so what it did not name this time it may simply not have
// reached.
func TestOnlyAWholeTreeMayLoseDocuments(t *testing.T) {
	t.Parallel()
	for _, kind := range []models.AgentKnowledgeKind{models.SourceComputer, models.SourceArchive} {
		cursor := map[string]any{}
		if started := markPassStart(&models.AgentKnowledgeSource{ID: "one", Kind: kind}, cursor, time.Now()); started.IsZero() {
			t.Fatalf("a %s source walks its whole tree", kind)
		}
	}
	for _, kind := range []models.AgentKnowledgeKind{models.SourceSent, models.SourceWeb, models.SourceSkill} {
		cursor := map[string]any{}
		if started := markPassStart(&models.AgentKnowledgeSource{ID: "one", Kind: kind}, cursor, time.Now()); !started.IsZero() {
			t.Fatalf("a %s source does not walk a whole tree and may not lose anything", kind)
		}
		if _, written := cursor[cursorPassStarted]; written {
			t.Fatalf("a %s source wrote a pass start down", kind)
		}
	}
}

// Empty and legacy partial passes cannot authorize deletion.
func TestAPassShownNothingTakesNothing(t *testing.T) {
	t.Parallel()
	if shouldSweepIngestPass(map[string]any{cursorPassSeen: 0}, time.Now(), time.Now()) {
		t.Fatal("empty pass authorized sweeping")
	}
	if shouldSweepIngestPass(map[string]any{cursorPassSeen: 4000}, time.Time{}, time.Now()) {
		t.Fatal("legacy partial pass authorized sweeping")
	}
}

// A pass part of whose reading ran out of time did not see everything, so
// it deletes nothing, however much it was shown.
func TestAnUnfinishedPassTakesNothing(t *testing.T) {
	t.Parallel()
	started := time.Now().Add(-time.Hour)
	if !shouldSweepIngestPass(map[string]any{cursorPassSeen: 4000}, started, time.Now()) {
		t.Fatal("a whole pass did not sweep")
	}
	if shouldSweepIngestPass(map[string]any{cursorPassSeen: 4000, cursorPassUnfinished: true}, started, time.Now()) {
		t.Fatal("an unfinished pass authorized sweeping")
	}
}

// What the cursor is keeping comes back from the database as JSON, so a
// number written as an int is read as a float.
func TestACountSurvivesTheCursor(t *testing.T) {
	t.Parallel()
	if count := countInCursor(map[string]any{cursorPassSeen: 12}, cursorPassSeen); count != 12 {
		t.Fatalf("written this run: %d", count)
	}
	if count := countInCursor(map[string]any{cursorPassSeen: float64(12)}, cursorPassSeen); count != 12 {
		t.Fatalf("read back from the database: %d", count)
	}
	if count := countInCursor(map[string]any{cursorPassSeen: "twelve"}, cursorPassSeen); count != 0 {
		t.Fatalf("something that is not a number: %d", count)
	}
	if count := countInCursor(map[string]any{}, cursorPassSeen); count != 0 {
		t.Fatalf("nothing written down at all: %d", count)
	}
}

// A cursor that has never been written is not mid-tree.
//
// It used to be compared against the empty string, and a map value that
// nothing wrote is nil rather than "": every source whose computer was
// detached was told it had a tree half read, kept "there is more" on its
// row, and came round again every fifteen seconds until the computer was
// back -- for a laptop that is closed for the weekend, for days.
func TestACursorWithNothingInItIsNotMidTree(t *testing.T) {
	t.Parallel()
	if partWayThroughTree(map[string]any{}) {
		t.Fatalf("a source that has read nothing is at the beginning, not the middle")
	}
	if partWayThroughTree(map[string]any{cursorPassSeen: 12}) {
		t.Fatalf("what a pass counted says nothing about where it got to")
	}
	if partWayThroughTree(map[string]any{"after": ""}) {
		t.Fatalf("a cursor cleared at the end of the tree is at the beginning again")
	}
	if !partWayThroughTree(map[string]any{"after": "posts/dev/general.jsonl"}) {
		t.Fatalf("a files source that stopped part way down has more to read")
	}
	if !partWayThroughTree(map[string]any{"before": "2026-01-01T00:00:00Z"}) {
		t.Fatalf("and so does a sent source paging back through the years")
	}
}

func TestMonthSpanSaysOneMonthOnce(t *testing.T) {
	t.Parallel()
	july := time.Date(2026, time.July, 3, 0, 0, 0, 0, time.UTC)
	later := time.Date(2026, time.July, 28, 0, 0, 0, 0, time.UTC)
	if got := monthSpan(&july, &later); got != "July 2026" {
		t.Fatalf("one month: %q", got)
	}
	march := time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC)
	if got := monthSpan(&march, &later); got != "March 2024 to July 2026" {
		t.Fatalf("two months: %q", got)
	}
}
