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
)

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
		ModelEntries: []config.AgentModelEntry{{Model: "model-one"}},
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
	}{
		{name: "retry after seconds", status: 429, header: map[string]string{"Retry-After": "90"}, body: `{"error":{"message":"slow down"}}`, wantUntilOffset: 90 * time.Second},
		{name: "retry delay in details", status: 429, body: `{"error":{"message":"quota","details":[{"retryDelay":"34s"}]}}`, wantUntilOffset: 34 * time.Second},
		{name: "nothing said", status: 429, body: `{"error":{"message":"slow down"}}`, wantUntilOffset: time.Minute},
		{name: "out of credit", status: 429, body: `{"error":{"code":"insufficient_quota","message":"You exceeded your current quota"}}`, wantUntilOffset: 30 * time.Minute, wantIsOutOfCred: true},
		{name: "payment required", status: 402, body: `{"error":{"message":"pay up"}}`, wantUntilOffset: 30 * time.Minute, wantIsOutOfCred: true},
		{name: "absurd retry after is clamped", status: 429, header: map[string]string{"Retry-After": "31536000"}, body: `{"error":{"message":"slow down"}}`, wantUntilOffset: 8 * 24 * time.Hour},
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
			if !limit.Until.Equal(wantUntil) || limit.IsOutOfCredit != scenario.wantIsOutOfCred || limit.Provider != "fixture" {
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
			if len(held) != 1 || held[0].Provider != "fixture" || !held[0].Until.Equal(wantUntil) || held[0].IsOutOfCredit != scenario.wantIsOutOfCred || held[0].ErrorMessage == "" {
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

func TestEmbeddingIsHeldWithTheProvider(test *testing.T) {
	fixture := newLimitFixture(test, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Retry-After", "60")
		writer.WriteHeader(429)
		_, _ = io.WriteString(writer, `{"error":{"message":"slow down"}}`)
	})
	fixture.registry.configuration.Models.Embedding = "fixture:model-one"
	selection, err := fixture.registry.Embedding()
	if err != nil {
		test.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		_, _, err = selection.Embedder.Embed(context.Background(), EmbedRequest{Model: selection.Model, Inputs: []string{"text"}})
		if _, isLimit := LimitOf(err); !isLimit {
			test.Fatalf("attempt %d: %v", attempt, err)
		}
	}
	if fixture.requestCount.Load() != 1 {
		test.Fatalf("requests = %d, want 1", fixture.requestCount.Load())
	}
	// The chat client of the same provider shares the hold.
	if _, isLimit := LimitOf(fixture.chat()); !isLimit || fixture.requestCount.Load() != 1 {
		test.Fatal("the hold is not shared by the provider's clients")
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
	guard := other.registry.guardOf(other.registry.providers["fixture"])
	err = guard.observe(&APIError{Status: 429, Message: "slow down", RetryAfter: 2 * time.Minute})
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
	limit := limitFor("plan", named, now)
	if limit == nil || !limit.Until.Equal(resetsAt) || limit.IsOutOfCredit {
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
