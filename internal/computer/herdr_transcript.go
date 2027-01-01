package computer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The history files the coding agents write, read from their end.
//
// Herdr names each pane's session by the coding agent's own identifier,
// and the identifier names the file: Claude Code writes
// ~/.claude/projects/<folder>/<id>.jsonl, Codex
// ~/.codex/sessions/YYYY/MM/DD/rollout-<time>-<id>.jsonl, and Antigravity
// and Grok a folder named by it. The folder a file is in is not
// derived from the pane's directory (a session started in a worktree keeps
// the worktree's folder), so the file is looked up by its identifier.
//
// The files run to a hundred megabytes, most of it tool output, and only
// the last turns are wanted, so they are read backwards, a chunk at a time.
// A line that cannot be read is skipped: the screen is always there to
// fall back on.

// The bounds of a read.
const (
	transcriptFirstChunkBytes = 1 << 20
	// transcriptFilteredMostBytes is how far back from the page's end a
	// filtered read (files, or conversation only) looks for its turns. Each
	// view polls while it is open, and a filter that matched little would
	// otherwise read and parse the whole history every time. Past it the page
	// is marked truncated, and the next page carries on before its first turn.
	transcriptFilteredMostBytes = 8 << 20
	// transcriptMostChunkBytes is how far back from its end a session's
	// last request is looked for (see readSessionRequest).
	transcriptMostChunkBytes = 16 << 20
	// transcriptToolCharacters is how much of a tool's input the line that
	// names the call shows; the whole input is its detail.
	transcriptToolCharacters = 200
	// transcriptLifecycleBytes is how much of a Codex file's end is read
	// for whether a turn runs and whether a question waits, which is said
	// near its end.
	transcriptLifecycleBytes = 512 << 10
)

// The roles of a turn.
const (
	HerdrTurnRolePerson = "person"
	HerdrTurnRoleAgent  = "agent"
	HerdrTurnRoleTool   = "tool"
)

const (
	HerdrTurnFilterConversation = "conversation"
	HerdrTurnFilterFiles        = "files"
)

// HerdrTurn is one thing said or done in a coding session: the person's
// words, the agent's, or a tool the agent called, in a line.
type HerdrTurn struct {
	TurnID        string     `json:"turnId,omitempty"`
	HerdrTurnRole string     `json:"herdrTurnRole"`
	TurnText      string     `json:"turnText"`
	TurnAt        *time.Time `json:"turnAt,omitempty"`
	// ToolInputText and ToolResultText are a tool turn's whole input and
	// what the tool answered; only when a read asks for them.
	ToolInputText  string `json:"toolInputText,omitempty"`
	ToolResultText string `json:"toolResultText,omitempty"`
	// HasToolDetail says a tool turn has an input or a result to show,
	// whether or not the read asked for them.
	HasToolDetail bool `json:"hasToolDetail,omitempty"`
	// TurnFiles are the pictures the turn holds and the files it names
	// that are on the computer now: their names, types and sizes, never
	// their bytes (see herdr_turn_files.go).
	TurnFiles []*HerdrTurnFile `json:"turnFiles,omitempty"`
	// IsQueued says this is a prompt typed through TeaNode that the
	// session's history does not hold yet.
	IsQueued bool `json:"isQueued,omitempty"`

	// pictures and paths are what the turn's lines held, for TurnFiles.
	pictures []*turnPicture
	paths    []*turnPath

	// toolCallID ties a tool turn to the result that answers it, which a
	// later line of the history file holds.
	toolCallId string
	// isArtifactTool marks a Claude Code tool call whose result can name
	// an artifact stored on the TeaNode server.
	isArtifactTool bool
	// isToolResult says this is no turn of its own but the result of the
	// tool turn with toolCallID, to be put on it.
	isToolResult bool
}

// toolTurn is a tool call as a turn: the line that names it, its whole
// input, and the id its result will carry.
func toolTurn(line, inputText, callId string, at *time.Time) []*HerdrTurn {
	turns := oneTurn(HerdrTurnRoleTool, line, at)
	for _, turn := range turns {
		turn.ToolInputText = inputText
		turn.toolCallId = callId
	}
	return turns
}

// toolResult is what a tool answered, for its call's turn.
func toolResult(callId, text string) []*HerdrTurn {
	if callId == "" {
		return nil
	}
	return []*HerdrTurn{{toolCallId: callId, ToolResultText: strings.TrimSpace(text), isToolResult: true}}
}

// prettyInput is a tool's input as a person reads it: its JSON indented.
func prettyInput(input json.RawMessage) string {
	var indented bytes.Buffer
	if err := json.Indent(&indented, input, "", "  "); err != nil {
		return string(input)
	}
	return indented.String()
}

// attachToolResults puts each result on the tool turn it answers, and
// leaves the results out of the turns.
func attachToolResults(turns []*HerdrTurn) []*HerdrTurn {
	callOf := map[string]*HerdrTurn{}
	kept := turns[:0]
	for _, turn := range turns {
		if turn.isToolResult {
			if call := callOf[turn.toolCallId]; call != nil {
				call.ToolResultText = turn.ToolResultText
				call.pictures = append(call.pictures, turn.pictures...)
				call.paths = append(call.paths, turn.paths...)
				if call.isArtifactTool {
					if artifact := herdrArtifactOf(turn.ToolResultText); artifact != nil {
						call.TurnFiles = append(call.TurnFiles, artifact)
					}
				}
			}
			continue
		}
		if turn.toolCallId != "" {
			callOf[turn.toolCallId] = turn
		}
		kept = append(kept, turn)
	}
	return kept
}

var codingSessionIdPattern = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// findTranscript is the history file of a coding session, or empty when it
// has none yet.
func findTranscript(home, codingAgentKind, codingSessionId string) string {
	if !codingSessionIdPattern.MatchString(codingSessionId) {
		return ""
	}
	var pattern string
	switch codingAgentKind {
	case CodingAgentKindClaude:
		pattern = filepath.Join(home, ".claude", "projects", "*", codingSessionId+".jsonl")
	case CodingAgentKindCodex:
		pattern = filepath.Join(home, ".codex", "sessions", "*", "*", "*", "rollout-*-"+codingSessionId+".jsonl")
	case CodingAgentKindAntigravity:
		pattern = filepath.Join(home, ".gemini", "antigravity-cli", "brain", codingSessionId, ".system_generated", "logs", "transcript_full.jsonl")
	case CodingAgentKindGrok:
		pattern = filepath.Join(home, ".grok", "sessions", "*", codingSessionId, "updates.jsonl")
	default:
		return ""
	}
	matches, _ := filepath.Glob(pattern)
	return newestTranscript(matches)
}

func newestTranscript(matches []string) string {
	if len(matches) == 0 {
		return ""
	}
	// The newest, when a session was resumed into a second file.
	sort.Slice(matches, func(left, right int) bool {
		leftInfo, leftErr := os.Stat(matches[left])
		rightInfo, rightErr := os.Stat(matches[right])
		if leftErr != nil || rightErr != nil {
			return matches[left] > matches[right]
		}
		return leftInfo.ModTime().After(rightInfo.ModTime())
	})
	return matches[0]
}

// tailLines are the whole lines in the last byteCount bytes of a file, and
// whether the file holds more before them.
func tailLines(file io.ReaderAt, size, byteCount int64) ([][]byte, bool, error) {
	lines, _, isCut, err := tailLinesAt(file, size, byteCount)
	return lines, isCut, err
}

// tailLinesAt is tailLines with where in the file the first of the lines
// begins; each next line begins one byte after the end of the one before.
func tailLinesAt(file io.ReaderAt, size, byteCount int64) ([][]byte, int64, bool, error) {
	offset := max(size-byteCount, 0)
	data := make([]byte, size-offset)
	if _, err := file.ReadAt(data, offset); err != nil && err != io.EOF {
		return nil, 0, false, err
	}
	firstOffset := offset
	if offset > 0 {
		// The first line is cut by the chunk's edge.
		if index := bytes.IndexByte(data, '\n'); index >= 0 {
			data = data[index+1:]
			firstOffset += int64(index + 1)
		} else {
			data = nil
			firstOffset = size
		}
	}
	return bytes.Split(data, []byte("\n")), firstOffset, offset > 0, nil
}

// parseHerdrTurnBoundary reads the turn a page ends before, from its id: the
// byte offset of its line in the history and its place in that line. None
// when beforeTurnId is empty.
func parseHerdrTurnBoundary(beforeTurnId string, size int64) (*herdrTurnBoundary, error) {
	if beforeTurnId == "" {
		return nil, nil
	}
	position, index, isSeparated := strings.Cut(beforeTurnId, ":")
	lineOffset, positionErr := strconv.ParseInt(position, 10, 64)
	turnIndex, indexErr := strconv.Atoi(index)
	if !isSeparated || positionErr != nil || indexErr != nil || lineOffset < 0 || lineOffset >= size || turnIndex < 0 {
		return nil, fmt.Errorf("computer: the turn cannot be found in this history")
	}
	return &herdrTurnBoundary{lineOffset: lineOffset, turnIndex: turnIndex}, nil
}

type herdrTurnBoundary struct {
	lineOffset int64
	turnIndex  int
}

// readTurnsFrom reads turnCount turns, oldest first, ending offset turns
// before the last, and reports whether there were more before them.
func readTurnsFrom(file io.ReaderAt, size int64, codingAgentKind string, turnCount, offset int) ([]*HerdrTurn, bool, error) {
	return readTurnPage(file, size, codingAgentKind, turnCount, offset, nil, nil)
}

func readTurnPage(file io.ReaderAt, size int64, codingAgentKind string, turnCount, offset int, boundary *herdrTurnBoundary, filter func([]*HerdrTurn) []*HerdrTurn) ([]*HerdrTurn, bool, error) {
	turnCount, offset = max(turnCount, 1), max(offset, 0)
	chunk := int64(transcriptFirstChunkBytes)
	if boundary != nil {
		chunk += size - boundary.lineOffset
	}
	for ; ; chunk *= 2 {
		lines, lineOffset, isCut, err := tailLinesAt(file, size, chunk)
		if err != nil {
			return nil, false, err
		}
		var turns []*HerdrTurn
		for _, line := range lines {
			lineTurns := turnsOfLine(codingAgentKind, line)
			placeLine(lineTurns, line, lineOffset)
			for index, turn := range lineTurns {
				// A tool result after the boundary can still belong to a
				// call before it.
				if boundary != nil && !turn.isToolResult &&
					(lineOffset > boundary.lineOffset || (lineOffset == boundary.lineOffset && index >= boundary.turnIndex)) {
					continue
				}
				turn.TurnID = strconv.FormatInt(lineOffset, 10) + ":" + strconv.Itoa(index)
				turns = append(turns, turn)
			}
			lineOffset += int64(len(line)) + 1
		}
		turns = attachToolResults(turns)
		if filter != nil {
			turns = filter(turns)
		}
		// How far before the page's end this chunk reached.
		scannedBytes := chunk
		if boundary != nil {
			scannedBytes -= size - boundary.lineOffset
		}
		isFilteredEnough := filter != nil && scannedBytes >= transcriptFilteredMostBytes
		if len(turns)-offset >= turnCount || !isCut || isFilteredEnough {
			turns = turns[:max(len(turns)-offset, 0)]
			isTruncated := isCut || len(turns) > turnCount
			if len(turns) > turnCount {
				turns = turns[len(turns)-turnCount:]
			}
			if turns == nil {
				turns = []*HerdrTurn{}
			}
			return turns, isTruncated, nil
		}
	}
}

// readPersonTurns reads the person turns appended since a prompt was sent.
// It uses the same file and length as the displayed turns. If the transcript
// was replaced, the current file is read from its start.
func readPersonTurns(ctx context.Context, file io.ReaderAt, transcriptInfo, transcriptBeforeSend os.FileInfo, codingAgentKind string) ([]*HerdrTurn, error) {
	var offset int64
	if transcriptBeforeSend != nil && os.SameFile(transcriptInfo, transcriptBeforeSend) && transcriptBeforeSend.Size() <= transcriptInfo.Size() {
		offset = transcriptBeforeSend.Size()
	}
	if offset == transcriptInfo.Size() {
		return nil, nil
	}
	reader := bufio.NewReader(io.NewSectionReader(file, offset, transcriptInfo.Size()-offset))
	if offset > 0 {
		var previousByte [1]byte
		if _, err := file.ReadAt(previousByte[:], offset-1); err != nil {
			return nil, err
		}
		if previousByte[0] != '\n' {
			// The send saw an earlier record while it was being written.
			if _, err := reader.ReadBytes('\n'); err != nil {
				if err == io.EOF {
					return nil, nil
				}
				return nil, err
			}
		}
	}
	var personTurns []*HerdrTurn
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line, err := reader.ReadBytes('\n')
		if err == io.EOF {
			return personTurns, nil
		}
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(line, []byte(`"user"`)) && !bytes.Contains(line, []byte(`"queued_command"`)) &&
			!bytes.Contains(line, []byte(`"USER_INPUT"`)) && !bytes.Contains(line, []byte(`"user_message_chunk"`)) {
			continue
		}
		for _, turn := range turnsOfLine(codingAgentKind, line) {
			if turn.HerdrTurnRole == HerdrTurnRolePerson {
				personTurns = append(personTurns, &HerdrTurn{
					HerdrTurnRole: turn.HerdrTurnRole,
					TurnText:      turn.TurnText,
					TurnAt:        turn.TurnAt,
				})
			}
		}
	}
}

// turnsOfLine is what one line of a history file says, as turns.
func turnsOfLine(codingAgentKind string, line []byte) []*HerdrTurn {
	if len(bytes.TrimSpace(line)) == 0 {
		return nil
	}
	switch codingAgentKind {
	case CodingAgentKindCodex:
		return codexTurnsOfLine(line)
	case CodingAgentKindAntigravity:
		return antigravityTurnsOfLine(line)
	case CodingAgentKindGrok:
		return grokTurnsOfLine(line)
	}
	return claudeTurnsOfLine(line)
}

// claudeInjected says a person's line was written by Claude Code, not
// typed: a reminder, a command's echo, a hook's output.
var claudeInjected = regexp.MustCompile(`^\s*<(system-reminder|command-|local-command|bash-|user-prompt-submit-hook|task-notification)`)

func claudeTurnsOfLine(line []byte) []*HerdrTurn {
	var record struct {
		Type             string     `json:"type"`
		IsMeta           bool       `json:"isMeta"`
		IsSidechain      bool       `json:"isSidechain"`
		IsCompactSummary bool       `json:"isCompactSummary"`
		Timestamp        *time.Time `json:"timestamp"`
		// Cwd is the directory the session was in, which a relative path
		// it named is in.
		Cwd     string `json:"cwd"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
		// Attachment is how Claude Code records a prompt typed while a turn
		// was running: queued, then handed to the turn, never written as a
		// message of its own.
		Attachment struct {
			Type        string          `json:"type"`
			IsHumanTurn bool            `json:"humanTurn"`
			Prompt      json.RawMessage `json:"prompt"`
		} `json:"attachment"`
	}
	if err := json.Unmarshal(line, &record); err != nil || record.IsMeta || record.IsSidechain || record.IsCompactSummary {
		return nil
	}
	if record.Type == "attachment" {
		// Only what the person typed: a task's notice and another
		// session's message are queued the same way.
		if record.Attachment.Type != "queued_command" || !record.Attachment.IsHumanTurn {
			return nil
		}
		record.Type, record.Message.Content = "user", record.Attachment.Prompt
	}
	if record.Type != "user" && record.Type != "assistant" {
		return nil
	}
	role := HerdrTurnRoleAgent
	if record.Type == "user" {
		role = HerdrTurnRolePerson
	}
	var text string
	if err := json.Unmarshal(record.Message.Content, &text); err == nil {
		if role == HerdrTurnRolePerson && claudeInjected.MatchString(text) {
			return nil
		}
		return withPaths(oneTurn(role, text, record.Timestamp), namedInText(text, record.Cwd))
	}
	var blocks []struct {
		Type      string          `json:"type"`
		Text      string          `json:"text"`
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
		ID        string          `json:"id"`
		ToolUseID string          `json:"tool_use_id"`
		Content   json.RawMessage `json:"content"`
		Source    claudePicture   `json:"source"`
	}
	if err := json.Unmarshal(record.Message.Content, &blocks); err != nil {
		return nil
	}
	// Pictures are numbered in the order the line holds them, which is how
	// one is found again (herdr_turn_files.go).
	pictureNumber := 0
	var turns []*HerdrTurn
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if role == HerdrTurnRolePerson && claudeInjected.MatchString(block.Text) {
				continue
			}
			turns = append(turns, withPaths(oneTurn(role, block.Text, record.Timestamp), namedInText(block.Text, record.Cwd))...)
		case "tool_use":
			call := toolTurn(block.Name+": "+toolInputLine(block.Input), prettyInput(block.Input), block.ID, record.Timestamp)
			if block.Name == "mcp__teanode__artifact" || block.Name == "mcp__codex_apps__teanode_artifact" {
				call[0].isArtifactTool = true
			}
			turns = append(turns, withPaths(call, namedByTool(block.Input, record.Cwd))...)
		case "tool_result":
			resultText, pictures := claudeToolResult(block.Content, &pictureNumber)
			turns = append(turns, withPictures(withPaths(toolResult(block.ToolUseID, resultText), namedInText(resultText, record.Cwd)), pictures)...)
		case "image":
			// The picture itself stays on the computer until it is looked
			// at; the turn says one was there, so a prompt about it still
			// reads.
			if role == HerdrTurnRolePerson {
				picture := block.Source.picture(&pictureNumber)
				turns = append(turns, withPictures(oneTurn(role, "(a picture)", record.Timestamp), []*turnPicture{picture})...)
			}
		}
	}
	return turns
}

// claudePicture is the source of a picture block in a Claude Code history.
type claudePicture struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

// picture is the picture as a turn keeps it, numbered next in its line;
// nil when it is not held in the line itself.
func (self claudePicture) picture(pictureNumber *int) *turnPicture {
	if self.Type != "base64" || self.Data == "" {
		return nil
	}
	*pictureNumber++
	return &turnPicture{pictureNumber: *pictureNumber, mediaType: self.MediaType, base64Text: self.Data}
}

// claudeToolResult is what a Claude Code tool answered: text, or text
// blocks with pictures among them, which are named in the text and kept
// for the turn.
func claudeToolResult(content json.RawMessage, pictureNumber *int) (string, []*turnPicture) {
	var text string
	if err := json.Unmarshal(content, &text); err == nil {
		return text, nil
	}
	var blocks []struct {
		Type   string        `json:"type"`
		Text   string        `json:"text"`
		Source claudePicture `json:"source"`
	}
	if err := json.Unmarshal(content, &blocks); err != nil {
		return "", nil
	}
	var parts []string
	var pictures []*turnPicture
	for _, block := range blocks {
		switch block.Type {
		case "text":
			parts = append(parts, block.Text)
		case "image":
			parts = append(parts, "(a picture)")
			if picture := block.Source.picture(pictureNumber); picture != nil {
				pictures = append(pictures, picture)
			}
		}
	}
	return strings.Join(parts, "\n"), pictures
}

// codexInjected says a person's message was put there by Codex, not typed:
// its environment, the repository's instructions, its skills.
var codexInjected = regexp.MustCompile(`^\s*(<[a-z_]+[\s>]|# AGENTS\.md instructions|## Skills|A skill is a set of local instructions)`)

func codexTurnsOfLine(line []byte) []*HerdrTurn {
	var record struct {
		Type      string     `json:"type"`
		Timestamp *time.Time `json:"timestamp"`
		Payload   struct {
			Type      string          `json:"type"`
			Role      string          `json:"role"`
			Name      string          `json:"name"`
			Arguments string          `json:"arguments"`
			Input     string          `json:"input"`
			CallID    string          `json:"call_id"`
			Output    json.RawMessage `json:"output"`
			Item      struct {
				Type   string `json:"type"`
				Server string `json:"server"`
				Tool   string `json:"tool"`
				Status string `json:"status"`
				Result struct {
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"result"`
			} `json:"item"`
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				ImageURL string `json:"image_url"`
			} `json:"content"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		return nil
	}
	payload := record.Payload
	isArtifactTool := (payload.Item.Server == "teanode" && payload.Item.Tool == "artifact") ||
		(payload.Item.Server == "codex_apps" && payload.Item.Tool == "teanode_artifact")
	if record.Type == "event_msg" && payload.Type == "item_completed" && payload.Item.Type == "McpToolCall" &&
		isArtifactTool && payload.Item.Status == "completed" {
		var files []*HerdrTurnFile
		for _, content := range payload.Item.Result.Content {
			if content.Type == "text" {
				if file := herdrArtifactOf(content.Text); file != nil {
					files = append(files, file)
				}
			}
		}
		if len(files) > 0 {
			return []*HerdrTurn{{HerdrTurnRole: HerdrTurnRoleTool, TurnText: "Artifact: " + files[0].FileName, TurnAt: record.Timestamp, TurnFiles: files}}
		}
	}
	if record.Type != "response_item" {
		return nil
	}
	switch payload.Type {
	case "message":
		role := HerdrTurnRoleAgent
		switch payload.Role {
		case "user":
			role = HerdrTurnRolePerson
		case "assistant":
		default:
			return nil
		}
		var said []string
		var pictures []*turnPicture
		pictureNumber := 0
		for _, content := range payload.Content {
			if content.Type == "input_image" {
				if picture := codexPicture(content.ImageURL, &pictureNumber); picture != nil && role == HerdrTurnRolePerson {
					pictures = append(pictures, picture)
				}
				continue
			}
			if role == HerdrTurnRolePerson {
				if replies := codexQuestionReplies(content.Text); len(replies) > 0 {
					for _, reply := range replies {
						said = append(said, reply.Answer)
					}
					continue
				}
				if codexInjected.MatchString(content.Text) {
					continue
				}
			}
			said = append(said, content.Text)
		}
		text := strings.Join(said, "\n\n")
		if strings.TrimSpace(text) == "" && len(pictures) > 0 {
			text = "(a picture)"
		}
		return withPictures(withPaths(oneTurn(role, text, record.Timestamp), namedInText(text, "")), pictures)
	case "function_call":
		return withPaths(toolTurn(payload.Name+": "+toolInputLine(json.RawMessage(payload.Arguments)), prettyInput(json.RawMessage(payload.Arguments)), payload.CallID, record.Timestamp), namedByTool(json.RawMessage(payload.Arguments), ""))
	case "custom_tool_call":
		return withPaths(toolTurn(payload.Name+": "+firstCharacters(payload.Input, transcriptToolCharacters), payload.Input, payload.CallID, record.Timestamp), namedInText(payload.Input, ""))
	case "function_call_output", "custom_tool_call_output":
		text, pictures := codexToolOutput(payload.Output)
		return withPictures(withPaths(toolResult(payload.CallID, text), namedInText(text, "")), pictures)
	}
	return nil
}

// codexToolOutput is what a Codex tool answered: text, an object whose
// output field is, or a list of text and pictures.
func codexToolOutput(output json.RawMessage) (string, []*turnPicture) {
	var text string
	if err := json.Unmarshal(output, &text); err == nil {
		return text, nil
	}
	var wrapped struct {
		Output string `json:"output"`
	}
	if json.Unmarshal(output, &wrapped) == nil && wrapped.Output != "" {
		return wrapped.Output, nil
	}
	var parts []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ImageURL string `json:"image_url"`
	}
	if json.Unmarshal(output, &parts) != nil {
		return "", nil
	}
	var said []string
	var pictures []*turnPicture
	pictureNumber := 0
	for _, part := range parts {
		switch part.Type {
		case "input_image":
			said = append(said, "(a picture)")
			if picture := codexPicture(part.ImageURL, &pictureNumber); picture != nil {
				pictures = append(pictures, picture)
			}
		default:
			said = append(said, part.Text)
		}
	}
	return strings.Join(said, "\n"), pictures
}

// codexPicture is a picture Codex keeps as a data address, numbered next in
// its line; nil for one that is not held in the line.
func codexPicture(imageUrl string, pictureNumber *int) *turnPicture {
	header, data, isData := strings.Cut(strings.TrimPrefix(imageUrl, "data:"), ",")
	if !strings.HasPrefix(imageUrl, "data:") || !isData || !strings.HasSuffix(header, ";base64") {
		return nil
	}
	*pictureNumber++
	return &turnPicture{pictureNumber: *pictureNumber, mediaType: strings.TrimSuffix(header, ";base64"), base64Text: data}
}

// oneTurn is a turn of text, or none when there is no text.
func oneTurn(role, text string, at *time.Time) []*HerdrTurn {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return []*HerdrTurn{{HerdrTurnRole: role, TurnText: text, TurnAt: at}}
}

// toolInputLine is a tool's input in a line: its command or path when it
// has one, its JSON otherwise.
func toolInputLine(input json.RawMessage) string {
	var fields map[string]any
	if err := json.Unmarshal(input, &fields); err == nil {
		for _, name := range []string{"command", "cmd", "CommandLine", "file_path", "target_file", "target_directory", "Path", "path", "pattern", "description", "prompt"} {
			switch value := fields[name].(type) {
			case string:
				return firstCharacters(value, transcriptToolCharacters)
			case []any:
				parts := make([]string, 0, len(value))
				for _, part := range value {
					parts = append(parts, fmt.Sprint(part))
				}
				return firstCharacters(strings.Join(parts, " "), transcriptToolCharacters)
			}
		}
	}
	return firstCharacters(string(input), transcriptToolCharacters)
}

func firstCharacters(text string, most int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len([]rune(text)) <= most {
		return text
	}
	return string([]rune(text)[:most]) + "…"
}

// claudeAnswerOf is what the person answered a question Claude Code asked,
// as Claude Code wrote it into its history: the answers of the latest
// AskUserQuestion whose question is in the text shown, or empty.
func claudeAnswerOf(path, questionText string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	lines, _, err := tailLines(file, info.Size(), transcriptLifecycleBytes)
	if err != nil {
		return ""
	}
	shown := strings.Join(strings.Fields(questionText), " ")
	for index := len(lines) - 1; index >= 0; index-- {
		if !bytes.Contains(lines[index], []byte(`"answers"`)) {
			continue
		}
		var record struct {
			ToolUseResult struct {
				Answers map[string]string `json:"answers"`
			} `json:"toolUseResult"`
		}
		if json.Unmarshal(lines[index], &record) != nil {
			continue
		}
		var said []string
		for question, answer := range record.ToolUseResult.Answers {
			if strings.Contains(shown, strings.Join(strings.Fields(question), " ")) {
				said = append(said, answer)
			}
		}
		if len(said) > 0 {
			sort.Strings(said)
			return strings.Join(said, ", ")
		}
	}
	return ""
}

// codexLifecycle is what the end of a Codex history file says about now:
// whether a turn runs, and the question waiting for the person, if any.
type codexLifecycle struct {
	turnId          string
	isWorking       bool
	question        *HerdrQuestion
	queuedQuestions []*HerdrQuestion
}

// codexLifecycleRead is a lifecycle read from a file as it stood, kept so
// that a file that has not changed since is not read again at every look.
type codexLifecycleRead struct {
	byteCount  int64
	byteLimit  int64
	modifiedAt time.Time
	lifecycle  *codexLifecycle
}

var (
	codexLifecycleMutex sync.Mutex
	codexLifecycleReads = map[string]*codexLifecycleRead{}
)

// readCodexLifecycle reads the turn and question records near the end of
// the file. A legacy question waits for a typed prompt when its tool
// returned {"accepted":true}. The queued editor records each question and
// reply separately, and the screen confirms which question is still open.
func readCodexLifecycle(path string, byteLimit int64) (*codexLifecycle, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	cached := lookupCodexLifecycle(path)
	if cached != nil && cached.byteLimit >= byteLimit && cached.byteCount == info.Size() && cached.modifiedAt.Equal(info.ModTime()) {
		return cached.lifecycle, nil
	}
	lifecycle, err := readCodexLifecycleNow(path, byteLimit)
	if err != nil {
		return nil, err
	}
	codexLifecycleMutex.Lock()
	defer codexLifecycleMutex.Unlock()
	if len(codexLifecycleReads) > 256 {
		codexLifecycleReads = map[string]*codexLifecycleRead{}
	}
	codexLifecycleReads[path] = &codexLifecycleRead{byteCount: info.Size(), byteLimit: byteLimit, modifiedAt: info.ModTime(), lifecycle: lifecycle}
	return lifecycle, nil
}

func lookupCodexLifecycle(path string) *codexLifecycleRead {
	codexLifecycleMutex.Lock()
	defer codexLifecycleMutex.Unlock()
	return codexLifecycleReads[path]
}

func readCodexLifecycleNow(path string, byteLimit int64) (*codexLifecycle, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	lines, _, err := tailLines(file, info.Size(), byteLimit)
	if err != nil {
		return nil, err
	}
	lifecycle := &codexLifecycle{}
	questionCallId := ""
	for _, line := range lines {
		var record struct {
			Type    string `json:"type"`
			Payload struct {
				TurnID    string          `json:"turn_id"`
				Type      string          `json:"type"`
				Role      string          `json:"role"`
				Name      string          `json:"name"`
				Arguments string          `json:"arguments"`
				CallID    string          `json:"call_id"`
				Output    json.RawMessage `json:"output"`
				Item      struct {
					Type      string                `json:"type"`
					ID        string                `json:"id"`
					Questions []codexQueuedQuestion `json:"questions"`
				} `json:"item"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &record) != nil {
			continue
		}
		payload := record.Payload
		switch {
		case record.Type == "event_msg" && payload.Type == "task_started":
			lifecycle.isWorking = true
			lifecycle.turnId = payload.TurnID
		case record.Type == "event_msg" && (payload.Type == "task_complete" || payload.Type == "turn_aborted"):
			lifecycle.isWorking = false
		case record.Type == "event_msg" && payload.Type == "item_completed" && payload.Item.Type == "AgentMessage":
			for index, queuedQuestion := range payload.Item.Questions {
				if question := queuedQuestion.herdrQuestion(payload.Item.ID, index); question != nil {
					lifecycle.queuedQuestions = append(lifecycle.queuedQuestions, question)
				}
			}
		case record.Type == "response_item" && payload.Type == "function_call" && payload.Name == "request_user_input":
			lifecycle.question = codexQuestionOf(payload.Arguments)
			questionCallId = payload.CallID
		case record.Type == "response_item" && payload.Type == "function_call_output" && payload.CallID != "" && payload.CallID == questionCallId:
			var output string
			if json.Unmarshal(payload.Output, &output) != nil {
				output = string(payload.Output)
			}
			if !strings.Contains(strings.Join(strings.Fields(output), ""), `"accepted":true`) {
				lifecycle.question = nil
			}
		case record.Type == "response_item" && payload.Type == "message" && payload.Role == "user":
			for _, content := range payload.Content {
				if replies := codexQuestionReplies(content.Text); len(replies) > 0 {
					for _, reply := range replies {
						lifecycle.removeQueuedQuestion(reply.QuestionItemID)
					}
					continue
				}
				if content.Type == "input_image" || (strings.TrimSpace(content.Text) != "" && !codexInjected.MatchString(content.Text)) {
					lifecycle.question = nil
					// A new prompt dismisses Codex's queued questions. Replies
					// carry the question ID and dismiss only what they answer.
					lifecycle.queuedQuestions = nil
				}
			}
		}
	}
	return lifecycle, nil
}

// codexQuestionOf is the question request_user_input asked, from its
// arguments: {"questions":[{"title","options":[...]}]}. Several questions
// are asked as one, their titles joined.
func codexQuestionOf(arguments string) *HerdrQuestion {
	var asked struct {
		Questions []struct {
			Title    string `json:"title"`
			Question string `json:"question"`
			Options  []any  `json:"options"`
		} `json:"questions"`
	}
	if err := json.Unmarshal([]byte(arguments), &asked); err != nil || len(asked.Questions) == 0 {
		return nil
	}
	question := &HerdrQuestion{HerdrQuestionKind: HerdrQuestionKindQuestion, IsFromTranscript: true}
	var titles []string
	for _, each := range asked.Questions {
		title := strings.TrimSpace(each.Title)
		if title == "" {
			title = strings.TrimSpace(each.Question)
		}
		titles = append(titles, title)
		for _, option := range each.Options {
			label := ""
			switch value := option.(type) {
			case string:
				label = value
			case map[string]any:
				label, _ = value["label"].(string)
			}
			if label = strings.TrimSpace(label); label != "" {
				question.Options = append(question.Options, HerdrQuestionOption{
					OptionNumber: len(question.Options) + 1, OptionLabel: label, HerdrOptionKind: HerdrOptionKindChoice,
				})
			}
		}
	}
	question.QuestionText = strings.Join(titles, "\n")
	// Answered by typing, so anything may be typed.
	question.Options = append(question.Options, HerdrQuestionOption{
		OptionNumber: len(question.Options) + 1, OptionLabel: "Type something", HerdrOptionKind: HerdrOptionKindFreeText,
	})
	question.QuestionFingerprint = questionFingerprint(question)
	return question
}
