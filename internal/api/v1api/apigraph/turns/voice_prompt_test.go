package turns

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/models"
)

// Dictation words what is being said as words for a box, by where the box is,
// and a call is worded as before.
func TestTheTranscriptionPromptFollowsThePurpose(t *testing.T) {
	t.Parallel()

	found := &models.Agent{Name: "Bertie"}
	owner := &models.User{Name: "Mira Example"}
	for name, testCase := range map[string]struct {
		isDictation    bool
		dictationPlace string
		contains       []string
		excludes       []string
	}{
		"a call":                {contains: []string{"talking to their personal agent, Bertie", "The person is Mira Example."}},
		"into the agent":        {isDictation: true, dictationPlace: "agent", contains: []string{"dictating a message to their personal agent, Bertie"}, excludes: []string{"talking to"}},
		"into a chat":           {isDictation: true, dictationPlace: "chat", contains: []string{"dictating a message to people in a chat"}, excludes: []string{"Bertie", "talking to"}},
		"into the journal":      {isDictation: true, dictationPlace: "journal", contains: []string{"dictating their own words for a page of their journal"}, excludes: []string{"Bertie"}},
		"into a coding session": {isDictation: true, dictationPlace: "coding", contains: []string{"instruction for a coding agent", "files, functions, commands"}, excludes: []string{"Bertie", "talking to"}},
		"nowhere in saying":     {isDictation: true, contains: []string{"dictating a message to their personal agent, Bertie"}},
	} {
		prompt := voicePromptFor(found, owner, testCase.isDictation, testCase.dictationPlace)
		for _, want := range testCase.contains {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s: the prompt %q lacks %q", name, prompt, want)
			}
		}
		for _, unwanted := range testCase.excludes {
			if strings.Contains(prompt, unwanted) {
				t.Errorf("%s: the prompt %q holds %q", name, prompt, unwanted)
			}
		}
	}
}

// A call's cues, asked for at its start, never take the room an answer's
// pieces need, nor the other way round.
func TestCuesAndAnswersEachHaveRoomToBeSpoken(t *testing.T) {
	t.Parallel()
	cues := []string{"cue-0", "cue-1", "backchannel-0"}
	if hasRoomToSpeak("cue-2", cues) {
		t.Fatalf("a fourth cue at once was spoken")
	}
	if !hasRoomToSpeak("answer-1", cues) {
		t.Fatalf("an answer waited behind the cues")
	}
	answers := []string{"answer-1", "answer-2", "answer-3", "answer-4"}
	if hasRoomToSpeak("answer-5", answers) || !hasRoomToSpeak("cue-0", answers) {
		t.Fatalf("the answer's bound is not its own")
	}
}
