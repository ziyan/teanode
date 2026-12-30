package computer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// What a session is doing, from its history file.
//
// The files grow past a gigabyte, so one is read from near its end the first
// time and from there on only what was added. The name and the goal of a
// session may have been written long before its end: when the end does not
// hold the name, the file is searched backwards for it, once.

const (
	// historyFirstBytes is how much of a file's end the first look reads.
	historyFirstBytes = 8 << 20
	// historySearchBytes is how far back the name is searched for.
	historySearchBytes = 512 << 20
	historySearchChunk = 4 << 20
	// lastAgentTextCharacters is how much of a session's last words is said.
	lastAgentTextCharacters = 600
	// goalTextCharacters is as long as a goal may be, so that one handed on
	// is whole.
	goalTextCharacters = 4000
	taskNameCharacters = 200
	// changeURLsMost is how many pull or merge requests a session is said to
	// have worked on, the newest.
	changeUrlsMost = 5
)

type codingHistory struct {
	codingAgentKind string
	readTo          int64
	writtenAt       time.Time

	taskName        string
	goalText        string
	codingGoalState string
	goalReason      string
	lastAgentText   string
	lastAgentTextAt *time.Time
	changeUrls      []string
	codexCommands   codexCommands
}

// read brings what is known up to the end of the file.
func (self *codingHistory) read(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	information, err := file.Stat()
	if err != nil {
		return err
	}
	size := information.Size()
	self.writtenAt = information.ModTime()
	if size < self.readTo {
		// The file was written anew.
		*self = codingHistory{codingAgentKind: self.codingAgentKind, writtenAt: self.writtenAt}
	}
	if size == self.readTo {
		return nil
	}
	isFirst := self.readTo == 0
	from := max(self.readTo, size-historyFirstBytes)
	data := make([]byte, size-from)
	if _, err := file.ReadAt(data, from); err != nil && err != io.EOF {
		return err
	}
	if from > self.readTo || (isFirst && from > 0) {
		// What was skipped ends in the middle of a line.
		index := bytes.IndexByte(data, '\n')
		if index < 0 {
			return nil
		}
		data, from = data[index+1:], from+int64(index+1)
	}
	// A line still being written is left for the next look.
	whole := bytes.LastIndexByte(data, '\n') + 1
	for _, line := range bytes.Split(data[:whole], []byte("\n")) {
		self.readLine(line)
	}
	self.readTo = from + int64(whole)
	if isFirst && self.codingAgentKind == CodingAgentKindClaude && size > historyFirstBytes {
		if self.taskName == "" {
			if line := searchBack(file, size-historyFirstBytes, []byte(`"type":"custom-title"`)); line != nil {
				self.readLine(line)
			}
		}
		if self.codingGoalState == "" {
			if line := searchBack(file, size-historyFirstBytes, []byte(`"type":"goal_status"`)); line != nil {
				self.readLine(line)
			}
		}
	}
	return nil
}

// searchBack is the last line before end that holds mark, or nil.
func searchBack(file io.ReaderAt, end int64, mark []byte) []byte {
	const edge = 64 << 10
	for searched := int64(0); searched < historySearchBytes && end > 0; {
		start := max(end-historySearchChunk, 0)
		chunk := make([]byte, end-start+edge)
		count, err := file.ReadAt(chunk, start)
		if err != nil && err != io.EOF {
			return nil
		}
		chunk = chunk[:count]
		if index := bytes.LastIndex(chunk, mark); index >= 0 {
			lineStart := bytes.LastIndexByte(chunk[:index], '\n') + 1
			lineEnd := bytes.IndexByte(chunk[index:], '\n')
			if lineEnd >= 0 && (lineStart > 0 || start == 0) {
				return bytes.Clone(chunk[lineStart : index+lineEnd])
			}
			return nil
		}
		searched += end - start
		end = start
	}
	return nil
}

// readLine takes what one line of the file says about the session.
func (self *codingHistory) readLine(line []byte) {
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}
	if self.codingAgentKind == CodingAgentKindClaude {
		self.readClaudeLine(line)
	} else {
		self.codexCommands.readLine(line)
	}
	for _, turn := range turnsOfLine(self.codingAgentKind, line) {
		if turn.isToolResult || turn.HerdrTurnRole != HerdrTurnRoleAgent || strings.TrimSpace(turn.TurnText) == "" {
			continue
		}
		self.lastAgentText, self.lastAgentTextAt = strings.TrimSpace(turn.TurnText), turn.TurnAt
	}
}

func (self *codingHistory) readClaudeLine(line []byte) {
	// Decoding every line twice would double the cost of a look, so a line
	// is decoded here only when it can be one of these.
	if !bytes.Contains(line, []byte(`"custom-title"`)) && !bytes.Contains(line, []byte(`"goal_status"`)) &&
		!bytes.Contains(line, []byte(`"pr-link"`)) && !bytes.Contains(line, []byte(`Goal cleared`)) {
		return
	}
	var record struct {
		Type        string          `json:"type"`
		Subtype     string          `json:"subtype"`
		CustomTitle string          `json:"customTitle"`
		PullURL     string          `json:"prUrl"`
		Content     json.RawMessage `json:"content"`
		Message     struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
		Attachment struct {
			Type      string `json:"type"`
			Condition string `json:"condition"`
			Reason    string `json:"reason"`
			IsMet     bool   `json:"met"`
			HasFailed bool   `json:"failed"`
		} `json:"attachment"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		return
	}
	switch {
	case record.Type == "custom-title":
		self.taskName = taskNameOf(record.CustomTitle)
	case record.Type == "pr-link" && record.PullURL != "":
		self.addChangeUrl(record.PullURL)
	case record.Type == "attachment" && record.Attachment.Type == "goal_status":
		self.goalText, self.goalReason = strings.TrimSpace(record.Attachment.Condition), strings.TrimSpace(record.Attachment.Reason)
		switch {
		case record.Attachment.IsMet:
			self.codingGoalState = CodingGoalStateMet
		case record.Attachment.HasFailed:
			self.codingGoalState = CodingGoalStateFailed
		default:
			self.codingGoalState = CodingGoalStateActive
		}
	case record.Type == "system" || record.Type == "user":
		// The echo of /goal clear, and nothing that only quotes it.
		content := record.Content
		if len(content) == 0 {
			content = record.Message.Content
		}
		if bytes.Contains(content, []byte("<local-command-stdout>Goal cleared")) {
			self.goalText, self.goalReason, self.codingGoalState = "", "", ""
		}
	}
}

func (self *codingHistory) addChangeUrl(changeUrl string) {
	kept := self.changeUrls[:0:0]
	for _, each := range self.changeUrls {
		if each != changeUrl {
			kept = append(kept, each)
		}
	}
	kept = append(kept, changeUrl)
	self.changeUrls = kept[max(len(kept)-changeUrlsMost, 0):]
}

// cutText is the first characters of a text with its lines as they are, since
// a list in one line cannot be read.
func cutText(text string, most int) string {
	characters := []rune(text)
	if len(characters) <= most {
		return text
	}
	cut := string(characters[:most])
	// Half a row would be drawn as a broken table: it ends at a whole one.
	if index := strings.LastIndex(cut, "\n"); index >= 0 && strings.HasPrefix(strings.TrimSpace(cut[index:]), "|") {
		return cut[:index] + "\n\n…"
	}
	return cut + "…"
}

// fill puts what is known on a session's report.
func (self *codingHistory) fill(report *CodingSessionReport) {
	report.TaskName, report.GoalText = firstCharacters(self.taskName, taskNameCharacters), cutText(self.goalText, goalTextCharacters)
	report.CodingGoalState, report.GoalReason = self.codingGoalState, firstCharacters(self.goalReason, lastAgentTextCharacters)
	report.LastAgentText, report.LastAgentTextAt = cutText(self.lastAgentText, lastAgentTextCharacters), self.lastAgentTextAt
	report.ChangeURLs = append(report.ChangeURLs, self.changeUrls...)
	if !self.writtenAt.IsZero() {
		writtenAt := self.writtenAt
		report.LastWrittenAt = &writtenAt
	}
}

// codexThreadName is the name a Codex session was given, from the index Codex
// keeps, whose last line about a session is the one that holds.
func codexThreadName(home, codingSessionId string) string {
	if codingSessionId == "" {
		return ""
	}
	file, err := os.Open(filepath.Join(home, ".codex", "session_index.jsonl"))
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	name := ""
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		if !bytes.Contains(scanner.Bytes(), []byte(codingSessionId)) {
			continue
		}
		var record struct {
			ID         string `json:"id"`
			ThreadName string `json:"thread_name"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &record); err == nil && record.ID == codingSessionId {
			name = taskNameOf(record.ThreadName)
		}
	}
	return name
}

// taskNameOf is a session's name without the command that gave it: one typed
// while the session worked was taken as a message, and then as its name.
func taskNameOf(name string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "/rename "))
}
