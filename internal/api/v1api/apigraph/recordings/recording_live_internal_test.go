package recordings

import (
	"strings"
	"testing"
)

// The cleaned words are valid text without control characters, bounded.
func TestTheProvidersWordsAreCleanedBeforeTheyAreKept(t *testing.T) {
	t.Parallel()
	if got := recordingLiveCleanText("  Hello\x07 there \nfriend \xff ", false); got != "Hello there friend" {
		t.Fatalf("cleaned: %q", got)
	}
	if got := recordingLiveCleanText(" next ", true); got != " next " {
		t.Fatalf("a part of an utterance keeps its spaces: %q", got)
	}
	long := recordingLiveCleanText(strings.Repeat("é", recordingLiveTextBytesMaximum), false)
	if len(long) > recordingLiveTextBytesMaximum || strings.ContainsRune(long, '�') {
		t.Fatalf("bounded on a character: %d bytes", len(long))
	}
}

// Times the provider gives are placed on the recording's timeline; times it
// does not give, or gives nonsense, come from the audio it was sent.
func TestLiveTimesAreBoundedByTheAudioSent(t *testing.T) {
	t.Parallel()
	for _, example := range []struct {
		startMs, endMs, previousEndMs, appendedMs, streamStartMs int64
		wantStartMs, wantEndMs                                   int64
	}{
		{500, 2500, 0, 4000, 60000, 60500, 62500},
		{0, 0, 1200, 4000, 60000, 61200, 64000},
		{3000, 2000, 0, 4000, 0, 3000, 4000},
		{1000, 9000000, 0, 4000, 0, 1000, 9000},
	} {
		startMs, endMs := recordingLiveTimes(example.startMs, example.endMs, example.previousEndMs, example.appendedMs, example.streamStartMs)
		if startMs != example.wantStartMs || endMs != example.wantEndMs {
			t.Errorf("%+v: %d to %d", example, startMs, endMs)
		}
	}
}
