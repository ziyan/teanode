package computer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The conversation an Antigravity or a Grok pane is in.
//
// Herdr names a pane's conversation only for a coding agent that has its
// hook. Both of these say it without one: Grok lists the sessions that are
// open with the process each runs in, and Antigravity holds a lock file,
// named after its conversation, open while it is in it.

// agentProcessLookEvery is how often the processes in a pane are asked for
// again. Which conversation they are in is read at every look.
const agentProcessLookEvery = 15 * time.Second

// agentPaneProcesses are the processes last found running in a pane.
type agentPaneProcesses struct {
	processIds []int
	lookedAt   time.Time
}

// findProcessSessions gives each Antigravity and Grok pane the conversation
// its process is in. It is called with refreshes held.
func (self *Herdr) findProcessSessions(ctx context.Context, agents []*herdrAgent) {
	seen := map[string]bool{}
	for _, agent := range agents {
		if agent.Agent != CodingAgentKindAntigravity && agent.Agent != CodingAgentKindGrok {
			continue
		}
		seen[agent.PaneID] = true
		found := self.agentProcesses[agent.PaneID]
		if found == nil || time.Since(found.lookedAt) >= agentProcessLookEvery {
			processes, err := self.client.paneProcesses(ctx, agent.PaneID)
			if err != nil {
				continue
			}
			found = &agentPaneProcesses{lookedAt: time.Now()}
			for _, process := range processes {
				found.processIds = append(found.processIds, process.ProcessID)
			}
			self.agentProcesses[agent.PaneID] = found
		}
		for _, processId := range found.processIds {
			codingSessionId := ""
			if agent.Agent == CodingAgentKindGrok {
				codingSessionId = readGrokProcessSession(self.home, processId)
				if codingSessionId != "" {
					agent.grokStartedAt, _ = processStartedAt(processId)
				}
			} else {
				codingSessionId = readAntigravityProcessSession(self.home, processId)
			}
			if codingSessionId != "" {
				agent.AgentSession = &herdrAgentSession{Value: codingSessionId}
				break
			}
		}
	}
	for paneId := range self.agentProcesses {
		if !seen[paneId] {
			delete(self.agentProcesses, paneId)
		}
	}
}

// readGrokProcessSession is the session Grok says a process has open, or
// empty. The newest, when it says more than one.
func readGrokProcessSession(home string, processId int) string {
	data, err := os.ReadFile(filepath.Join(home, ".grok", "active_sessions.json"))
	if err != nil {
		return ""
	}
	var records []struct {
		SessionID string    `json:"session_id"`
		ProcessID int       `json:"pid"`
		OpenedAt  time.Time `json:"opened_at"`
	}
	if json.Unmarshal(data, &records) != nil {
		return ""
	}
	codingSessionId, openedAt := "", time.Time{}
	for _, record := range records {
		if record.ProcessID == processId && codingSessionIdPattern.MatchString(record.SessionID) && !record.OpenedAt.Before(openedAt) {
			codingSessionId, openedAt = record.SessionID, record.OpenedAt
		}
	}
	return codingSessionId
}

// readAntigravityProcessSession is the conversation whose lock file a process
// holds open, or empty, which it also is where there is no /proc.
func readAntigravityProcessSession(home string, processId int) string {
	descriptors := filepath.Join("/proc", strconv.Itoa(processId), "fd")
	entries, err := os.ReadDir(descriptors)
	if err != nil {
		return ""
	}
	locks := filepath.Join(home, ".gemini", "antigravity-cli", "presence")
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join(descriptors, entry.Name()))
		if err != nil || filepath.Dir(target) != locks {
			continue
		}
		if codingSessionId, isLock := strings.CutSuffix(filepath.Base(target), ".lock"); isLock && codingSessionIdPattern.MatchString(codingSessionId) {
			return codingSessionId
		}
	}
	return ""
}
