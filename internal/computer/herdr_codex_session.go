package computer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Codex sessions herdr was not told of.
//
// Herdr learns which Codex session runs in a pane from Codex's SessionStart
// hook, which reports the pane named in its environment. Codex can run its
// hooks in a background process it shares between sessions, its app server,
// whose environment is that of the pane it was first started from. A later
// session's report then names that first pane, which herdr refuses, and the
// pane is left with no session and its history unread.
//
// Such a session is found from the Codex running in the pane: the session
// it was resumed with, when its command line names one, or else the newest
// session started in its directory since the process started that no other
// pane holds, or for a session chosen from Codex's list to resume, the one
// written to last since then. When two panes with unknown session IDs run
// Codex in the same directory, directory matching cannot assign either
// one. An explicit resume ID, the session's name in the pane's title, the
// time it started, or a lookup from before the other pane appeared can still
// identify a pane (herdr_codex_shared_directory.go).

// codexSessionLookEvery is how often a pane's session is looked for again:
// a new conversation started inside the same Codex is a newer session.
const codexSessionLookEvery = 15 * time.Second

// codexSessionStartSlack is how long before the process started a session
// may say it started, for the start time being read in coarser steps than
// the session's.
const codexSessionStartSlack = 2 * time.Second

// codexSessionDayCount bounds how many days of session folders one look
// reads, for a Codex left running for weeks.
const codexSessionDayCount = 31

// processStartedAt is when a process started; a variable so a test can say.
var processStartedAt = startTimeOfProcess

// processLaunchDirectory is the directory a process was started in; a
// variable so a test can say.
var processLaunchDirectory = launchDirectoryOfProcess

// herdrFoundSession is the session found for one pane, and when.
type herdrFoundSession struct {
	processID       int
	codingSessionID string
	lookedAt        time.Time
}

// codexSessionHeader is the first line of a Codex session's history, in
// Codex's own names.
type codexSessionHeader struct {
	Type    string `json:"type"`
	Payload struct {
		ID             string          `json:"id"`
		Timestamp      time.Time       `json:"timestamp"`
		Cwd            string          `json:"cwd"`
		Originator     string          `json:"originator"`
		Source         json.RawMessage `json:"source"`
		ParentThreadID string          `json:"parent_thread_id"`
		AgentNickname  string          `json:"agent_nickname"`
		AgentRole      string          `json:"agent_role"`
	} `json:"payload"`
}

// findCodexSessions gives each Codex pane herdr knows no session for the
// session found for it. It is called with refreshes held.
func (self *Herdr) findCodexSessions(ctx context.Context, agents []*herdrAgent) {
	self.dropMisreportedCodexSessions(ctx, agents)
	heldIds := map[string]bool{}
	var unreportedAgents []*herdrAgent
	for _, agent := range agents {
		if agent.AgentSession != nil {
			heldIds[agent.AgentSession.Value] = true
		} else if agent.Agent == CodingAgentKindCodex {
			unreportedAgents = append(unreportedAgents, agent)
		}
	}
	// An explicit resume ID identifies its pane even when another Codex
	// shares the directory. Settle those before considering directory hints.
	var unresolvedAgents []*herdrAgent
	paneProcesses := map[string]*herdrProcess{}
	resumeIds := map[string]string{}
	resumeCounts := map[string]int{}
	if len(unreportedAgents) > 1 {
		for _, agent := range unreportedAgents {
			if process := self.codexPaneProcess(ctx, agent.PaneID); process != nil {
				paneProcesses[agent.PaneID] = process
				if resumedId := resumedCodexSession(process.Argv); resumedId != "" {
					resumeIds[agent.PaneID] = resumedId
					resumeCounts[resumedId]++
				}
			}
		}
	}
	for _, agent := range unreportedAgents {
		resumedId := resumeIds[agent.PaneID]
		if resumedId == "" {
			unresolvedAgents = append(unresolvedAgents, agent)
		} else if resumeCounts[resumedId] == 1 && !heldIds[resumedId] {
			agent.AgentSession = &herdrAgentSession{Value: resumedId}
			heldIds[resumedId] = true
		}
	}
	ambiguousPaneIds := ambiguousCodexPanes(unresolvedAgents, paneProcesses)
	self.findAmbiguousCodexSessions(unresolvedAgents, ambiguousPaneIds, paneProcesses, heldIds)
	seen := map[string]bool{}
	for _, agent := range unresolvedAgents {
		seen[agent.PaneID] = true
		found := self.foundSessions[agent.PaneID]
		if ambiguousPaneIds[agent.PaneID] {
			if found == nil || paneProcesses[agent.PaneID] == nil {
				continue
			}
		} else if process := paneProcesses[agent.PaneID]; found == nil ||
			(process != nil && process.ProcessID != found.processID) || time.Since(found.lookedAt) >= codexSessionLookEvery {
			if len(unreportedAgents) == 1 {
				process = self.codexPaneProcess(ctx, agent.PaneID)
			}
			found = self.findLoneCodexSession(agent, process, found, heldIds)
			self.foundSessions[agent.PaneID] = found
		}
		if found.codingSessionID != "" && !heldIds[found.codingSessionID] {
			agent.AgentSession = &herdrAgentSession{Value: found.codingSessionID}
			heldIds[found.codingSessionID] = true
		}
	}
	for paneId := range self.foundSessions {
		if !seen[paneId] {
			delete(self.foundSessions, paneId)
		}
	}
}

// findAmbiguousCodexSessions looks for the sessions of the panes that share
// a directory, and keeps what it finds in foundSessions. A pane that shows
// none keeps the one it was found with before, while the same process runs
// and no other pane shows it: opening another pane should not disconnect it.
func (self *Herdr) findAmbiguousCodexSessions(agents []*herdrAgent, ambiguousPaneIds map[string]bool, paneProcesses map[string]*herdrProcess, heldIds map[string]bool) {
	var panes []*codexSharedPane
	isLookDue, isEveryPaneRead := false, true
	for _, agent := range agents {
		if !ambiguousPaneIds[agent.PaneID] {
			continue
		}
		process := paneProcesses[agent.PaneID]
		if process == nil {
			isEveryPaneRead = false
			continue
		}
		found := self.foundSessions[agent.PaneID]
		if found != nil && found.processID != process.ProcessID {
			delete(self.foundSessions, agent.PaneID)
			found = nil
		}
		if found == nil || time.Since(found.lookedAt) >= codexSessionLookEvery {
			isLookDue = true
		}
		panes = append(panes, &codexSharedPane{paneID: agent.PaneID, terminalTitle: agent.TerminalTitleStripped,
			process: process, directories: codexPaneDirectories(agent, process)})
	}
	if !isLookDue {
		return
	}
	codingSessionIds, shownIds := findSharedDirectoryCodexSessions(self.home, panes, isEveryPaneRead, heldIds)
	for _, pane := range panes {
		codingSessionId := codingSessionIds[pane.paneID]
		if found := self.foundSessions[pane.paneID]; codingSessionId == "" && found != nil && !shownIds[found.codingSessionID] {
			codingSessionId = found.codingSessionID
		}
		self.foundSessions[pane.paneID] = &herdrFoundSession{processID: pane.process.ProcessID, codingSessionID: codingSessionId, lookedAt: time.Now()}
	}
}

// findLoneCodexSession is the session of a pane that shares its directory with
// no other, or none. The newest one in the directory may be that of a pane
// closed since, so the session the title names comes first, and one with a
// name the title does not say does not replace the one found before.
func (self *Herdr) findLoneCodexSession(agent *herdrAgent, process *herdrProcess, previous *herdrFoundSession, heldIds map[string]bool) *herdrFoundSession {
	found := self.findCodexSession(process, heldIds)
	if process == nil || resumedCodexSession(process.Argv) != "" {
		return found
	}
	pane := &codexSharedPane{paneID: agent.PaneID, terminalTitle: agent.TerminalTitleStripped, process: process, directories: codexPaneDirectories(agent, process)}
	sessionNames := readCodexSessionNames(self.home)
	if codingSessionId := codexSessionNamedInTitle(self.home, pane, sessionNames, heldIds); codingSessionId != "" {
		found.codingSessionID = codingSessionId
	} else if sessionName := sessionNames[found.codingSessionID]; sessionName != "" && !isCodexSessionNameInTitle(pane, sessionName) &&
		previous != nil && previous.processID == process.ProcessID && previous.codingSessionID != "" {
		found.codingSessionID = previous.codingSessionID
	}
	return found
}

func (self *Herdr) codexPaneProcess(ctx context.Context, paneId string) *herdrProcess {
	processes, err := self.client.paneProcesses(ctx, paneId)
	if err != nil {
		return nil
	}
	if index := slices.IndexFunc(processes, func(process *herdrProcess) bool { return process.Name == "codex" }); index >= 0 {
		return processes[index]
	}
	return nil
}

// ambiguousCodexPanes are the panes, of those herdr knows no session for,
// that share a directory with another of them. The directories are those a
// pane's session is looked for in: where herdr says its agent runs, and
// where its Codex runs and was started, so two panes that would find the
// same session are both named, though their current directories differ.
func ambiguousCodexPanes(agents []*herdrAgent, paneProcesses map[string]*herdrProcess) map[string]bool {
	ambiguousPaneIds := map[string]bool{}
	if len(agents) < 2 {
		return ambiguousPaneIds
	}
	directoriesByPaneId := map[string][]string{}
	for _, agent := range agents {
		directoriesByPaneId[agent.PaneID] = codexPaneDirectories(agent, paneProcesses[agent.PaneID])
	}
	for index, agent := range agents {
		for _, other := range agents[index+1:] {
			if slices.ContainsFunc(directoriesByPaneId[agent.PaneID], func(directory string) bool {
				return slices.Contains(directoriesByPaneId[other.PaneID], directory)
			}) {
				ambiguousPaneIds[agent.PaneID] = true
				ambiguousPaneIds[other.PaneID] = true
			}
		}
	}
	return ambiguousPaneIds
}

// codexPaneDirectories are the directories a Codex pane's session may have
// been started in: where herdr says its agent runs, and where the pane's
// Codex process runs and was started.
func codexPaneDirectories(agent *herdrAgent, process *herdrProcess) []string {
	directories := []string{}
	for _, directory := range []string{agentDirectory(agent), agent.Cwd} {
		if directory != "" && !slices.Contains(directories, directory) {
			directories = append(directories, directory)
		}
	}
	if process != nil {
		for _, directory := range codexProcessDirectories(process) {
			if !slices.Contains(directories, directory) {
				directories = append(directories, directory)
			}
		}
	}
	return directories
}

// codexProcessDirectories are the directory a Codex process runs in and the
// one it was started in, which differ when the directory was renamed since.
func codexProcessDirectories(codex *herdrProcess) []string {
	directories := []string{codex.Cwd}
	if launchDirectory := processLaunchDirectory(codex.ProcessID); launchDirectory != "" && launchDirectory != codex.Cwd {
		directories = append(directories, launchDirectory)
	}
	return directories
}

// codexSearchDirectories are the directories a Codex process's session is
// looked for in, in order: the one it runs in, then, only when nothing is
// found there, the one it was started in.
func codexSearchDirectories(codex *herdrProcess) [][]string {
	directories := codexProcessDirectories(codex)
	searchDirectories := make([][]string, 0, len(directories))
	for _, directory := range directories {
		searchDirectories = append(searchDirectories, []string{directory})
	}
	return searchDirectories
}

// agentDirectory is the directory an agent runs in, as herdr says it.
func agentDirectory(agent *herdrAgent) string {
	if agent.ForegroundCwd != "" {
		return agent.ForegroundCwd
	}
	return agent.Cwd
}

// findCodexSession is the session of the Codex in one pane, or none.
func (self *Herdr) findCodexSession(codex *herdrProcess, heldIds map[string]bool) *herdrFoundSession {
	found := &herdrFoundSession{lookedAt: time.Now()}
	if codex == nil {
		return found
	}
	found.processID = codex.ProcessID
	if codingSessionId := resumedCodexSession(codex.Argv); codingSessionId != "" {
		found.codingSessionID = codingSessionId
		return found
	}
	startedAt, err := processStartedAt(codex.ProcessID)
	if err != nil || codex.Cwd == "" {
		return found
	}
	since := startedAt.Add(-codexSessionStartSlack)
	// Codex writes down the directory it started in by name. Renamed while
	// Codex runs, the directory has a new name the process follows, and the
	// session is found under the one it started with. The directory it runs
	// in is looked in first: the one it started in is only a hint for a
	// renamed directory, and another session may have started there since.
	for _, directories := range codexSearchDirectories(codex) {
		found.codingSessionID = newestCodexSessionSince(self.home, directories, since, heldIds)
		if found.codingSessionID == "" && slices.Contains(codex.Argv, "resume") {
			found.codingSessionID = newestCodexSessionWrittenSince(self.home, directories, since, heldIds)
		}
		if found.codingSessionID != "" {
			break
		}
	}
	return found
}

// newestCodexSessionWrittenSince is the session a person chose from Codex's
// list to resume ("codex resume" naming none), which started before the
// process did: of theirs in one of the directories, the one written to last since the
// process started that no pane holds, or none.
func newestCodexSessionWrittenSince(home string, directories []string, since time.Time, heldIds map[string]bool) string {
	paths, _ := filepath.Glob(filepath.Join(home, ".codex", "sessions", "*", "*", "*", "rollout-*.jsonl"))
	var newestId string
	var newestWrittenAt time.Time
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || info.ModTime().Before(since) || !info.ModTime().After(newestWrittenAt) {
			continue
		}
		header := readCodexSessionHeader(path)
		if header == nil || !slices.Contains(directories, header.Payload.Cwd) || heldIds[header.Payload.ID] || !isPersonsCodexSession(header) {
			continue
		}
		newestId, newestWrittenAt = header.Payload.ID, info.ModTime()
	}
	return newestId
}

// resumedCodexSession is the session a Codex command line resumes by its
// identifier ("codex resume <id>"), or none.
func resumedCodexSession(argv []string) string {
	for index, argument := range argv {
		if argument != "resume" || index+1 >= len(argv) {
			continue
		}
		next := argv[index+1]
		if !strings.HasPrefix(next, "-") && codingSessionIDPattern.MatchString(next) {
			return next
		}
	}
	return ""
}

// newestCodexSessionSince is the newest session a person started in Codex
// in one of the directories since a time that no pane holds already, or none. Codex
// files a session under the day it started on, by the local clock.
func newestCodexSessionSince(home string, directories []string, since time.Time, heldIds map[string]bool) string {
	var newest *codexSessionHeader
	day := since.Local()
	for dayIndex := 0; dayIndex < codexSessionDayCount && !day.After(time.Now()); dayIndex++ {
		folder := filepath.Join(home, ".codex", "sessions", day.Format("2006"), day.Format("01"), day.Format("02"))
		paths, _ := filepath.Glob(filepath.Join(folder, "rollout-*.jsonl"))
		for _, path := range paths {
			header := readCodexSessionHeader(path)
			if header == nil || !slices.Contains(directories, header.Payload.Cwd) || header.Payload.Timestamp.Before(since) ||
				heldIds[header.Payload.ID] || !isPersonsCodexSession(header) {
				continue
			}
			if newest == nil || header.Payload.Timestamp.After(newest.Payload.Timestamp) {
				newest = header
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	if newest == nil {
		return ""
	}
	return newest.Payload.ID
}

// readCodexSessionHeader is the first line of a session's history, or nil
// when it is not one. Only the first line is read.
func readCodexSessionHeader(path string) *codexSessionHeader {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	var header codexSessionHeader
	if json.NewDecoder(file).Decode(&header) != nil || header.Type != "session_meta" || !codingSessionIDPattern.MatchString(header.Payload.ID) {
		return nil
	}
	return &header
}

// isPersonsCodexSession is whether a session is one a person talks to in
// Codex's terminal interface, which is what runs in a pane: not a "codex
// exec" run (TeaNode's own Codex tool starts those), not a session of the
// Codex app, and not an agent a session started.
func isPersonsCodexSession(header *codexSessionHeader) bool {
	if !slices.Contains(codexTerminalOriginators, header.Payload.Originator) {
		return false
	}
	var source string
	if len(header.Payload.Source) > 0 && json.Unmarshal(header.Payload.Source, &source) != nil {
		// An object: {"subagent": ...}.
		return false
	}
	return source != "exec"
}

// codexTerminalOriginators are what Codex's terminal interface calls itself
// in a session's history, by version.
var codexTerminalOriginators = []string{"codex-tui", "codex_cli_rs"}

// herdrCheckedSession is whether the session herdr reports for a pane is the
// pane's own, as last checked. A verdict resting on evidence, that the
// session started in a directory of the pane or that it belongs to another
// pane, is kept until herdr reports another session for the pane. A verdict
// of "no evidence against it" is looked at again every codexSessionLookEvery,
// for the other pane may start later.
type herdrCheckedSession struct {
	codingSessionID string
	isPanes         bool
	isFinal         bool
	checkedAt       time.Time
}

// dropMisreportedCodexSessions forgets a Codex session herdr reports for a
// pane when there is evidence it belongs to another pane. Codex can report a
// session from a background process it shares between sessions, whose
// environment names the pane it was first started from, so herdr can file
// one pane's session under another; the pane it belongs to then finds it
// held and reads nothing.
//
// A session is not the pane's when the pane's Codex command line resumes a
// different one, whatever the directories say. Otherwise it is the pane's
// when it started in a directory of the pane (where herdr says the agent
// runs, or where the pane's Codex runs or was started). When it did not, it
// may still be the pane's: "codex resume" can pick a session from another
// directory, so the directory alone proves nothing. The report is then
// dropped only when another Codex pane, one herdr reports no session for and
// whose command line names no other, has that directory. A session whose
// history is not there yet, or whose pane's processes cannot be read, is left
// as reported and checked again at the next refresh.
func (self *Herdr) dropMisreportedCodexSessions(ctx context.Context, agents []*herdrAgent) {
	seen := map[string]bool{}
	for _, agent := range agents {
		if agent.Agent != CodingAgentKindCodex || agent.AgentSession == nil || agent.AgentSession.Value == "" {
			continue
		}
		seen[agent.PaneID] = true
		codingSessionId := agent.AgentSession.Value
		checked := self.checkedSessions[agent.PaneID]
		if checked == nil || checked.codingSessionID != codingSessionId || (!checked.isFinal && time.Since(checked.checkedAt) >= codexSessionLookEvery) {
			isPanes, isFinal, isConclusive := self.isPanesCodexSession(ctx, agents, agent, codingSessionId)
			checked = &herdrCheckedSession{codingSessionID: codingSessionId, isPanes: isPanes, isFinal: isFinal, checkedAt: time.Now()}
			if isConclusive {
				self.checkedSessions[agent.PaneID] = checked
			} else {
				delete(self.checkedSessions, agent.PaneID)
			}
		}
		if !checked.isPanes {
			agent.AgentSession = nil
		}
	}
	for paneId := range self.checkedSessions {
		if !seen[paneId] {
			delete(self.checkedSessions, paneId)
		}
	}
}

// isPanesCodexSession says whether a session reported for a pane is the
// pane's. isFinal is whether the verdict rests on evidence, and isConclusive
// is whether it may be kept at all: false while the session's history or the
// pane's processes cannot be read.
func (self *Herdr) isPanesCodexSession(ctx context.Context, agents []*herdrAgent, agent *herdrAgent, codingSessionId string) (isPanes, isFinal, isConclusive bool) {
	path := findTranscript(self.home, CodingAgentKindCodex, codingSessionId)
	if path == "" {
		return true, false, false
	}
	header := readCodexSessionHeader(path)
	if header == nil || header.Payload.Cwd == "" {
		return true, false, false
	}
	processes, err := self.client.paneProcesses(ctx, agent.PaneID)
	if err != nil {
		return true, false, false
	}
	// A command line naming another session settles it, whatever the
	// directories say; one naming this session settles it the other way.
	for _, process := range processes {
		if resumed := resumedCodexSession(process.Argv); process.Name == "codex" && resumed != "" {
			return resumed == codingSessionId, true, true
		}
	}
	if header.Payload.Cwd == agentDirectory(agent) || header.Payload.Cwd == agent.Cwd {
		return true, true, true
	}
	for _, process := range processes {
		if process.Name == "codex" && slices.Contains(codexProcessDirectories(process), header.Payload.Cwd) {
			return true, true, true
		}
	}
	// Another pane sharing the directory is weak evidence: only a Codex pane
	// herdr reports no session for, which is looking for its session and
	// would find this one, and whose command line names no other session.
	for _, other := range agents {
		if other.PaneID != agent.PaneID && other.Agent == CodingAgentKindCodex &&
			(other.AgentSession == nil || other.AgentSession.Value == "") &&
			slices.Contains(codexPaneDirectories(other, self.codexPaneProcess(ctx, other.PaneID)), header.Payload.Cwd) &&
			self.resumedCodexSessionOfPane(ctx, other.PaneID) == "" {
			return false, true, true
		}
	}
	return true, false, true
}

// resumedCodexSessionOfPane is the session the Codex of a pane resumes by
// its command line, or none.
func (self *Herdr) resumedCodexSessionOfPane(ctx context.Context, paneId string) string {
	processes, err := self.client.paneProcesses(ctx, paneId)
	if err != nil {
		return ""
	}
	for _, process := range processes {
		if process.Name == "codex" {
			if resumed := resumedCodexSession(process.Argv); resumed != "" {
				return resumed
			}
		}
	}
	return ""
}
