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

	// cancelledDeliveryWait is how long the terminal event of a cancelled
	// stream is offered to a reader that has not taken it yet. A reader that
	// is gone must not keep the forwarding goroutine alive.
	cancelledDeliveryWait = time.Second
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
	var decideError *decide.Error
	var status int
	var errorType string
	var resetsAt time.Time
	var retryAfter time.Duration
	switch {
	case errors.As(err, &apiError):
		status, errorType, resetsAt, retryAfter = apiError.Status, apiError.Type, apiError.ResetsAt, apiError.RetryAfter
	case errors.As(err, &decideError):
		// TypeSafe's client has its own error type, which says the status
		// and carries the headers; read the same way, so that its 429 holds
		// the provider back as any other does.
		status, retryAfter = decideError.Status, retryAfterOf(decideError.Header, now)
	}
	switch {
	case status == http.StatusUnauthorized, status == http.StatusForbidden, status >= 500:
		return nil
	}
	var until time.Time
	isOutOfCredit := IsOutOfCreditError(err)
	switch {
	case isOutOfCredit:
		until = now.Add(outOfCreditHoldLifetime)
	case status == http.StatusTooManyRequests || errorType == usageLimitReached:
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

	// setCount is how many times a refusal has set or extended the hold. A
	// call remembers it when it is admitted, so that a success can tell
	// whether the hold it would lift was set after the call began.
	setCount uint64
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
// A call that is let through gets the hold's setCount as it stood, to give
// back to observe.
func (self *holdGuard) check() (uint64, error) {
	self.hold.mutex.Lock()
	defer self.hold.mutex.Unlock()
	if !self.now().Before(self.hold.until) {
		return self.hold.setCount, nil
	}
	return 0, &LimitError{
		Provider:      self.provider,
		Until:         self.hold.until,
		IsOutOfCredit: self.hold.isOutOfCredit,
		Err:           fmt.Errorf("the provider is held back, it last said: %s", self.hold.errorMessage),
	}
}

// observe is what a call answered, with the setCount check gave it. A
// success lifts the hold, since the provider is evidently taking requests,
// but only a hold that was already set when the call was admitted: a call
// that began before another one was refused says nothing about whether the
// provider takes requests now, and lifting that hold would send new requests
// out before the time the provider named. A refusal for want of allowance
// sets the hold and comes back as a LimitError around the original error;
// any other error is returned as it is.
func (self *holdGuard) observe(admittedSetCount uint64, err error) error {
	if err == nil {
		self.hold.mutex.Lock()
		if self.hold.setCount == admittedSetCount {
			self.hold.until = time.Time{}
		}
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
		self.hold.setCount++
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
	admittedSetCount, err := self.guard.check()
	if err != nil {
		return nil, err
	}
	response, err := self.Provider.Chat(ctx, request)
	if err := self.guard.observe(admittedSetCount, err); err != nil {
		return nil, err
	}
	return response, nil
}

func (self *limitedProvider) ChatStream(ctx context.Context, request *ChatRequest) (<-chan StreamEvent, error) {
	admittedSetCount, err := self.guard.check()
	if err != nil {
		return nil, err
	}
	source, err := self.Provider.ChatStream(ctx, request)
	if err != nil {
		return nil, self.guard.observe(admittedSetCount, err)
	}
	observed := func(event StreamEvent) StreamEvent {
		switch event.Kind {
		case StreamError:
			event.Err = self.guard.observe(admittedSetCount, event.Err)
		case StreamDone:
			_ = self.guard.observe(admittedSetCount, nil)
		}
		return event
	}
	events := make(chan StreamEvent, 16)
	go func() {
		defer close(events)
		for event := range source {
			event = observed(event)
			select {
			case events <- event:
				continue
			case <-ctx.Done():
			}
			// Nobody may be reading any more, but a reader that stopped
			// the stream is waiting to hear how it ended: without the
			// provider's terminal event it sees a closed stream with no
			// answer and reports a generic failure instead of the
			// cancellation, and loses the text it had so far. So the
			// terminal event is still delivered, for a limited time.
			terminal := event
			isTerminal := event.Kind == StreamError || event.Kind == StreamDone
			for !isTerminal {
				next, isOpen := <-source
				if !isOpen {
					break
				}
				terminal = observed(next)
				isTerminal = terminal.Kind == StreamError || terminal.Kind == StreamDone
			}
			if !isTerminal {
				terminal = StreamEvent{Kind: StreamError, Err: ctx.Err()}
			}
			timer := time.NewTimer(cancelledDeliveryWait)
			select {
			case events <- terminal:
			case <-timer.C:
			}
			timer.Stop()
			// The source still has to be drained, or it would wait
			// forever to send.
			for range source {
			}
			return
		}
	}()
	return events, nil
}

type limitedEmbedder struct {
	Embedder
	guard *holdGuard
}

func (self *limitedEmbedder) Embed(ctx context.Context, request EmbedRequest) ([][]float32, Usage, error) {
	admittedSetCount, err := self.guard.check()
	if err != nil {
		return nil, Usage{}, err
	}
	vectors, usage, err := self.Embedder.Embed(ctx, request)
	if err := self.guard.observe(admittedSetCount, err); err != nil {
		return nil, usage, err
	}
	return vectors, usage, nil
}

type limitedTranscriber struct {
	Transcriber
	guard *holdGuard
}

func (self *limitedTranscriber) Transcribe(ctx context.Context, request *TranscriptionRequest) (*TranscriptionResponse, error) {
	admittedSetCount, err := self.guard.check()
	if err != nil {
		return nil, err
	}
	response, err := self.Transcriber.Transcribe(ctx, request)
	if err := self.guard.observe(admittedSetCount, err); err != nil {
		return nil, err
	}
	return response, nil
}

type limitedDecider struct {
	Decider
	guard *holdGuard
}

func (self *limitedDecider) Decide(ctx context.Context, state string, questions map[string]decide.Question) (decide.Answers, error) {
	admittedSetCount, err := self.guard.check()
	if err != nil {
		return nil, err
	}
	answers, err := self.Decider.Decide(ctx, state, questions)
	if err := self.guard.observe(admittedSetCount, err); err != nil {
		return nil, err
	}
	return answers, nil
}
