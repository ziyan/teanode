package computer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Grok's automatic review also enters permission_prompt and can take several seconds.
const grokReviewTime = 10 * time.Second

type grokActivity int

const (
	grokUnknown grokActivity = iota
	grokWorking
	grokReviewing
	grokWaiting
	grokIdle
)

// Grok can start a turn before it writes the first transcript update.
func readGrokActivity(home, sessionId, transcriptPath string, startedAt, now time.Time) grokActivity {
	if !codingSessionIdPattern.MatchString(sessionId) {
		return grokUnknown
	}
	path := filepath.Join(filepath.Dir(transcriptPath), "events.jsonl")
	if transcriptPath == "" {
		matches, _ := filepath.Glob(filepath.Join(home, ".grok", "sessions", "*", sessionId, "events.jsonl"))
		path = newestTranscript(matches)
	}
	file, err := os.Open(path)
	if err != nil {
		return grokUnknown
	}
	defer func() { _ = file.Close() }()
	information, err := file.Stat()
	if err != nil {
		return grokUnknown
	}
	lines, _, err := tailLines(file, information.Size(), transcriptLifecycleBytes)
	if err != nil {
		return grokUnknown
	}
	for index := len(lines) - 1; index >= 0; index-- {
		var event struct {
			EventType string    `json:"type"`
			Phase     string    `json:"phase"`
			At        time.Time `json:"ts"`
		}
		if json.Unmarshal(lines[index], &event) != nil {
			continue
		}
		// A killed process may leave its last turn or permission open.
		if event.At.Before(startedAt) {
			return grokUnknown
		}
		switch event.EventType {
		case "turn_ended":
			return grokIdle
		case "turn_started", "permission_resolved":
			return grokWorking
		case "phase_changed", "permission_requested":
			if event.EventType == "phase_changed" && event.Phase != "permission_prompt" {
				return grokWorking
			}
			if event.At.IsZero() {
				return grokUnknown
			}
			if now.Sub(event.At) < grokReviewTime {
				return grokReviewing
			}
			return grokWaiting
		}
	}
	return grokUnknown
}

func grokTrustQuestion(lines []string) *HerdrQuestion {
	for index := len(lines) - 1; index >= max(0, len(lines)-12); index-- {
		if strings.TrimSpace(lines[index]) != "Do you trust the contents of this directory?" {
			continue
		}
		text := strings.Join(lines[index:], "\n")
		beforeOptions, options, hasOptions := strings.Cut(text, "Yes, proceed")
		if !hasOptions || !strings.Contains(beforeOptions, "Grok Build may run or modify contents") || !strings.Contains(options, "No, quit") || strings.Contains(options, "│ ❯") {
			return nil
		}
		question := &HerdrQuestion{
			HerdrQuestionKind: HerdrQuestionKindToolApproval,
			QuestionText:      strings.TrimSpace(beforeOptions),
			isGrokTrust:       true,
			Options: []HerdrQuestionOption{
				{OptionNumber: 1, OptionLabel: "Yes, proceed", HerdrOptionKind: HerdrOptionKindChoice},
				{OptionNumber: 2, OptionLabel: "No, quit", HerdrOptionKind: HerdrOptionKindChoice},
			}}
		question.QuestionFingerprint = questionFingerprint(question)
		return question
	}
	return nil
}
