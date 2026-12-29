package computer

import (
	"bytes"
	"encoding/json"
	"regexp"
	"time"
)

// codexCommands is the commands a Codex session runs now, from its history: a
// command called and not answered, and one answered with the word that it goes
// on, until a wait for it says that it ended.
type codexCommands struct {
	// startedAt is by the call, and then by the name Codex gave the command
	// that goes on.
	startedAt map[string]time.Time
	// waitedFor is the command each open wait is for.
	waitedFor map[string]string
}

// codexCommandGoesOn is how an answer begins when the command still runs.
var codexCommandGoesOn = regexp.MustCompile(`(?:Script running with cell ID|Process running with session ID) ([A-Za-z0-9:_-]+)`)

// codexAnswerStart is how much of an answer is searched for that: what the
// command printed may quote anything.
const codexAnswerStart = 300

func (self *codexCommands) readLine(line []byte) {
	// Most lines are none of these, and long.
	if !bytes.Contains(line, []byte(`"call_id"`)) && !bytes.Contains(line, []byte(`"task_`)) && !bytes.Contains(line, []byte(`"turn_aborted"`)) {
		return
	}
	var record struct {
		Timestamp time.Time `json:"timestamp"`
		Payload   struct {
			Type      string          `json:"type"`
			Name      string          `json:"name"`
			CallID    string          `json:"call_id"`
			Arguments string          `json:"arguments"`
			Output    json.RawMessage `json:"output"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		return
	}
	if self.startedAt == nil {
		self.startedAt, self.waitedFor = map[string]time.Time{}, map[string]string{}
	}
	payload := &record.Payload
	switch payload.Type {
	case "task_started", "task_complete", "turn_aborted":
		clear(self.startedAt)
		clear(self.waitedFor)
	case "custom_tool_call", "function_call":
		switch payload.Name {
		case "exec", "exec_command", "shell", "shell_command":
			self.startedAt[payload.CallID] = record.Timestamp
		case "wait", "write_stdin":
			var arguments struct {
				CellID    string      `json:"cell_id"`
				SessionID json.Number `json:"session_id"`
			}
			if err := json.Unmarshal([]byte(payload.Arguments), &arguments); err == nil {
				self.waitedFor[payload.CallID] = arguments.CellID + arguments.SessionID.String()
			}
		}
	case "custom_tool_call_output", "function_call_output":
		goesOn := codexCommandGoesOn.FindSubmatch(payload.Output[:min(len(payload.Output), codexAnswerStart)])
		if startedAt, isCommand := self.startedAt[payload.CallID]; isCommand {
			delete(self.startedAt, payload.CallID)
			if goesOn != nil {
				self.startedAt[string(goesOn[1])] = startedAt
			}
		}
		if waitedFor, isWait := self.waitedFor[payload.CallID]; isWait {
			delete(self.waitedFor, payload.CallID)
			if goesOn == nil {
				delete(self.startedAt, waitedFor)
			}
		}
	}
}

// running is how many commands run, and when the oldest started.
func (self *codexCommands) running() (int, *time.Time) {
	var oldestAt *time.Time
	for _, startedAt := range self.startedAt {
		if oldestAt == nil || startedAt.Before(*oldestAt) {
			oldestAt = &startedAt
		}
	}
	return len(self.startedAt), oldestAt
}
