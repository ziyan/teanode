package computer

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Which Codex session runs in which pane, when several panes that herdr
// knows no session for run Codex in one directory. The directory cannot tell
// them apart, so each pane has to show which one is its own: the name Codex
// gave the session, which Codex writes in the terminal's title, or before it
// has a name, having been the only session started just after the pane's
// Codex was. A pane that has shown neither gets none: somebody else's
// conversation is worse than no conversation.

// codexSessionStartWait is how long after its process a Codex's first
// session may start. It takes a few seconds on a busy computer.
const codexSessionStartWait = 15 * time.Second

// codexSharedPane is a pane that shares its directory with another.
type codexSharedPane struct {
	paneID        string
	terminalTitle string
	process       *herdrProcess
	directories   []string
}

// findSharedDirectoryCodexSessions is the session of each of these panes, by
// pane, for those that show which one is theirs, and every session one of
// them shows, also one that two do. Start times are compared only when that
// of every pane is known: isEveryPaneRead is whether these are all of them.
func findSharedDirectoryCodexSessions(home string, panes []*codexSharedPane, isEveryPaneRead bool, heldIds map[string]bool) (map[string]string, map[string]bool) {
	sessionNames := readCodexSessionNames(home)
	startedAts := map[string]time.Time{}
	for _, pane := range panes {
		if startedAt, err := processStartedAt(pane.process.ProcessID); err == nil {
			startedAts[pane.paneID] = startedAt
		} else {
			isEveryPaneRead = false
		}
	}
	foundIds := map[string]string{}
	foundCounts := map[string]int{}
	for _, pane := range panes {
		codingSessionId := codexSessionNamedInTitle(home, pane, sessionNames, heldIds)
		if codingSessionId == "" && isEveryPaneRead {
			codingSessionId = codexSessionStartedWith(home, pane, startedAts, sessionNames, heldIds)
		}
		if codingSessionId != "" {
			foundIds[pane.paneID] = codingSessionId
			foundCounts[codingSessionId]++
		}
	}
	shownIds := map[string]bool{}
	for paneId, codingSessionId := range foundIds {
		shownIds[codingSessionId] = true
		if foundCounts[codingSessionId] > 1 {
			delete(foundIds, paneId)
		}
	}
	return foundIds, shownIds
}

// codexSessionNamedInTitle is the one session of the pane's directories whose
// name is in the pane's title, or none.
func codexSessionNamedInTitle(home string, pane *codexSharedPane, sessionNames map[string]string, heldIds map[string]bool) string {
	var foundId string
	for codingSessionId, sessionName := range sessionNames {
		if heldIds[codingSessionId] || !isCodexSessionNameInTitle(pane, sessionName) {
			continue
		}
		path := findTranscript(home, CodingAgentKindCodex, codingSessionId)
		if path == "" {
			continue
		}
		header := readCodexSessionHeader(path)
		if header == nil || !slices.Contains(pane.directories, header.Payload.Cwd) || !isPersonsCodexSession(header) {
			continue
		}
		if foundId != "" {
			return ""
		}
		foundId = codingSessionId
	}
	return foundId
}

// codexSessionStartedWith is the one session started just after the pane's
// Codex, or none when another of the panes started its Codex around then. One
// Codex has named since is not the pane's any more when the title does not say
// that name: the person began another conversation in it.
func codexSessionStartedWith(home string, pane *codexSharedPane, startedAts map[string]time.Time, sessionNames map[string]string, heldIds map[string]bool) string {
	if slices.Contains(pane.process.Argv, "resume") {
		return ""
	}
	startedAt := startedAts[pane.paneID]
	for paneId, otherStartedAt := range startedAts {
		if paneId != pane.paneID && otherStartedAt.Sub(startedAt).Abs() <= codexSessionStartWait+codexSessionStartSlack {
			return ""
		}
	}
	headers := codexSessionsStartedBetween(home, pane.directories, startedAt.Add(-codexSessionStartSlack), startedAt.Add(codexSessionStartWait))
	if len(headers) != 1 || heldIds[headers[0].Payload.ID] {
		return ""
	}
	foundId := headers[0].Payload.ID
	if sessionName := sessionNames[foundId]; sessionName != "" && !isCodexSessionNameInTitle(pane, sessionName) {
		return ""
	}
	return foundId
}

// codexSessionsStartedBetween are the sessions a person started in Codex in
// one of the directories in a short time, which may cross midnight.
func codexSessionsStartedBetween(home string, directories []string, since, until time.Time) []*codexSessionHeader {
	var headers []*codexSessionHeader
	folders := []string{}
	for _, day := range []time.Time{since.Local(), until.Local()} {
		folder := filepath.Join(home, ".codex", "sessions", day.Format("2006"), day.Format("01"), day.Format("02"))
		if slices.Contains(folders, folder) {
			continue
		}
		folders = append(folders, folder)
		paths, _ := filepath.Glob(filepath.Join(folder, "rollout-*.jsonl"))
		for _, path := range paths {
			header := readCodexSessionHeader(path)
			if header != nil && slices.Contains(directories, header.Payload.Cwd) && isPersonsCodexSession(header) &&
				!header.Payload.Timestamp.Before(since) && header.Payload.Timestamp.Before(until) {
				headers = append(headers, header)
			}
		}
	}
	return headers
}

// isCodexSessionNameInTitle is whether a pane's title has a session's name as
// one of its parts, which Codex puts " | " between: "Fix the parser | example".
// The directory's own name is a part too, and is not a session's name. A long
// name is cut in the title and ends in dots.
func isCodexSessionNameInTitle(pane *codexSharedPane, sessionName string) bool {
	parts := strings.Split(pane.terminalTitle, " | ")
	for _, directory := range pane.directories {
		if index := slices.Index(parts, filepath.Base(directory)); index >= 0 {
			parts = slices.Delete(parts, index, index+1)
			break
		}
	}
	// Compared with the dividers around it, for a name may hold one itself.
	if sessionName != "" && strings.Contains(" | "+strings.Join(parts, " | ")+" | ", " | "+sessionName+" | ") {
		return true
	}
	for _, part := range parts {
		for _, dots := range []string{"...", "…"} {
			if beginning, isCut := strings.CutSuffix(part, dots); isCut && len(beginning) >= codexCutNameLeastBytes && strings.HasPrefix(sessionName, beginning) {
				return true
			}
		}
	}
	return false
}

// codexCutNameLeastBytes is how much of a cut name has to be left to
// recognize a session by it.
const codexCutNameLeastBytes = 12

// readCodexSessionNames is what Codex calls each session, by session, from
// the list it adds a line to each time one is named: the last line counts.
func readCodexSessionNames(home string) map[string]string {
	sessionNames := map[string]string{}
	file, err := os.Open(filepath.Join(home, ".codex", "session_index.jsonl"))
	if err != nil {
		return sessionNames
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var line struct {
			ID         string `json:"id"`
			ThreadName string `json:"thread_name"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) == nil && codingSessionIDPattern.MatchString(line.ID) {
			sessionNames[line.ID] = strings.TrimSpace(line.ThreadName)
		}
	}
	return sessionNames
}
