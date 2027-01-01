package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/client"
)

// A voice message is shown as its length and what was heard in it, or that
// the words are still coming or will not come, and its recording is not listed
// as a file beside it.
func TestAVoiceMessageIsShownWithItsLengthAndWords(test *testing.T) {
	test.Parallel()

	recording := []client.AgentAttachment{{ID: "f1", Name: "Voice message.m4a", ContentType: "audio/mp4", AudioDurationMS: 6800}}
	for name, testCase := range map[string]struct {
		message *client.AgentMessage
		want    string
	}{
		"words": {
			&client.AgentMessage{ID: "m1", Attachments: recording, IsVoiceMessage: true, TranscriptState: "done", TranscriptText: "Running ten minutes late"},
			"Mira: (voice message 0:07) Running ten minutes late  m1",
		},
		"waiting": {
			&client.AgentMessage{ID: "m1", Attachments: recording, IsVoiceMessage: true, TranscriptState: "waiting"},
			"Mira: (voice message 0:07) (transcribing)  m1",
		},
		"off": {
			&client.AgentMessage{ID: "m1", Attachments: recording, IsVoiceMessage: true, TranscriptState: "off"},
			"Mira: (voice message 0:07) (no transcript)  m1",
		},
		"failed": {
			&client.AgentMessage{ID: "m1", Attachments: recording, IsVoiceMessage: true, TranscriptState: "failed"},
			"Mira: (voice message 0:07) (no transcript)  m1",
		},
	} {
		testCase.message.CreatedAt = time.Now()
		testCase.message.Role = "user"
		testCase.message.AuthorKind, testCase.message.AuthorUserID, testCase.message.AuthorName = "person", "u2", "Mira"
		if !isChatLine(testCase.message) {
			test.Errorf("%s: a voice message is something said", name)
		}
		printed := chatMessageLines(testCase.message)
		if !strings.Contains(printed, testCase.want) {
			test.Errorf("%s: the line is %q, want it to hold %q", name, printed, testCase.want)
		}
		if strings.Contains(printed, "(file") {
			test.Errorf("%s: the recording is listed as a file: %q", name, printed)
		}
	}
}
