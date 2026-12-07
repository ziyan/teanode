package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/decide"
)

// What a provider that refuses for want of allowance is held back for, when
// it does not say how long: an account out of credit gives no time, and
// somebody may pay at any moment, so it is asked again now and then; a rate
// limit that names nothing is most likely a matter of seconds.
const (
	outOfCreditHoldLifetime = 30 * time.Minute
	unsaidLimitHoldLifetime = time.Minute

	// maximumHoldLifetime bounds what a provider can make the server wait
	// by what it says: a reset time a month away is a mistake or a
	// misreading, and trusting it would silence the provider for as long.
	maximumHoldLifetime = 8 * 24 * time.Hour
)

// limitFor is the LimitError for an error that is a provider refusing for
// want of allowance, or nil when it is anything else.
//
// What is never a limit, whatever its words: a request that is too long, a
// refusal on policy, a key that is wrong or not allowed, and a service that
// is failing. Holding the provider back for those would stop work that the
// next request, or a fix, gets through.
func limitFor(provider string, err error, now time.Time) *LimitError {
	if err == nil {
		return nil
	}
	if IsContextLengthError(err) || IsPolicyRefusal(err) {
		return nil
	}
	var apiError *APIError
	hasAPIError := errors.As(err, &apiError)
	if hasAPIError {
		switch {
		case apiError.Status == http.StatusUnauthorized, apiError.Status == http.StatusForbidden, apiError.Status >= 500:
			return nil
		}
	}
	var resetsAt time.Time
	var retryAfter time.Duration
	if hasAPIError {
		resetsAt, retryAfter = apiError.ResetsAt, apiError.RetryAfter
	}
	var until time.Time
	isOutOfCredit := IsOutOfCreditError(err)
	switch {
	case isOutOfCredit:
		until = now.Add(outOfCreditHoldLifetime)
	case hasAPIError && (apiError.Status == http.StatusTooManyRequests || apiError.Type == usageLimitReached):
		until = now.Add(unsaidLimitHoldLifetime)
		if retryAfter > 0 {
			until = now.Add(retryAfter)
		}
	default:
		return nil
	}
	if resetsAt.After(now) {
		until = resetsAt
	}
	if latest := now.Add(maximumHoldLifetime); until.After(latest) {
		until = latest
	}
	return &LimitError{Provider: provider, Until: until, IsOutOfCredit: isOutOfCredit, Err: err}
}

// providerHold is what the registry remembers of a provider that refused for
// want of allowance.
type providerHold struct {
	mutex         sync.Mutex
	until         time.Time
	isOutOfCredit bool
	errorMessage  string
}

// holdGuard is one provider's hold, with the clock and name it is read by,
// shared by every client the registry hands out for that provider.
type holdGuard struct {
	provider string
	hold     *providerHold
	now      func() time.Time
}

// guardOf is the guard for a provider the registry holds.
func (self *Registry) guardOf(entry *providerEntry) *holdGuard {
	return &holdGuard{provider: entry.configuration.Name, hold: &entry.hold, now: self.clock}
}

// clock is the time the holds are judged by.
func (self *Registry) clock() time.Time {
	if self.now != nil {
		return self.now()
	}
	return time.Now()
}

// check refuses a call while the provider is held back, without a request.
func (self *holdGuard) check() error {
	self.hold.mutex.Lock()
	defer self.hold.mutex.Unlock()
	if !self.now().Before(self.hold.until) {
		return nil
	}
	return &LimitError{
		Provider:      self.provider,
		Until:         self.hold.until,
		IsOutOfCredit: self.hold.isOutOfCredit,
		Err:           fmt.Errorf("the provider is held back, it last said: %s", self.hold.errorMessage),
	}
}

// observe is what a call answered. A success lifts the hold, since the
// provider is evidently taking requests; a refusal for want of allowance
// sets it and comes back as a LimitError around the original error; any
// other error is returned as it is.
func (self *holdGuard) observe(err error) error {
	if err == nil {
		self.hold.mutex.Lock()
		self.hold.until = time.Time{}
		self.hold.mutex.Unlock()
		return nil
	}
	if _, isLimit := LimitOf(err); isLimit {
		return err
	}
	now := self.now()
	limit := limitFor(self.provider, err, now)
	if limit == nil {
		return err
	}
	self.hold.mutex.Lock()
	isExtended := limit.Until.After(self.hold.until)
	if isExtended {
		self.hold.until = limit.Until
		self.hold.isOutOfCredit = limit.IsOutOfCredit
		self.hold.errorMessage = err.Error()
	}
	self.hold.mutex.Unlock()
	if isExtended {
		log.Noticef("provider %q is out of allowance until %s", self.provider, limit.Until.UTC().Format(time.RFC3339))
	}
	return limit
}

// ProviderLimits is the providers held back as of now, by name.
func (self *Registry) ProviderLimits(now time.Time) []ProviderLimit {
	if self == nil {
		return nil
	}
	var limits []ProviderLimit
	for name, entry := range self.providers {
		entry.hold.mutex.Lock()
		if now.Before(entry.hold.until) {
			limits = append(limits, ProviderLimit{
				Provider:      name,
				Until:         entry.hold.until,
				IsOutOfCredit: entry.hold.isOutOfCredit,
				ErrorMessage:  entry.hold.errorMessage,
			})
		}
		entry.hold.mutex.Unlock()
	}
	sort.Slice(limits, func(left, right int) bool { return limits[left].Provider < limits[right].Provider })
	return limits
}

// limitedProvider is a chat provider that refuses calls itself while it is
// held back. Kind and ListModels pass straight through: asking what a
// provider offers is how an operator finds out it is back.
type limitedProvider struct {
	Provider
	guard *holdGuard
}

func (self *limitedProvider) Chat(ctx context.Context, request *ChatRequest) (*ChatResponse, error) {
	if err := self.guard.check(); err != nil {
		return nil, err
	}
	response, err := self.Provider.Chat(ctx, request)
	if err := self.guard.observe(err); err != nil {
		return nil, err
	}
	return response, nil
}

func (self *limitedProvider) ChatStream(ctx context.Context, request *ChatRequest) (<-chan StreamEvent, error) {
	if err := self.guard.check(); err != nil {
		return nil, err
	}
	source, err := self.Provider.ChatStream(ctx, request)
	if err != nil {
		return nil, self.guard.observe(err)
	}
	events := make(chan StreamEvent, 16)
	go func() {
		defer close(events)
		for event := range source {
			switch event.Kind {
			case StreamError:
				event.Err = self.guard.observe(event.Err)
			case StreamDone:
				_ = self.guard.observe(nil)
			}
			select {
			case events <- event:
			case <-ctx.Done():
				// Nobody is reading any more; the source still has to be
				// drained, or it would wait forever to send.
				for range source {
				}
				return
			}
		}
	}()
	return events, nil
}

type limitedEmbedder struct {
	Embedder
	guard *holdGuard
}

func (self *limitedEmbedder) Embed(ctx context.Context, request EmbedRequest) ([][]float32, Usage, error) {
	if err := self.guard.check(); err != nil {
		return nil, Usage{}, err
	}
	vectors, usage, err := self.Embedder.Embed(ctx, request)
	if err := self.guard.observe(err); err != nil {
		return nil, usage, err
	}
	return vectors, usage, nil
}

type limitedTranscriber struct {
	Transcriber
	guard *holdGuard
}

func (self *limitedTranscriber) Transcribe(ctx context.Context, request *TranscriptionRequest) (*TranscriptionResponse, error) {
	if err := self.guard.check(); err != nil {
		return nil, err
	}
	response, err := self.Transcriber.Transcribe(ctx, request)
	if err := self.guard.observe(err); err != nil {
		return nil, err
	}
	return response, nil
}

type limitedDecider struct {
	Decider
	guard *holdGuard
}

func (self *limitedDecider) Decide(ctx context.Context, state string, questions map[string]decide.Question) (decide.Answers, error) {
	if err := self.guard.check(); err != nil {
		return nil, err
	}
	answers, err := self.Decider.Decide(ctx, state, questions)
	if err := self.guard.observe(err); err != nil {
		return nil, err
	}
	return answers, nil
}
