package computer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Codex records a child's thread ID in its parent's rollout. The child
// records its own turns in a separate rollout under the same sessions folder.
type codexSubagentHistory struct {
	sessionModelName string
	requestStartedAt *time.Time
	activityState    string
	activityAt       *time.Time
	toolCallCounts   map[string]int
	children         map[string]*codexSubagentActivity
	spawnCalls       map[string]codexSpawnArguments
}

type codexSubagentActivity struct {
	subagent         HerdrSubagent
	activityAt       *time.Time
	lastInteractedAt *time.Time
}

func (self *codexSubagentActivity) setState(subagentState string, activityAt *time.Time) {
	if subagentState == "" || (self.activityAt != nil && activityAt != nil && activityAt.Before(*self.activityAt)) {
		return
	}
	self.subagent.SubagentState, self.activityAt = subagentState, activityAt
	self.subagent.EndedAt = nil
	if subagentState != HerdrSubagentStateRunning {
		self.subagent.EndedAt = activityAt
	}
}

type codexSubagentItem struct {
	Type              string                     `json:"type"`
	ID                string                     `json:"id"`
	Kind              string                     `json:"kind"`
	AgentThreadID     string                     `json:"agent_thread_id"`
	AgentPath         string                     `json:"agent_path"`
	Tool              string                     `json:"tool"`
	Status            string                     `json:"status"`
	SenderThreadID    string                     `json:"sender_thread_id"`
	ReceiverThreadIDs []string                   `json:"receiver_thread_ids"`
	AgentsStates      map[string]json.RawMessage `json:"agents_states"`
	ReceiverAgents    []struct {
		ThreadID      string `json:"thread_id"`
		AgentNickname string `json:"agent_nickname"`
		AgentRole     string `json:"agent_role"`
		AgentType     string `json:"agent_type"`
	} `json:"receiver_agents"`
	Prompt string `json:"prompt"`
	Model  string `json:"model"`
}

type codexSubagentRecord struct {
	Type      string     `json:"type"`
	Timestamp *time.Time `json:"timestamp"`
	Payload   struct {
		Type             string                     `json:"type"`
		ThreadID         string                     `json:"thread_id"`
		Item             *codexSubagentItem         `json:"item"`
		EventID          string                     `json:"event_id"`
		Kind             string                     `json:"kind"`
		AgentThreadID    string                     `json:"agent_thread_id"`
		AgentPath        string                     `json:"agent_path"`
		Error            json.RawMessage            `json:"error"`
		Name             string                     `json:"name"`
		CallID           string                     `json:"call_id"`
		Arguments        string                     `json:"arguments"`
		Output           json.RawMessage            `json:"output"`
		Model            string                     `json:"model"`
		NewThreadID      string                     `json:"new_thread_id"`
		SenderThreadID   string                     `json:"sender_thread_id"`
		NewAgentNickname string                     `json:"new_agent_nickname"`
		NewAgentRole     string                     `json:"new_agent_role"`
		Prompt           string                     `json:"prompt"`
		Status           json.RawMessage            `json:"status"`
		Statuses         map[string]json.RawMessage `json:"statuses"`
	} `json:"payload"`
}

// encryptedTask is a Fernet token, perhaps cut at its end.
var encryptedTask = regexp.MustCompile(`^gAAAA[A-Za-z0-9_-]{40,}[=…]*$`)

type codexSpawnArguments struct {
	Message   string `json:"message"`
	AgentType string `json:"agent_type"`
	Model     string `json:"model"`
}

func (self *codexSubagentHistory) child(subagentId string) *codexSubagentActivity {
	activity := self.children[subagentId]
	if activity == nil {
		activity = &codexSubagentActivity{subagent: HerdrSubagent{
			SubagentID: subagentId, SubagentType: "agent", SubagentState: HerdrSubagentStateRunning, ToolNames: []string{},
		}}
		self.children[subagentId] = activity
	}
	return activity
}

func (self *codexSubagentActivity) started(startedAt *time.Time, spawn codexSpawnArguments, modelName string) {
	if self.subagent.StartedAt == nil {
		self.subagent.StartedAt = startedAt
	}
	// Codex may keep the task encrypted, which says nothing to anybody.
	if spawn.Message != "" && !encryptedTask.MatchString(spawn.Message) {
		self.subagent.TaskText = firstCharacters(strings.Join(strings.Fields(spawn.Message), " "), subagentsTaskCharacters)
	}
	if spawn.AgentType != "" {
		self.subagent.SubagentType = spawn.AgentType
	}
	if modelName == "" {
		modelName = spawn.Model
	}
	if modelName != "" {
		self.subagent.ModelName = modelName
	}
	self.setState(HerdrSubagentStateRunning, startedAt)
}

func codexSubagentStateOf(agentStatus json.RawMessage) string {
	var statusName string
	if json.Unmarshal(agentStatus, &statusName) == nil {
		switch statusName {
		case "pending_init", "running":
			return HerdrSubagentStateRunning
		case "completed":
			return HerdrSubagentStateDone
		case "errored", "interrupted", "shutdown", "not_found":
			return HerdrSubagentStateStopped
		}
	}
	var statusFields map[string]json.RawMessage
	if json.Unmarshal(agentStatus, &statusFields) == nil {
		if _, isCompleted := statusFields["completed"]; isCompleted {
			return HerdrSubagentStateDone
		}
		if _, isErrored := statusFields["errored"]; isErrored {
			return HerdrSubagentStateStopped
		}
	}
	return ""
}

func (self *codexSubagentHistory) recordItem(item *codexSubagentItem, ownerId string, recordedAt *time.Time, spawn codexSpawnArguments) {
	switch item.Type {
	case "SubAgentActivity":
		if !codingSessionIDPattern.MatchString(item.AgentThreadID) || item.AgentThreadID == ownerId {
			return
		}
		child := self.children[item.AgentThreadID]
		if item.Kind == "started" {
			child = self.child(item.AgentThreadID)
		}
		// Interactions can target peers and ancestors.
		if child == nil {
			return
		}
		if item.AgentPath != "" {
			child.subagent.SubagentName = path.Base(item.AgentPath)
		}
		switch item.Kind {
		case "started":
			child.started(recordedAt, spawn, item.Model)
		case "interacted":
			child.lastInteractedAt = recordedAt
		case "completed":
			child.setState(HerdrSubagentStateDone, recordedAt)
		case "interrupted":
			child.setState(HerdrSubagentStateStopped, recordedAt)
		}
	case "CollabAgentToolCall":
		if item.Tool == "spawn_agent" && item.Status == "completed" && (item.SenderThreadID == "" || item.SenderThreadID == ownerId) {
			if item.Prompt != "" {
				spawn.Message = item.Prompt
			}
			for _, subagentId := range item.ReceiverThreadIDs {
				if codingSessionIDPattern.MatchString(subagentId) && subagentId != ownerId {
					self.child(subagentId).started(recordedAt, spawn, item.Model)
				}
			}
		}
		if item.Status == "completed" {
			switch item.Tool {
			case "send_input", "resume_agent", "send_message", "followup_task":
				for _, subagentId := range item.ReceiverThreadIDs {
					if child := self.children[subagentId]; child != nil {
						child.lastInteractedAt = recordedAt
					}
				}
			}
		}
		for _, receiver := range item.ReceiverAgents {
			if child := self.children[receiver.ThreadID]; child != nil {
				if receiver.AgentNickname != "" {
					child.subagent.SubagentName = receiver.AgentNickname
				}
				if receiver.AgentRole != "" {
					child.subagent.SubagentType = receiver.AgentRole
				} else if receiver.AgentType != "" {
					child.subagent.SubagentType = receiver.AgentType
				}
			}
		}
		for subagentId, codexStatus := range item.AgentsStates {
			if child := self.children[subagentId]; child != nil {
				child.setState(codexSubagentStateOf(codexStatus), recordedAt)
			}
		}
	}
}

type cachedCodexSubagentHistory struct {
	fileInfo      os.FileInfo
	parsedThrough int64
	history       *codexSubagentHistory
}

var codexSubagentHistories = struct {
	sync.Mutex
	byPath map[string]cachedCodexSubagentHistory
}{byPath: map[string]cachedCodexSubagentHistory{}}

func lookupCodexSubagentHistory(transcriptPath string) (cachedCodexSubagentHistory, bool) {
	codexSubagentHistories.Lock()
	defer codexSubagentHistories.Unlock()
	cached, isCached := codexSubagentHistories.byPath[transcriptPath]
	return cached, isCached
}

func readCodexSubagentHistory(ctx context.Context, transcriptPath, ownerId string, createdAt *time.Time) (*codexSubagentHistory, error) {
	file, err := os.Open(transcriptPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	fileInfo, err := file.Stat()
	if err != nil {
		return nil, err
	}
	cached, isCached := lookupCodexSubagentHistory(transcriptPath)
	isSameFile := isCached && os.SameFile(cached.fileInfo, fileInfo)
	if isSameFile &&
		cached.fileInfo.Size() == fileInfo.Size() && cached.fileInfo.ModTime().Equal(fileInfo.ModTime()) {
		return cached.history, nil
	}
	var parsedThrough int64
	history := &codexSubagentHistory{
		children: map[string]*codexSubagentActivity{}, toolCallCounts: map[string]int{}, spawnCalls: map[string]codexSpawnArguments{},
	}
	if isSameFile && fileInfo.Size() > cached.fileInfo.Size() {
		// Rollouts append new records. Keep the earlier agents and count
		// only the new tools while the Coding page is polling.
		*history = *cached.history
		history.toolCallCounts = maps.Clone(history.toolCallCounts)
		history.spawnCalls = maps.Clone(history.spawnCalls)
		history.children = make(map[string]*codexSubagentActivity, len(cached.history.children))
		for subagentId, cachedChild := range cached.history.children {
			child := *cachedChild
			history.children[subagentId] = &child
		}
		parsedThrough = cached.parsedThrough
	}
	parsedThrough, err = scanCodexSubagentRecords(ctx, file, parsedThrough, fileInfo.Size(), func(line []byte) {
		history.recordLine(line, ownerId, createdAt)
	})
	if err != nil {
		return nil, err
	}
	codexSubagentHistories.Lock()
	defer codexSubagentHistories.Unlock()
	if len(codexSubagentHistories.byPath) >= subagentsCachedMost {
		codexSubagentHistories.byPath = map[string]cachedCodexSubagentHistory{}
	}
	codexSubagentHistories.byPath[transcriptPath] = cachedCodexSubagentHistory{fileInfo: fileInfo, parsedThrough: parsedThrough, history: history}
	return history, nil
}

// scanCodexSubagentRecords skips oversized lines and stops at the end of
// the last complete record so a partial append is read at the next poll.
func scanCodexSubagentRecords(ctx context.Context, file *os.File, offset, size int64, handle func([]byte)) (int64, error) {
	reader := bufio.NewReaderSize(io.NewSectionReader(file, offset, size-offset), 64<<10)
	parsedThrough := offset
	var line []byte
	var isOversized bool
	for {
		if err := ctx.Err(); err != nil {
			return parsedThrough, err
		}
		part, err := reader.ReadSlice('\n')
		if errors.Is(err, io.EOF) {
			return parsedThrough, nil
		}
		offset += int64(len(part))
		if len(line)+len(part) > subagentsLineBytes {
			isOversized = true
			line = nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			if !isOversized {
				line = append(line, part...)
			}
			continue
		}
		if err != nil {
			return parsedThrough, err
		}
		if !isOversized {
			if line == nil {
				handle(part)
			} else {
				handle(append(line, part...))
			}
		}
		line, isOversized, parsedThrough = nil, false, offset
	}
}

func (self *codexSubagentHistory) recordLine(line []byte, ownerId string, createdAt *time.Time) {
	// Most of a rollout is tool output. Decode the records used here.
	isSpawnOutput := bytes.Contains(line, []byte(`"function_call_output"`)) && bytes.Contains(line, []byte("agent_id"))
	if !isSpawnOutput && !bytes.Contains(line, []byte(`"event_msg"`)) && !bytes.Contains(line, []byte(`"turn_context"`)) &&
		!bytes.Contains(line, []byte(`"function_call"`)) && !bytes.Contains(line, []byte(`"custom_tool_call"`)) {
		return
	}
	var record codexSubagentRecord
	if json.Unmarshal(line, &record) != nil ||
		(createdAt != nil && record.Timestamp != nil && record.Timestamp.Before(*createdAt)) {
		return
	}
	payload := record.Payload
	if payload.ThreadID != "" && payload.ThreadID != ownerId {
		return
	}
	switch record.Type {
	case "turn_context":
		if payload.Model != "" {
			self.sessionModelName = payload.Model
		}
	case "response_item":
		if (payload.Type == "function_call" || payload.Type == "custom_tool_call") && payload.Name != "" {
			self.toolCallCounts[toolNameOfCall(payload.Name)]++
			if payload.Name == "spawn_agent" && payload.CallID != "" {
				var spawn codexSpawnArguments
				if json.Unmarshal([]byte(payload.Arguments), &spawn) == nil {
					spawn.Message = firstCharacters(strings.Join(strings.Fields(spawn.Message), " "), subagentsTaskCharacters)
					self.spawnCalls[payload.CallID] = spawn
				}
			}
		}
		if payload.Type == "function_call_output" {
			if spawn, hasSpawn := self.spawnCalls[payload.CallID]; hasSpawn {
				self.recordSpawnOutput(payload.Output, ownerId, record.Timestamp, spawn)
			}
		}
	case "event_msg":
		switch payload.Type {
		case "task_started":
			self.requestStartedAt = record.Timestamp
			self.activityState, self.activityAt = HerdrSubagentStateRunning, record.Timestamp
		case "task_complete":
			self.activityState, self.activityAt = HerdrSubagentStateDone, record.Timestamp
			if len(payload.Error) > 0 && !bytes.Equal(payload.Error, []byte("null")) {
				self.activityState = HerdrSubagentStateStopped
			}
		case "turn_aborted":
			self.activityState, self.activityAt = HerdrSubagentStateStopped, record.Timestamp
		case "item_started", "item_completed":
			if payload.Item != nil {
				self.recordItem(payload.Item, ownerId, record.Timestamp, self.spawnCalls[payload.Item.ID])
			}
		case "sub_agent_activity":
			item := codexSubagentItem{
				Type: "SubAgentActivity", ID: payload.EventID, Kind: payload.Kind,
				AgentThreadID: payload.AgentThreadID, AgentPath: payload.AgentPath, Model: payload.Model,
			}
			self.recordItem(&item, ownerId, record.Timestamp, self.spawnCalls[payload.EventID])
		case "collab_agent_spawn_end":
			if payload.SenderThreadID == ownerId && payload.NewThreadID != ownerId && codingSessionIDPattern.MatchString(payload.NewThreadID) {
				child := self.child(payload.NewThreadID)
				child.started(record.Timestamp, codexSpawnArguments{Message: payload.Prompt, AgentType: payload.NewAgentRole}, payload.Model)
				child.subagent.SubagentName = payload.NewAgentNickname
				child.setState(codexSubagentStateOf(payload.Status), record.Timestamp)
			}
		case "collab_waiting_end":
			for subagentId, codexStatus := range payload.Statuses {
				if child := self.children[subagentId]; child != nil {
					child.setState(codexSubagentStateOf(codexStatus), record.Timestamp)
				}
			}
		}
	}
}

func (self *codexSubagentHistory) recordSpawnOutput(output json.RawMessage, ownerId string, recordedAt *time.Time, spawn codexSpawnArguments) {
	var outputText string
	if json.Unmarshal(output, &outputText) == nil {
		output = json.RawMessage(outputText)
	}
	var spawnOutput struct {
		AgentID  string `json:"agent_id"`
		Nickname string `json:"nickname"`
	}
	if json.Unmarshal(output, &spawnOutput) != nil || spawnOutput.AgentID == ownerId || !codingSessionIDPattern.MatchString(spawnOutput.AgentID) {
		return
	}
	if self.children[spawnOutput.AgentID] == nil {
		child := self.child(spawnOutput.AgentID)
		child.started(recordedAt, spawn, "")
		child.subagent.SubagentName = spawnOutput.Nickname
	}
}

func codexSubagentMetadata(header *codexSessionHeader) (parentId, nickname, role string) {
	var source struct {
		Subagent struct {
			ThreadSpawn struct {
				ParentThreadID string `json:"parent_thread_id"`
				AgentNickname  string `json:"agent_nickname"`
				AgentRole      string `json:"agent_role"`
			} `json:"thread_spawn"`
		} `json:"subagent"`
	}
	_ = json.Unmarshal(header.Payload.Source, &source)
	spawn := source.Subagent.ThreadSpawn
	parentId, nickname, role = spawn.ParentThreadID, spawn.AgentNickname, spawn.AgentRole
	if header.Payload.ParentThreadID != "" {
		if parentId != "" && parentId != header.Payload.ParentThreadID {
			return "", "", ""
		}
		parentId = header.Payload.ParentThreadID
	}
	if nickname == "" {
		nickname = header.Payload.AgentNickname
	}
	if role == "" {
		role = header.Payload.AgentRole
	}
	return parentId, nickname, role
}

// codexRolloutsBySuffix indexes the session paths once for the tree read.
// The last part of an ID narrows the file candidates before checking the
// whole ID.
func codexRolloutsBySuffix(home string) map[string][]string {
	rollouts, _ := filepath.Glob(filepath.Join(home, ".codex", "sessions", "*", "*", "*", "rollout-*.jsonl"))
	bySuffix := map[string][]string{}
	for _, transcriptPath := range rollouts {
		suffix := transcriptPath[strings.LastIndexByte(transcriptPath, '-')+1:]
		bySuffix[suffix] = append(bySuffix[suffix], transcriptPath)
	}
	return bySuffix
}

func readCodexSubagents(ctx context.Context, home, transcriptPath, codingSessionId string, offset int) (*HerdrSubagentsResult, error) {
	sessionHistory, err := readCodexSubagentHistory(ctx, transcriptPath, codingSessionId, nil)
	if err != nil {
		return nil, err
	}
	subagents := &HerdrSubagentsResult{
		SessionModelName: sessionHistory.sessionModelName, RequestStartedAt: sessionHistory.requestStartedAt,
		Subagents: []*HerdrSubagent{},
	}
	if len(sessionHistory.children) == 0 {
		return subagents, nil
	}
	rollouts := codexRolloutsBySuffix(home)
	var candidates []*subagentCandidate
	seenIds := map[string]bool{codingSessionId: true}
	var addChildren func(history *codexSubagentHistory, parentId string, spawnDepth int)
	addChildren = func(history *codexSubagentHistory, parentId string, spawnDepth int) {
		for subagentId, knownChild := range history.children {
			if seenIds[subagentId] || ctx.Err() != nil {
				continue
			}
			child := *knownChild
			child.subagent.SpawnDepth = spawnDepth
			if parentId != codingSessionId {
				child.subagent.ParentSubagentID = parentId
			}
			var childHistory *codexSubagentHistory
			suffix := subagentId[strings.LastIndexByte(subagentId, '-')+1:] + ".jsonl"
			var matches []string
			for _, transcriptPath := range rollouts[suffix] {
				if strings.HasSuffix(transcriptPath, "-"+subagentId+".jsonl") {
					matches = append(matches, transcriptPath)
				}
			}
			childPath := newestTranscript(matches)
			if childPath != "" {
				if header := readCodexSessionHeader(childPath); header != nil && header.Payload.ID == subagentId {
					reportedParentId, nickname, role := codexSubagentMetadata(header)
					if reportedParentId != "" && reportedParentId != parentId {
						continue
					}
					if reportedParentId == parentId {
						if nickname != "" {
							child.subagent.SubagentName = nickname
						}
						if role != "" {
							child.subagent.SubagentType = role
						}
						if child.subagent.StartedAt == nil && !header.Payload.Timestamp.IsZero() {
							child.subagent.StartedAt = &header.Payload.Timestamp
						}
						childHistory, _ = readCodexSubagentHistory(ctx, childPath, subagentId, &header.Payload.Timestamp)
					}
				}
			}
			seenIds[subagentId] = true
			candidateCount := len(candidates)
			if childHistory != nil {
				if childHistory.sessionModelName != "" {
					child.subagent.ModelName = childHistory.sessionModelName
				}
				child.setState(childHistory.activityState, childHistory.activityAt)
				toolNames := make([]string, 0, len(childHistory.toolCallCounts))
				for toolName, toolCount := range childHistory.toolCallCounts {
					child.subagent.ToolCallCount += toolCount
					toolNames = append(toolNames, toolName)
				}
				sort.Slice(toolNames, func(left, right int) bool {
					leftCount, rightCount := childHistory.toolCallCounts[toolNames[left]], childHistory.toolCallCounts[toolNames[right]]
					if leftCount != rightCount {
						return leftCount > rightCount
					}
					return toolNames[left] < toolNames[right]
				})
				child.subagent.ToolNames = toolNames[:min(len(toolNames), subagentsMostToolNames)]
				addChildren(childHistory, subagentId, spawnDepth+1)
			}
			lastUsedAt := child.subagent.StartedAt
			if child.lastInteractedAt != nil && (lastUsedAt == nil || child.lastInteractedAt.After(*lastUsedAt)) {
				lastUsedAt = child.lastInteractedAt
			}
			if child.subagent.EndedAt != nil && (lastUsedAt == nil || child.subagent.EndedAt.After(*lastUsedAt)) {
				lastUsedAt = child.subagent.EndedAt
			}
			isFromEarlier := subagents.RequestStartedAt != nil && lastUsedAt != nil && lastUsedAt.Before(*subagents.RequestStartedAt)
			if !isFromEarlier || child.subagent.SubagentState == HerdrSubagentStateRunning || len(candidates) > candidateCount {
				candidates = append(candidates, &subagentCandidate{subagent: &child.subagent})
			}
		}
	}
	addChildren(sessionHistory, codingSessionId, 1)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, candidate := range pageSubagentCandidates(candidates, subagents, offset) {
		subagents.Subagents = append(subagents.Subagents, candidate.subagent)
	}
	return subagents, nil
}
