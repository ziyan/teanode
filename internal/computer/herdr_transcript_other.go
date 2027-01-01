package computer

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What a line of Antigravity's and of Grok's history says, as turns.

var (
	// antigravityRequest is what the person typed: Antigravity puts the time,
	// changed settings and the like behind it in the same text.
	antigravityRequest = regexp.MustCompile(`(?s)^\s*<USER_REQUEST>\n?(.*?)\n?</USER_REQUEST>`)
	// antigravityResultTimes are the two times every tool result begins with.
	antigravityResultTimes = regexp.MustCompile(`^Created At: \S+\nCompleted At: \S+\n`)
)

// antigravityTurnsOfLine reads a line of transcript_full.jsonl, which holds
// one step. A step that calls tools does not name the calls: their results
// are the steps that follow it, in the same order.
func antigravityTurnsOfLine(line []byte) []*HerdrTurn {
	var step struct {
		StepIndex int        `json:"step_index"`
		Source    string     `json:"source"`
		Type      string     `json:"type"`
		CreatedAt *time.Time `json:"created_at"`
		Content   string     `json:"content"`
		ToolCalls []struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"args"`
		} `json:"tool_calls"`
	}
	if err := json.Unmarshal(line, &step); err != nil {
		return nil
	}
	switch {
	case step.Type == "USER_INPUT":
		if step.Source != "USER_EXPLICIT" {
			return nil
		}
		text := step.Content
		if match := antigravityRequest.FindStringSubmatch(text); match != nil {
			text = match[1]
		}
		return withPaths(oneTurn(HerdrTurnRolePerson, text, step.CreatedAt), namedInText(text, ""))
	case step.Source != "MODEL":
		return nil
	case step.Type == "PLANNER_RESPONSE":
		turns := withPaths(oneTurn(HerdrTurnRoleAgent, step.Content, step.CreatedAt), namedInText(step.Content, ""))
		for index, call := range step.ToolCalls {
			turn := toolTurn(call.Name+": "+toolInputLine(call.Args), prettyInput(call.Args), antigravityCallId(step.StepIndex+1+index), step.CreatedAt)
			turns = append(turns, withPaths(turn, namedByTool(call.Args, ""))...)
		}
		return turns
	}
	resultText := antigravityResultTimes.ReplaceAllString(step.Content, "")
	return withPaths(toolResult(antigravityCallId(step.StepIndex), resultText), namedInText(resultText, ""))
}

// antigravityCallId is a tool call by the step its result is.
func antigravityCallId(stepIndex int) string {
	return "step-" + strconv.Itoa(stepIndex)
}

// grokTurnsOfLine reads a line of updates.jsonl, which holds one update of
// the Agent Client Protocol. What the agent thinks is left out.
func grokTurnsOfLine(line []byte) []*HerdrTurn {
	var record struct {
		TimestampUS int64 `json:"timestamp_us"`
		Params      struct {
			Update struct {
				SessionUpdate string          `json:"sessionUpdate"`
				ToolCallID    string          `json:"toolCallId"`
				Title         string          `json:"title"`
				Status        string          `json:"status"`
				RawInput      json.RawMessage `json:"rawInput"`
				RawOutput     json.RawMessage `json:"rawOutput"`
				Content       json.RawMessage `json:"content"`
			} `json:"update"`
		} `json:"params"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		return nil
	}
	var at *time.Time
	if record.TimestampUS > 0 {
		moment := time.UnixMicro(record.TimestampUS).UTC()
		at = &moment
	}
	update := record.Params.Update
	switch update.SessionUpdate {
	case "user_message_chunk", "agent_message_chunk":
		role := HerdrTurnRoleAgent
		if update.SessionUpdate == "user_message_chunk" {
			role = HerdrTurnRolePerson
		}
		var content grokText
		if json.Unmarshal(update.Content, &content) != nil {
			return nil
		}
		return withPaths(oneTurn(role, content.Text, at), namedInText(content.Text, ""))
	case "tool_call":
		turn := toolTurn(update.Title+": "+toolInputLine(update.RawInput), prettyInput(update.RawInput), update.ToolCallID, at)
		return withPaths(turn, namedByTool(update.RawInput, ""))
	case "tool_call_update":
		if update.Status != "completed" && update.Status != "failed" {
			return nil
		}
		var parts []struct {
			Content grokText `json:"content"`
		}
		var said []string
		if json.Unmarshal(update.Content, &parts) == nil {
			for _, part := range parts {
				if part.Content.Text != "" {
					said = append(said, part.Content.Text)
				}
			}
		}
		if len(said) == 0 && len(update.RawOutput) > 0 {
			said = append(said, prettyInput(update.RawOutput))
		}
		resultText := strings.Join(said, "\n")
		return withPaths(toolResult(update.ToolCallID, resultText), namedInText(resultText, ""))
	}
	return nil
}

type grokText struct {
	Text string `json:"text"`
}
