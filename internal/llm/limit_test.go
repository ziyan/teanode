package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/decide"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestHeldProviderErrorKeepsItsVisibleText(test *testing.T) {
	until := time.Date(2031, 3, 4, 11, 0, 0, 0, time.UTC)
	for _, scenario := range []struct {
		name string
		err  error
		want string
	}{
		{"new prefix", errorprefix.New("llm: provider refused"), "provider refused"},
		{"old prefix", errors.New("llm: provider refused"), "llm: provider refused"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			hold := &providerHold{}
			hold.extend(&LimitError{Until: until}, scenario.err)
			_, err := hold.check("fixture", "", until.Add(-time.Minute))
			if err == nil {
				test.Fatal("the hold did not refuse the request")
			}
			want := "llm: provider \"fixture\" is out of allowance until 2031-03-04T11:00:00Z: the provider is held back, it last said: " + scenario.want
			if got := err.Error(); got != want {
				test.Fatalf("error = %q, want %q", got, want)
			}
			if got := errorprefix.ForPerson(err); got != want {
				test.Fatalf("visible error = %q, want %q", got, want)
			}
		})
	}
}

// limitFixture is a registry with one OpenAI-style provider in front of a
// server that answers as the test says, and a clock the test moves.
type limitFixture struct {
	registry     *Registry
	requestCount atomic.Int64
	now          time.Time
}

func newLimitFixture(test *testing.T, handle func(writer http.ResponseWriter, request *http.Request)) *limitFixture {
	fixture := &limitFixture{now: time.Date(2031, 3, 4, 10, 0, 0, 0, time.UTC)}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fixture.requestCount.Add(1)
		handle(writer, request)
	}))
	test.Cleanup(server.Close)
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{
		Name: "fixture", Kind: "openai", BaseURL: server.URL, APIKey: "fixture",
		ModelEntries: []config.AgentModelEntry{{Model: "model-one"}, {Model: "embedding-one"}},
	}}
	configuration.Agent.Models.Default = "fixture:model-one"
	registry, err := Open(&configuration.Agent)
	if err != nil {
		test.Fatal(err)
	}
	registry.now = func() time.Time { return fixture.now }
	fixture.registry = registry
	return fixture
}

func (self *limitFixture) chat() error {
	provider, model, err := self.registry.ForModel("fixture:model-one")
	if err != nil {
		return err
	}
	_, err = provider.Chat(context.Background(), &ChatRequest{Model: model, Messages: []ChatMessage{{Role: RoleUser, Content: "hello"}}})
	return err
}

func TestProviderHeldBackUntilItsReset(test *testing.T) {
	const succeeded = `{"choices":[{"message":{"role":"assistant","content":"fine"},"finish_reason":"stop"}]}`
	cases := []struct {
		name            string
		status          int
		header          map[string]string
		body            string
		wantUntilOffset time.Duration
		wantIsOutOfCred bool
		// wantHeldModel is the model a plain rate limit holds; empty when
		// the whole provider is held.
		wantHeldModel string
	}{
		{name: "retry after seconds", status: 429, header: map[string]string{"Retry-After": "90"}, body: `{"error":{"message":"slow down"}}`, wantUntilOffset: 90 * time.Second, wantHeldModel: "model-one"},
		{name: "retry delay in details", status: 429, body: `{"error":{"message":"quota","details":[{"retryDelay":"34s"}]}}`, wantUntilOffset: 34 * time.Second, wantHeldModel: "model-one"},
		{name: "nothing said", status: 429, body: `{"error":{"message":"slow down"}}`, wantUntilOffset: time.Minute, wantHeldModel: "model-one"},
		{name: "out of credit", status: 429, body: `{"error":{"code":"insufficient_quota","message":"You exceeded your current quota"}}`, wantUntilOffset: 30 * time.Minute, wantIsOutOfCred: true},
		{name: "payment required", status: 402, body: `{"error":{"message":"pay up"}}`, wantUntilOffset: 30 * time.Minute, wantIsOutOfCred: true},
		{name: "absurd retry after is clamped", status: 429, header: map[string]string{"Retry-After": "31536000"}, body: `{"error":{"message":"slow down"}}`, wantUntilOffset: 8 * 24 * time.Hour, wantHeldModel: "model-one"},
	}
	for _, scenario := range cases {
		test.Run(scenario.name, func(test *testing.T) {
			var isRefusing atomic.Bool
			isRefusing.Store(true)
			fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {
				if !isRefusing.Load() {
					_, _ = io.WriteString(writer, succeeded)
					return
				}
				for name, value := range scenario.header {
					writer.Header().Set(name, value)
				}
				writer.WriteHeader(scenario.status)
				_, _ = io.WriteString(writer, scenario.body)
			})
			wantUntil := fixture.now.Add(scenario.wantUntilOffset)

			err := fixture.chat()
			limit, isLimit := LimitOf(err)
			if !isLimit {
				test.Fatalf("the refusal is not a LimitError: %v", err)
			}
			if !limit.Until.Equal(wantUntil) || limit.IsOutOfCredit != scenario.wantIsOutOfCred || limit.Provider != "fixture" || limit.Model != scenario.wantHeldModel {
				test.Fatalf("limit = %+v, want until %s, out of credit %v", limit, wantUntil, scenario.wantIsOutOfCred)
			}
			var apiError *APIError
			if !errors.As(err, &apiError) || apiError.Status != scenario.status {
				test.Fatalf("the APIError is not reachable through the LimitError: %v", err)
			}
			if fixture.requestCount.Load() != 1 {
				test.Fatalf("requests = %d", fixture.requestCount.Load())
			}

			// Held back: refused without a request.
			if _, isLimit := LimitOf(fixture.chat()); !isLimit || fixture.requestCount.Load() != 1 {
				test.Fatalf("a held provider was asked: %d requests", fixture.requestCount.Load())
			}
			held := fixture.registry.ProviderLimits(fixture.now)
			if len(held) != 1 || held[0].Provider != "fixture" || held[0].Model != scenario.wantHeldModel || !held[0].Until.Equal(wantUntil) || held[0].IsOutOfCredit != scenario.wantIsOutOfCred || held[0].ErrorMessage == "" {
				test.Fatalf("ProviderLimits = %+v", held)
			}
			if len(fixture.registry.ProviderLimits(wantUntil)) != 0 {
				test.Fatal("the hold is listed after it ends")
			}

			// Listing models is not gated.
			before := fixture.requestCount.Load()
			_, _ = fixture.registry.TestProvider(context.Background(), "fixture")
			if fixture.requestCount.Load() != before+1 {
				test.Fatal("listing models was gated by the hold")
			}

			// The hold ends: the call goes through, and a success clears it.
			fixture.now = wantUntil
			isRefusing.Store(false)
			before = fixture.requestCount.Load()
			if err := fixture.chat(); err != nil {
				test.Fatalf("after the hold: %v", err)
			}
			if fixture.requestCount.Load() != before+1 {
				test.Fatal("no request after the hold ended")
			}
			if len(fixture.registry.ProviderLimits(fixture.now)) != 0 {
				test.Fatal("a success left the provider held")
			}
		})
	}
}

func TestRefusalsThatAreNotLimits(test *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "server error", status: 500, body: `{"error":{"message":"broken"}}`},
		{name: "bad gateway with credit words", status: 502, body: `{"error":{"message":"insufficient_quota"}}`},
		{name: "context length", status: 400, body: `{"error":{"message":"This model's maximum context length is 8192 tokens"}}`},
		{name: "policy refusal", status: 400, body: `{"error":{"message":"Invalid prompt: flagged as potentially violating our usage policy"}}`},
		{name: "unauthorized", status: 401, body: `{"error":{"message":"bad key"}}`},
		{name: "forbidden", status: 403, body: `{"error":{"message":"not allowed"}}`},
		// One request larger than the whole per-minute allowance is refused
		// with 429 after every reset, so waiting for one would never end.
		{name: "request larger than the rate limit", status: 429, body: `{"error":{"message":"Request too large for model-one on tokens per min (TPM): Limit 30000, Requested 45000. The input or output tokens must be reduced in order to run successfully.","type":"tokens","code":"rate_limit_exceeded"}}`},
	}
	for _, scenario := range cases {
		test.Run(scenario.name, func(test *testing.T) {
			fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {
				writer.WriteHeader(scenario.status)
				_, _ = io.WriteString(writer, scenario.body)
			})
			err := fixture.chat()
			if err == nil {
				test.Fatal("no error")
			}
			if _, isLimit := LimitOf(err); isLimit {
				test.Fatalf("classified as a limit: %v", err)
			}
			if len(fixture.registry.ProviderLimits(fixture.now)) != 0 {
				test.Fatal("the provider was held")
			}
		})
	}
}

// A plain rate limit on the embedding model holds that model alone: chat
// turns on the provider's other models still go out. An account out of
// credit holds every model of the provider.
func TestRateLimitHoldsOnlyItsModel(test *testing.T) {
	var isOutOfCredit atomic.Bool
	fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasSuffix(request.URL.Path, "/embeddings") {
			_, _ = io.WriteString(writer, `{"choices":[{"message":{"role":"assistant","content":"fine"},"finish_reason":"stop"}]}`)
			return
		}
		if isOutOfCredit.Load() {
			writer.WriteHeader(429)
			_, _ = io.WriteString(writer, `{"error":{"code":"insufficient_quota","message":"You exceeded your current quota"}}`)
			return
		}
		writer.Header().Set("Retry-After", "60")
		writer.WriteHeader(429)
		_, _ = io.WriteString(writer, `{"error":{"message":"slow down"}}`)
	})
	fixture.registry.configuration.Models.Embedding = "fixture:embedding-one"
	selection, err := fixture.registry.Embedding()
	if err != nil {
		test.Fatal(err)
	}
	embed := func() error {
		_, _, err := selection.Embedder.Embed(context.Background(), EmbedRequest{Model: selection.Model, Inputs: []string{"text"}})
		return err
	}
	for attempt := 0; attempt < 2; attempt++ {
		limit, isLimit := LimitOf(embed())
		if !isLimit || limit.Model != "embedding-one" {
			test.Fatalf("attempt %d: %+v", attempt, limit)
		}
	}
	if fixture.requestCount.Load() != 1 {
		test.Fatalf("requests = %d, want 1: the held model was asked again", fixture.requestCount.Load())
	}
	if err := fixture.chat(); err != nil {
		test.Fatalf("a rate limit on the embedding model refused a chat turn: %v", err)
	}
	held := fixture.registry.ProviderLimits(fixture.now)
	if len(held) != 1 || held[0].Model != "embedding-one" || !held[0].HoldsModel("fixture:embedding-one") || held[0].HoldsModel("fixture:model-one") {
		test.Fatalf("ProviderLimits = %+v", held)
	}

	// Out of credit, once the rate limit has passed: the whole provider.
	fixture.now = fixture.now.Add(2 * time.Minute)
	isOutOfCredit.Store(true)
	if limit, isLimit := LimitOf(embed()); !isLimit || limit.Model != "" || !limit.IsOutOfCredit {
		test.Fatalf("out of credit: %+v", limit)
	}
	before := fixture.requestCount.Load()
	if _, isLimit := LimitOf(fixture.chat()); !isLimit || fixture.requestCount.Load() != before {
		test.Fatal("an account out of credit did not hold the provider's other models")
	}
	held = fixture.registry.ProviderLimits(fixture.now)
	if len(held) != 1 || held[0].Model != "" || !held[0].HoldsModel("fixture:model-one") || held[0].HoldsModel("other:model-one") {
		test.Fatalf("ProviderLimits = %+v", held)
	}
}

func TestStreamErrorIsClassified(test *testing.T) {
	fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Retry-After", "60")
		writer.WriteHeader(429)
		_, _ = io.WriteString(writer, `{"error":{"message":"slow down"}}`)
	})
	provider, model, err := fixture.registry.ForModel("fixture:model-one")
	if err != nil {
		test.Fatal(err)
	}
	_, err = provider.ChatStream(context.Background(), &ChatRequest{Model: model, Messages: []ChatMessage{{Role: RoleUser, Content: "hello"}}})
	if limit, isLimit := LimitOf(err); !isLimit || !limit.Until.Equal(fixture.now.Add(time.Minute)) {
		test.Fatalf("stream open: %v", err)
	}

	// An error event inside a stream that opened is classified the same way.
	other := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {})
	guard := other.registry.guardOf(other.registry.providers["fixture"], "model-one")
	err = guard.observe(holdAdmission{}, &APIError{Status: 429, Message: "slow down", RetryAfter: 2 * time.Minute})
	if limit, isLimit := LimitOf(err); !isLimit || !limit.Until.Equal(other.now.Add(2*time.Minute)) {
		test.Fatalf("stream event: %v", err)
	}
}

func TestCodexRefusalCarriesItsResetTime(test *testing.T) {
	resetsAt := time.Date(2031, 3, 5, 8, 0, 0, 0, time.UTC)
	refuse := func(codexClient *codex, status int, body string) *APIError {
		answer := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
		var apiError *APIError
		if !errors.As(codexClient.refused(answer), &apiError) {
			test.Fatal("not an APIError")
		}
		return apiError
	}
	named := refuse(&codex{}, 429, fmt.Sprintf(`{"error":{"type":"usage_limit_reached","message":"The usage limit has been reached","resets_at":%d}}`, resetsAt.Unix()))
	if !named.ResetsAt.Equal(resetsAt) || named.Type != "usage_limit_reached" {
		test.Fatalf("named reset: %+v", named)
	}
	now := time.Date(2031, 3, 4, 10, 0, 0, 0, time.UTC)
	limit := limitFor("plan", "model", named, now)
	// A plan whose window is spent holds every model of the provider, and
	// is asked again after a few minutes rather than at the time it named:
	// its owner can reset the window before then.
	if limit == nil || !limit.Until.Equal(now.Add(planRecheckInterval)) || !limit.ResetsAt.Equal(resetsAt) || limit.IsOutOfCredit || limit.Model != "" {
		test.Fatalf("limit = %+v", limit)
	}

	// No time in the body: the window the plan said is spent gives it.
	spent := &codex{}
	spent.planUsage.last = &PlanUsage{Windows: []PlanWindow{
		{Name: "primary", UsedPercent: 100, WindowMinutes: 300, ResetsAt: time.Now().Add(time.Hour)},
		{Name: "secondary", UsedPercent: 40, WindowMinutes: 10080, ResetsAt: time.Now().Add(48 * time.Hour)},
	}}
	fromWindow := refuse(spent, 429, `{"error":{"type":"usage_limit_reached","message":"The usage limit has been reached"}}`)
	if fromWindow.ResetsAt.IsZero() || fromWindow.ResetsAt.After(time.Now().Add(2*time.Hour)) {
		test.Fatalf("window reset = %s", fromWindow.ResetsAt)
	}
	// The same with no type in the body: a spent window is the plan's limit.
	untyped := refuse(spent, 429, `{"error":{"message":"The usage limit has been reached"}}`)
	if untyped.Type != usageLimitReached || untyped.ResetsAt.IsZero() {
		test.Fatalf("untyped = %+v", untyped)
	}
	if !refuse(&codex{}, 500, `{"detail":"broken"}`).ResetsAt.IsZero() {
		test.Fatal("a server error was given a reset")
	}
}

func TestRetryAfterHeaderForms(test *testing.T) {
	now := time.Date(2031, 3, 4, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		value string
		want  time.Duration
	}{
		{name: "seconds", value: "90", want: 90 * time.Second},
		{name: "http date", value: "Tue, 04 Mar 2031 10:10:00 GMT", want: 10 * time.Minute},
		{name: "date in the past", value: "Tue, 04 Mar 2031 09:00:00 GMT", want: 0},
		{name: "zero", value: "0", want: 0},
		{name: "negative", value: "-5", want: 0},
		{name: "not a number", value: "soon", want: 0},
		{name: "infinite", value: "Inf", want: 0},
		{name: "absent", value: "", want: 0},
	}
	for _, scenario := range cases {
		test.Run(scenario.name, func(test *testing.T) {
			header := http.Header{}
			if scenario.value != "" {
				header.Set("Retry-After", scenario.value)
			}
			if got := retryAfterOf(header, now); got != scenario.want {
				test.Fatalf("retryAfterOf(%q) = %s, want %s", scenario.value, got, scenario.want)
			}
		})
	}
}

// A call admitted before another call was refused must not lift the hold
// the refusal set, whenever it finishes.
func TestEarlierSuccessDoesNotLiftALaterHold(test *testing.T) {
	fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {})
	guard := fixture.registry.guardOf(fixture.registry.providers["fixture"], "model-one")

	slowCallAdmission, err := guard.check()
	if err != nil {
		test.Fatal(err)
	}
	fastCallAdmission, err := guard.check()
	if err != nil {
		test.Fatal(err)
	}
	if _, isLimit := LimitOf(guard.observe(fastCallAdmission, &APIError{Status: 429, Message: "slow down", RetryAfter: time.Minute})); !isLimit {
		test.Fatal("the refusal set no hold")
	}
	// The slow call, admitted first, now succeeds.
	if err := guard.observe(slowCallAdmission, nil); err != nil {
		test.Fatal(err)
	}
	if _, err := guard.check(); err == nil {
		test.Fatal("a success of a call admitted before the refusal lifted the hold")
	}

	// A call admitted while the hold stood, after it ran out, lifts it.
	fixture.now = fixture.now.Add(2 * time.Minute)
	laterAdmission, err := guard.check()
	if err != nil {
		test.Fatal(err)
	}
	if err := guard.observe(laterAdmission, nil); err != nil {
		test.Fatal(err)
	}
	if len(fixture.registry.ProviderLimits(fixture.now.Add(-time.Second))) != 0 {
		test.Fatal("a success after the hold ran out left it standing")
	}
}

// streamSource is a provider whose stream the test writes by hand.
type streamSource struct {
	Provider
	source chan StreamEvent
}

func (self *streamSource) ChatStream(_ context.Context, _ *ChatRequest) (<-chan StreamEvent, error) {
	return self.source, nil
}

// A stream the caller stopped still ends with the provider's terminal
// event, so that the reader sees the cancellation and not a bare close.
func TestCancelledStreamStillDeliversItsEnd(test *testing.T) {
	fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {})
	guard := fixture.registry.guardOf(fixture.registry.providers["fixture"], "model-one")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Unbuffered and unread until after the cancel, so that the forwarder
	// is blocked sending when the cancel arrives and can pick either case.
	source := make(chan StreamEvent)
	provider := &limitedProvider{Provider: &streamSource{source: source}, guard: guard}
	events, err := provider.ChatStream(ctx, &ChatRequest{})
	if err != nil {
		test.Fatal(err)
	}
	go func() {
		defer close(source)
		// Enough text to fill the forwarder's buffer, so that it blocks.
		for range 40 {
			source <- StreamEvent{Kind: StreamText, Text: "word "}
		}
		source <- StreamEvent{Kind: StreamError, Err: context.Canceled}
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()

	var last StreamEvent
	for event := range events {
		last = event
	}
	if last.Kind != StreamError || !errors.Is(last.Err, context.Canceled) {
		test.Fatalf("the reader's last event was %+v", last)
	}

	// A source that closes without a terminal event gives the cancellation.
	silent := make(chan StreamEvent)
	provider = &limitedProvider{Provider: &streamSource{source: silent}, guard: guard}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	events, err = provider.ChatStream(ctx, &ChatRequest{})
	if err != nil {
		test.Fatal(err)
	}
	go func() {
		defer close(silent)
		for range 40 {
			silent <- StreamEvent{Kind: StreamText, Text: "word "}
		}
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	last = StreamEvent{}
	for event := range events {
		last = event
	}
	if last.Kind != StreamError || !errors.Is(last.Err, context.Canceled) {
		test.Fatalf("with no terminal event the reader's last event was %+v", last)
	}
}

// The TypeSafe client's own error type is read for its status and headers.
func TestTypeSafeRefusalHoldsTheProvider(test *testing.T) {
	now := time.Date(2031, 3, 4, 10, 0, 0, 0, time.UTC)
	header := http.Header{}
	header.Set("Retry-After", "90")
	err := fmt.Errorf("llm: decide: %w", &decide.Error{Status: 429, Said: "slow down", Header: header})
	limit := limitFor("typesafe", "model", err, now)
	if limit == nil || !limit.Until.Equal(now.Add(90*time.Second)) || limit.Model != "model" {
		test.Fatalf("limit = %+v", limit)
	}
	var refused *decide.Error
	if !errors.As(limit, &refused) {
		test.Fatal("the decide.Error is no longer under the LimitError")
	}
	if limitFor("typesafe", "model", &decide.Error{Status: 401}, now) != nil || limitFor("typesafe", "model", &decide.Error{Status: 503}, now) != nil {
		test.Fatal("a key or an outage was taken for a limit")
	}
}

// An allowance spent, reported as an event of a stream that opened with 200,
// is classified as a limit with the reset time it names.
func TestStreamEventLimitsAreClassified(test *testing.T) {
	resetsAt := time.Date(2031, 3, 5, 8, 0, 0, 0, time.UTC)
	now := time.Date(2031, 3, 4, 10, 0, 0, 0, time.UTC)

	made, server := signedIn(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(writer, "data: {\"type\":\"error\",\"error\":{\"type\":\"usage_limit_reached\",\"message\":\"The usage limit has been reached\",\"resets_at\":%d}}\n\n", resetsAt.Unix())
	})
	defer server.Close()
	events, err := made.ChatStream(context.Background(), &ChatRequest{Model: "model", Messages: []ChatMessage{{Role: RoleUser, Content: "hello"}}})
	if err != nil {
		test.Fatal(err)
	}
	var streamed error
	for event := range events {
		if event.Kind == StreamError {
			streamed = event.Err
		}
	}
	limit := limitFor("plan", "model", streamed, now)
	if limit == nil || !limit.ResetsAt.Equal(resetsAt) || !limit.Until.Equal(now.Add(planRecheckInterval)) {
		test.Fatalf("codex event: %v, limit %+v", streamed, limit)
	}

	// A failure that names nothing about allowance stays an outage.
	made, server = signedIn(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, "data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"message\":\"boom\"}}}\n\n")
	})
	defer server.Close()
	events, err = made.ChatStream(context.Background(), &ChatRequest{Model: "model", Messages: []ChatMessage{{Role: RoleUser, Content: "hello"}}})
	if err != nil {
		test.Fatal(err)
	}
	for event := range events {
		if event.Kind == StreamError && limitFor("plan", "model", event.Err, now) != nil {
			test.Fatalf("an outage was taken for a limit: %v", event.Err)
		}
	}

	// The OpenAI-compatible parser keeps the code and a delay.
	fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, "data: {\"error\":{\"message\":\"You exceeded your quota\",\"type\":\"insufficient_quota\",\"code\":\"insufficient_quota\"}}\n\n")
	})
	provider, model, err := fixture.registry.ForModel("fixture:model-one")
	if err != nil {
		test.Fatal(err)
	}
	events, err = provider.ChatStream(context.Background(), &ChatRequest{Model: model, Messages: []ChatMessage{{Role: RoleUser, Content: "hello"}}})
	if err != nil {
		test.Fatal(err)
	}
	var lastEvent StreamEvent
	for event := range events {
		lastEvent = event
	}
	limit, isLimit := LimitOf(lastEvent.Err)
	if !isLimit || !limit.IsOutOfCredit {
		test.Fatalf("openai event: %+v", lastEvent)
	}
	if again := fixture.registry.ProviderLimits(fixture.now); len(again) != 1 {
		test.Fatalf("the event set no hold: %+v", again)
	}

	delay := streamLimitError("slow down", "", "rate_limit_exceeded", 0, 30)
	if delay == nil || delay.Status != 429 || delay.RetryAfter != 30*time.Second {
		test.Fatalf("delay = %+v", delay)
	}
	if streamLimitError("bad request", "invalid_request_error", "", 0, 0) != nil {
		test.Fatal("an invalid request was taken for a limit")
	}
}
