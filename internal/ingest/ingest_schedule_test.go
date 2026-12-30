package ingest

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/llm"
)

// A source that could not reach its computer tries again soon; one whose
// computer is away tries again in a few minutes, or at its scheduled time
// if that comes first, rather than waiting for its hour.
func TestASourceThatCouldNotReachItsComputerTriesAgainSoon(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 14, 9, 0, 0, 0, time.UTC)
	tomorrow, shortly := now.Add(20*time.Hour), now.Add(time.Minute)
	for _, each := range []struct {
		what       string
		waiting    waitingForDevice
		isAttached bool
		hasMore    bool
		scheduled  time.Time
		want       time.Time
	}{
		{"a laptop that is closed", waitingForDevice{name: "laptop"}, false, false, tomorrow, now.Add(ingestRetry)},
		{"a laptop that is closed, due sooner anyway", waitingForDevice{name: "laptop"}, false, false, shortly, shortly},
		{"a laptop that is closed, with no schedule", waitingForDevice{name: "laptop"}, false, false, time.Time{}, now.Add(ingestRetry)},
		{"a laptop that is closed partway through", waitingForDevice{name: "laptop"}, false, true, tomorrow, now.Add(ingestSoon)},
		{"an answer cut off by a restart", waitingForDevice{name: "laptop"}, true, false, tomorrow, now.Add(ingestSoon)},
		{"another source reading", waitingForDevice{name: "laptop", readingOther: "chat"}, true, false, tomorrow, now.Add(ingestSoon)},
		{"another source waiting longer", waitingForDevice{name: "laptop", behindOther: "drive"}, true, false, tomorrow, now.Add(ingestSoon)},
	} {
		if got := waitedUntil(&each.waiting, each.isAttached, each.hasMore, each.scheduled, now); !got.Equal(each.want) {
			t.Errorf("%s: tries again at %s, want %s", each.what, got, each.want)
		}
	}
}

// A request to read a source is answered by the pass that finishes after
// it; one with a page that ran out of time keeps it for the next pass,
// but not for ever.
func TestARequestOutlivesOneUnfinishedPassOnly(t *testing.T) {
	t.Parallel()
	cursor := map[string]any{}
	first := time.Date(2026, 8, 14, 9, 0, 0, 0, time.UTC)
	second := first.Add(time.Minute)
	third := second.Add(time.Minute)
	if answered := requestsAnsweredBefore(cursor, first, true); !answered.IsZero() {
		t.Fatalf("an unfinished pass answers nothing the first time: %v", answered)
	}
	if answered := requestsAnsweredBefore(cursor, second, true); !answered.Equal(first) {
		t.Fatalf("a second unfinished pass answers what was asked before the first: %v", answered)
	}
	if answered := requestsAnsweredBefore(cursor, third, false); !answered.Equal(third) {
		t.Fatalf("a finished pass answers what was asked before it began: %v", answered)
	}
	if _, isKept := cursor[cursorRequestKeptSince]; isKept {
		t.Fatalf("and forgets the unfinished passes")
	}
}

// A source waits for the embedding model's reset only when embedding is all it
// has left: with pages still to read, or after a failure, its normal schedule
// stands, or a scan would be paused for hours by a model it does not need.
func TestASourceWaitsForTheEmbeddingResetOnlyWhenEmbeddingIsAllThatIsLeft(test *testing.T) {
	test.Parallel()
	now := time.Now()
	soon := now.Add(20 * time.Second)
	reset := now.Add(3 * time.Hour)
	limit := &llm.LimitError{Until: reset}
	for name, testCase := range map[string]struct {
		isLimit, hasUnreadPages, hasFailed bool
		want                               time.Time
	}{
		"only embedding is left": {true, false, false, reset},
		"pages are still unread": {true, true, false, soon},
		"the run failed":         {true, false, true, soon},
		"no limit":               {false, false, false, soon},
	} {
		if got := nextRunAfterEmbeddingLimit(soon, limit, testCase.isLimit, testCase.hasUnreadPages, testCase.hasFailed); !got.Equal(testCase.want) {
			test.Errorf("%s: next run %s, want %s", name, got, testCase.want)
		}
	}
}
func TestSentCursorPreservesPrecisionAndRejectsMalformedState(test *testing.T) {
	test.Parallel()
	original := sentIngestCursor{ReceivedAt: time.Date(2030, 1, 1, 12, 0, 0, 123456000, time.UTC), ItemID: "fixture-item"}
	encoded, err := original.encode()
	if err != nil {
		test.Fatal(err)
	}
	decoded, err := readSentCursor(map[string]any{"before": encoded}, time.Now())
	if err != nil || decoded != original {
		test.Fatalf("roundtrip=%+v, %v", decoded, err)
	}
	for _, invalid := range []any{42, "bad-time", "v1:bad-base64!", "v1:" + base64.RawURLEncoding.EncodeToString([]byte(`{"itemId":"fixture"}`))} {
		if _, err := readSentCursor(map[string]any{"before": invalid}, time.Now()); err == nil {
			test.Fatalf("accepted invalid cursor: %v", invalid)
		}
	}
}
