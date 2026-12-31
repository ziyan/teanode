package computer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Claude Code sessions herdr holds an old conversation for.
//
// Herdr learns which conversation a Claude Code pane shows from a hook of
// its own, and an older version of that hook does not say that /clear began
// another one, so herdr keeps the first. Claude Code itself writes down, for
// each running process, the conversation it is in. That record is read for
// the process in the pane, and what it says replaces what herdr says.

// claudeProcessLookEvery is how often the process in a pane is asked for
// again. Its record is read at every look, so /clear shows at once.
const claudeProcessLookEvery = 15 * time.Second

// claudePaneProcess is the Claude Code last found running in a pane, zero
// when there is none.
type claudePaneProcess struct {
	processId int
	lookedAt  time.Time
}

// claudeProcessRecord is what Claude Code writes down about one running
// process, in its own names.
type claudeProcessRecord struct {
	ProcessID int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Kind      string `json:"kind"`
}

// findClaudeSessions gives each Claude Code pane the conversation its process
// is in, where Claude Code says it. It is called with refreshes held.
func (self *Herdr) findClaudeSessions(ctx context.Context, agents []*herdrAgent) {
	seen := map[string]bool{}
	for _, agent := range agents {
		if agent.Agent != CodingAgentKindClaude {
			continue
		}
		seen[agent.PaneID] = true
		found := self.claudeProcesses[agent.PaneID]
		if found == nil || time.Since(found.lookedAt) >= claudeProcessLookEvery {
			processes, err := self.client.paneProcesses(ctx, agent.PaneID)
			if err != nil {
				continue
			}
			found = &claudePaneProcess{lookedAt: time.Now()}
			for _, process := range processes {
				if readClaudeProcessSession(self.home, process.ProcessID) != "" {
					found.processId = process.ProcessID
					break
				}
			}
			self.claudeProcesses[agent.PaneID] = found
		}
		if codingSessionId := readClaudeProcessSession(self.home, found.processId); codingSessionId != "" {
			agent.AgentSession = &herdrAgentSession{Value: codingSessionId}
		}
	}
	for paneId := range self.claudeProcesses {
		if !seen[paneId] {
			delete(self.claudeProcesses, paneId)
		}
	}
}

// readClaudeProcessSession is the conversation a Claude Code process a person
// talks to is in, by its own record, or empty.
func readClaudeProcessSession(home string, processId int) string {
	if processId <= 0 {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(home, ".claude", "sessions", strconv.Itoa(processId)+".json"))
	if err != nil {
		return ""
	}
	var record claudeProcessRecord
	if json.Unmarshal(data, &record) != nil || record.ProcessID != processId || record.Kind != "interactive" || !codingSessionIdPattern.MatchString(record.SessionID) {
		return ""
	}
	return record.SessionID
}
