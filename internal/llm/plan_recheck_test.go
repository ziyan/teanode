package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A plan whose window is spent is asked again every few minutes, and the
// first answer says it is back: its owner reset the window days before the
// time it named.
func TestSpentPlanIsAskedAgainUntilItIsBack(test *testing.T) {
	resetsAt := time.Date(2031, 3, 9, 10, 0, 0, 0, time.UTC)
	var requestCount atomic.Int32
	// The plan's own client, at a fake service, in place of the fixture's.
	fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {})
	plan, server := signedIn(test, func(writer http.ResponseWriter, request *http.Request) {
		// The first request and the first time it is asked again are
		// refused; the second time, the window has been reset.
		if requestCount.Add(1) <= 2 {
			writer.WriteHeader(http.StatusTooManyRequests)
			_, _ = fmt.Fprintf(writer, `{"error":{"type":"usage_limit_reached","message":"The usage limit has been reached","resets_at":%d}}`, resetsAt.Unix())
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, "data: "+`{"type":"response.output_text.delta","delta":"OK"}`+"\n\n")
		_, _ = io.WriteString(writer, "data: "+`{"type":"response.completed","response":{"id":"r"}}`+"\n\n")
	})
	defer server.Close()
	fixture.registry.providers["fixture"].service = plan
	registry := fixture.registry
	var clockMutex sync.Mutex
	clock := fixture.now
	registry.now = func() time.Time {
		clockMutex.Lock()
		defer clockMutex.Unlock()
		return clock
	}
	registry.wait = func(duration time.Duration) {
		clockMutex.Lock()
		defer clockMutex.Unlock()
		clock = clock.Add(duration)
	}
	backs := make(chan string, 4)
	registry.OnProviderBack(func(provider string) { backs <- provider })

	provider, model, err := registry.ForModel("fixture:model-one")
	if err != nil {
		test.Fatal(err)
	}
	_, err = provider.Chat(context.Background(), &ChatRequest{Model: model, Messages: []ChatMessage{{Role: RoleUser, Content: "hello"}}})
	limit, isLimit := LimitOf(err)
	if !isLimit || !limit.Until.Equal(fixture.now.Add(planRecheckInterval)) || !limit.ResetsAt.Equal(resetsAt) {
		test.Fatalf("first refusal: %v", err)
	}

	select {
	case back := <-backs:
		if back != "fixture" {
			test.Fatalf("back = %q", back)
		}
	case <-time.After(10 * time.Second):
		test.Fatalf("the plan was never found back; %d requests", requestCount.Load())
	}
	if count := requestCount.Load(); count != 3 {
		test.Fatalf("%d requests, want the refused one and two asking again", count)
	}
	if _, err := provider.Chat(context.Background(), &ChatRequest{Model: model, Messages: []ChatMessage{{Role: RoleUser, Content: "hello"}}}); err != nil {
		test.Fatalf("after the plan was back: %v", err)
	}
}

// A plain rate limit is not a plan's window, and nothing asks it again.
func TestRateLimitIsNotAskedAgain(test *testing.T) {
	var requestCount atomic.Int32
	fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {
		requestCount.Add(1)
		writer.Header().Set("Retry-After", "60")
		writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(writer, `{"error":{"type":"rate_limit_exceeded","message":"slow down"}}`)
	})
	waited := make(chan time.Duration, 1)
	fixture.registry.wait = func(duration time.Duration) { waited <- duration }
	if _, isLimit := LimitOf(fixture.chat()); !isLimit {
		test.Fatal("not a limit")
	}
	select {
	case duration := <-waited:
		test.Fatalf("a rate limit was asked again after %s", duration)
	case <-time.After(200 * time.Millisecond):
	}
	if count := requestCount.Load(); count != 1 {
		test.Fatalf("%d requests", count)
	}
}

// Between two questions a spent plan is still reported held, until its reset
// or an answer: work that checks before starting must not take the moment
// after the hold runs out for the plan being back.
func TestSpentPlanStaysHeldBetweenQuestions(test *testing.T) {
	now := time.Date(2031, 3, 4, 10, 0, 0, 0, time.UTC)
	hold := &providerHold{}
	limit := &LimitError{Provider: "plan", Until: now.Add(planRecheckInterval), ResetsAt: now.Add(5 * 24 * time.Hour), Err: errors.New("llm: spent")}
	hold.extend(limit, limit)
	held, isHeld := hold.limitAt("plan", "", now.Add(planRecheckInterval+time.Minute))
	if !isHeld || !held.LimitError().BackAt().Equal(limit.ResetsAt) {
		test.Fatalf("held = %+v, %v", held, isHeld)
	}
	if _, err := hold.check("plan", "", now.Add(planRecheckInterval+time.Minute)); err != nil {
		test.Fatalf("the plan is not asked again after the hold runs out: %v", err)
	}
	if !hold.lift(hold.setCount) {
		test.Fatal("the lift found no hold")
	}
	if _, isHeld := hold.limitAt("plan", "", now.Add(planRecheckInterval+time.Minute)); isHeld {
		test.Fatal("still held after an answer")
	}
}
