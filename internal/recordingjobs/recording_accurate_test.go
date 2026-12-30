package recordingjobs

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/models"
)

func TestTurnsAreCutAtASpeakerChangeAndAtThirtySeconds(test *testing.T) {
	test.Parallel()
	chunk := &models.RecordingAudioChunk{TimelineStartMS: 0, AudioDurationMS: 120000}
	passage := func(speaker string, startMs, endMs int64) *models.RecordingTranscriptSegment {
		return &models.RecordingTranscriptSegment{LocalSpeakerID: speaker, SegmentStartMS: startMs, SegmentEndMS: endMs}
	}
	turns := recordingTurnsOf([]*models.RecordingTranscriptSegment{
		passage("A", 0, 10000), passage("A", 10000, 20000), passage("A", 20000, 29000), passage("A", 29000, 35000),
		passage("B", 36000, 40000), passage("A", 41000, 50000),
	}, []*models.RecordingAudioChunk{chunk})
	if len(turns) != 4 || len(turns[0].Segments) != 3 || len(turns[1].Segments) != 1 || turns[2].Segments[0].LocalSpeakerID != "B" {
		test.Fatalf("the turns are %d", len(turns))
	}
}

func TestATurnsWordsAreSharedOutByTime(test *testing.T) {
	test.Parallel()
	passage := func(identifier string, startMs, endMs int64) *models.RecordingTranscriptSegment {
		return &models.RecordingTranscriptSegment{ID: identifier, SegmentStartMS: startMs, SegmentEndMS: endMs}
	}
	one := splitRecordingTurnText("One whole answer.", []*models.RecordingTranscriptSegment{passage("a", 0, 5000)})
	if one["a"] != "One whole answer." {
		test.Fatal("a turn of one passage was split")
	}
	cut := splitRecordingTurnText("The first sentence is here. A second one follows it.", []*models.RecordingTranscriptSegment{passage("a", 0, 5000), passage("b", 5000, 10000)})
	if cut["a"] != "The first sentence is here." || cut["b"] != "A second one follows it." {
		test.Fatalf("the cut missed the sentence end: %q", cut)
	}
	spaceless := splitRecordingTurnText("今天我们开会讨论托盘的问题", []*models.RecordingTranscriptSegment{passage("a", 0, 3000), passage("b", 3000, 9000)})
	if len(spaceless) != 2 || spaceless["a"] == "" || spaceless["b"] == "" || spaceless["a"]+spaceless["b"] != "今天我们开会讨论托盘的问题" {
		test.Fatalf("text without spaces was split into %q", spaceless)
	}
	if splitRecordingTurnText("Hi", []*models.RecordingTranscriptSegment{passage("a", 0, 1000), passage("b", 1000, 2000)}) != nil {
		test.Fatal("fewer words than passages were shared out")
	}
}

func TestASecondReadingThatIsNotWhatWasSaidKeepsTheFirstWords(test *testing.T) {
	test.Parallel()
	first := []*models.RecordingTranscriptSegment{{ID: "a", SegmentStartMS: 0, SegmentEndMS: 6000, TranscriptText: "the fixture lift moves the crate onto the second shelf before noon"}}
	for _, accurateText := range []string{`{"lift":"shelf"}`, `["crate"]`, "the crate", strings.Repeat("the fixture lift moves the crate onto the second shelf ", 3)} {
		if texts := splitRecordingTurnText(accurateText, first); texts != nil {
			test.Fatalf("%q replaced the first reading: %q", accurateText, texts)
		}
	}
	// Heard as another language: a script the first reading has none of.
	for _, accurateText := range []string{"ザ フィクスチャー リフト ムーブス ザ クレート オンツー ザ セカンド シェルフ", "더 픽스처 리프트 무브스 더 크레이트 온투 더 세컨드 셸프 비포 눈"} {
		if texts := splitRecordingTurnText(accurateText, first); texts != nil {
			test.Fatalf("%q replaced the first reading: %q", accurateText, texts)
		}
	}
	// A name in Latin letters inside speech in another script is fine.
	chinese := []*models.RecordingTranscriptSegment{{ID: "c", SegmentStartMS: 0, SegmentEndMS: 6000, TranscriptText: "我们明天下午三点开会讨论托盘的问题"}}
	if texts := splitRecordingTurnText("我们明天下午三点开会，讨论Fixture托盘的问题。", chinese); texts["c"] == "" {
		test.Fatal("a Latin name inside Chinese was refused")
	}
	if texts := splitRecordingTurnText("The fixture lift moves the crate onto the second shelf before noon.", first); texts["a"] == "" {
		test.Fatal("a faithful second reading was refused")
	}
}

func TestTheEndOfTheTurnBeforeStartsAtAWord(test *testing.T) {
	test.Parallel()
	text := strings.Repeat("alpha beta ", 40)
	tail := recordingTurnContext(text, recordingTurnContextCharacters)
	if len([]rune(tail)) > recordingTurnContextCharacters || !strings.HasPrefix(tail, "alpha") && !strings.HasPrefix(tail, "beta") {
		test.Fatalf("the context is %q", tail)
	}
}

// Each passage starts where its own words line up with the accurate text,
// however long it took to say them.
func TestSplitFollowsTheWordsNotTheTime(test *testing.T) {
	test.Parallel()
	passage := func(identifier, transcriptText string, startMs, endMs int64) *models.RecordingTranscriptSegment {
		return &models.RecordingTranscriptSegment{ID: identifier, TranscriptText: transcriptText, SegmentStartMS: startMs, SegmentEndMS: endMs}
	}
	texts := splitRecordingTurnText("Honestly, we need the database person. Our query performance is the biggest risk. I lean the same way.", []*models.RecordingTranscriptSegment{
		passage("a", "Honestly,", 0, 900),
		passage("b", "we need the database person-our query performance is the biggest risk", 900, 4000),
		passage("c", "I lean the same way,", 4000, 9000),
	})
	if texts["a"] != "Honestly," || texts["b"] != "we need the database person. Our query performance is the biggest risk." || texts["c"] != "I lean the same way." {
		test.Fatalf("the words drifted between passages: %q", texts)
	}
}
