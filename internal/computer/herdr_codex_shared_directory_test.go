package computer

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func (self *fakeHerdr) setAgentTitle(paneId, title string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	for _, agent := range self.agents {
		if agent["pane_id"] == paneId {
			agent["terminal_title_stripped"] = title
		}
	}
}

// startCodexesAt says when each process started.
func startCodexesAt(t *testing.T, startedAts map[int]time.Time) {
	t.Helper()
	previous := processStartedAt
	processStartedAt = func(processId int) (time.Time, error) {
		startedAt, isKnown := startedAts[processId]
		if !isKnown {
			return time.Time{}, fmt.Errorf("computer: no process %d", processId)
		}
		return startedAt, nil
	}
	t.Cleanup(func() { processStartedAt = previous })
}

func nameCodexSession(t *testing.T, home, codingSessionId, sessionName string) {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(home, ".codex", "session_index.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := fmt.Fprintf(file, `{"id":%q,"thread_name":%q}`+"\n", codingSessionId, sessionName); err != nil {
		t.Fatal(err)
	}
}

// sharedDirectoryForTest is two Codex panes in /work/example herdr knows no
// session for, started so close together that only a name tells them apart.
func sharedDirectoryForTest(t *testing.T, firstTitle, secondTitle string) (home string, fake *fakeHerdr, startedAt time.Time) {
	t.Helper()
	home = t.TempDir()
	fake = startFakeHerdr(t, home)
	startedAt = time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	noLaunchDirectoryForTest(t)
	startCodexesAt(t, map[int]time.Time{200: startedAt, 300: startedAt.Add(4 * time.Second)})
	fake.setAgent("w1:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgent("w2:p1", CodingAgentKindCodex, "idle", "", "")
	fake.setAgentTitle("w1:p1", firstTitle)
	fake.setAgentTitle("w2:p1", secondTitle)
	fake.processes = map[string][]map[string]any{"w1:p1": codexProcess(200, "/work/example"), "w2:p1": codexProcess(300, "/work/example")}
	writeCodexSession(t, home, "session-one", startedAt.Add(2*time.Second), nil)
	writeCodexSession(t, home, "session-two", startedAt.Add(6*time.Second), nil)
	return home, fake, startedAt
}

func expectSessions(t *testing.T, herdr *Herdr, firstId, secondId string) {
	t.Helper()
	if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != firstId {
		t.Errorf("the first pane has %q, wanted %q", got, firstId)
	}
	if got := sessionOfPaneForTest(t, herdr, "w2:p1"); got != secondId {
		t.Errorf("the second pane has %q, wanted %q", got, secondId)
	}
}

func TestCodexPanesInOneDirectoryAreToldApartByTheirTitles(t *testing.T) {
	home, _, startedAt := sharedDirectoryForTest(t, "Paint the fence | example", "Water the roses every sec... | example")
	nameCodexSession(t, home, "session-one", "A first name")
	nameCodexSession(t, home, "session-one", "Paint the fence")
	nameCodexSession(t, home, "session-two", "Water the roses every second day")
	// Named like the directory, and named the same in another directory.
	writeCodexSession(t, home, "session-directory", startedAt.Add(-time.Hour), nil)
	nameCodexSession(t, home, "session-directory", "example")
	writeCodexSession(t, home, "session-elsewhere", startedAt.Add(-time.Hour), map[string]any{"cwd": "/work/other"})
	nameCodexSession(t, home, "session-elsewhere", "Paint the fence")
	herdr := NewHerdr(home)

	expectSessions(t, herdr, "session-one", "session-two")
	read, err := readTurnsForTest(t, herdr, "w2:p1")
	if err != nil || len(read.Turns) != 1 || read.Turns[0].TurnText != "answer of session-two" {
		t.Fatalf("the second pane read %+v, %v", read, err)
	}
}

func TestATitleTwoCodexSessionsHaveTellsNothing(t *testing.T) {
	home, _, _ := sharedDirectoryForTest(t, "Paint the fence | example", "example")
	nameCodexSession(t, home, "session-one", "Paint the fence")
	nameCodexSession(t, home, "session-two", "Paint the fence")
	expectSessions(t, NewHerdr(home), "", "")
}

func TestTwoCodexPanesOfOneTitleGetNone(t *testing.T) {
	home, _, _ := sharedDirectoryForTest(t, "Paint the fence | example", "Paint the fence | example")
	nameCodexSession(t, home, "session-one", "Paint the fence")
	expectSessions(t, NewHerdr(home), "", "")
}

// Before Codex names a session, the time it started tells it, unless another
// pane's Codex started around then.
func TestAnUnnamedCodexSessionIsToldByWhenItStarted(t *testing.T) {
	home, _, startedAt := sharedDirectoryForTest(t, "example", "example")
	expectSessions(t, NewHerdr(home), "", "")

	startCodexesAt(t, map[int]time.Time{200: startedAt, 300: startedAt.Add(time.Hour)})
	writeCodexSession(t, home, "session-two", startedAt.Add(time.Hour+2*time.Second), nil)
	if err := os.Remove(findTranscriptAtForTest(t, home, "session-two", startedAt.Add(6*time.Second))); err != nil {
		t.Fatal(err)
	}
	expectSessions(t, NewHerdr(home), "session-one", "session-two")

	// Named since, and the title says another name or none: the person began
	// another conversation in the pane.
	nameCodexSession(t, home, "session-one", "Paint the fence")
	expectSessions(t, NewHerdr(home), "", "session-two")
}

func findTranscriptAtForTest(t *testing.T, home, codingSessionId string, startedAt time.Time) string {
	t.Helper()
	paths, _ := filepath.Glob(filepath.Join(home, ".codex", "sessions", "*", "*", "*", "rollout-"+startedAt.Format("2006-01-02T15-04-05")+"-"+codingSessionId+".jsonl"))
	if len(paths) != 1 {
		t.Fatalf("%d files of %s", len(paths), codingSessionId)
	}
	return paths[0]
}

// A new conversation in a pane is followed once the title says its name, and
// one another pane shows is not kept.
func TestACodexPaneFollowsItsTitleToAnotherSession(t *testing.T) {
	home, fake, startedAt := sharedDirectoryForTest(t, "Paint the fence | example", "example")
	nameCodexSession(t, home, "session-one", "Paint the fence")
	herdr := NewHerdr(home)
	expectSessions(t, herdr, "session-one", "")

	writeCodexSession(t, home, "session-three", startedAt.Add(time.Hour), nil)
	nameCodexSession(t, home, "session-three", "Sweep the porch")
	fake.setAgentTitle("w1:p1", "Sweep the porch | example")
	fake.setAgentTitle("w2:p1", "Paint the fence | example")
	lookAgainForTest(herdr)
	expectSessions(t, herdr, "session-three", "session-one")

	fake.setAgentTitle("w2:p1", "example")
	fake.setAgentTitle("w1:p1", "Paint the fence | example")
	lookAgainForTest(herdr)
	expectSessions(t, herdr, "session-one", "")
}

func lookAgainForTest(herdr *Herdr) {
	for _, found := range herdr.foundSessions {
		found.lookedAt = time.Time{}
	}
}

// The newest session in the directory is then the closed pane's.
func TestACodexPaneKeepsItsSessionWhenItsNeighborCloses(t *testing.T) {
	for _, isNamed := range []bool{true, false} {
		home, fake, startedAt := sharedDirectoryForTest(t, "example", "Water the roses | example")
		startCodexesAt(t, map[int]time.Time{200: startedAt, 300: startedAt.Add(time.Hour)})
		writeCodexSession(t, home, "session-late", startedAt.Add(time.Hour), nil)
		nameCodexSession(t, home, "session-late", "Water the roses")
		if err := os.Remove(findTranscriptAtForTest(t, home, "session-two", startedAt.Add(6*time.Second))); err != nil {
			t.Fatal(err)
		}
		if isNamed {
			nameCodexSession(t, home, "session-one", "Paint | the fence")
			fake.setAgentTitle("w1:p1", "Paint | the fence | example")
		}
		herdr := NewHerdr(home)
		expectSessions(t, herdr, "session-one", "session-late")

		func() {
			fake.mutex.Lock()
			defer fake.mutex.Unlock()
			fake.agents = fake.agents[:1]
		}()
		lookAgainForTest(herdr)
		if got := sessionOfPaneForTest(t, herdr, "w1:p1"); got != "session-one" {
			t.Errorf("named %v: the pane left has %q", isNamed, got)
		}
	}
}

func TestAnUnreadNeighborLeavesStartTimesUntold(t *testing.T) {
	home, _, startedAt := sharedDirectoryForTest(t, "example", "example")
	startCodexesAt(t, map[int]time.Time{200: startedAt.Add(5 * time.Second)})
	if err := os.Remove(findTranscriptAtForTest(t, home, "session-one", startedAt.Add(2*time.Second))); err != nil {
		t.Fatal(err)
	}
	expectSessions(t, NewHerdr(home), "", "")
}
