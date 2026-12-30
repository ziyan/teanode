package llm

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/decide"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// What a provider that refuses for want of allowance is held back for, when
// it does not say how long: an account out of credit gives no time, and
// somebody may pay at any moment, so it is asked again now and then; a rate
// limit that names nothing is most likely a matter of seconds.
const (
	outOfCreditHoldLifetime = 30 * time.Minute
	unsaidLimitHoldLifetime = time.Minute

	// planRecheckInterval is how long a plan whose window is spent is held
	// back before it is asked again. The plan names when the window turns
	// over, but its owner can reset it before then, and a hold kept to the
	// named time went on refusing for days after one.
	planRecheckInterval = 5 * time.Minute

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
// want of allowance, or nil when it is anything else. model is the model the
// refused call was for.
//
// What is never a limit, whatever its words: a request that is too long, a
// refusal on policy, a key that is wrong or not allowed, and a service that
// is failing. Holding the provider back for those would stop work that the
// next request, or a fix, gets through.
//
// A plain rate limit holds back only the model it was answered for: the
// provider counts requests and tokens per model, so one model being busy
// says nothing about the others, and holding the whole provider would refuse
// every chat turn because the embedding model was asked too often. An
// account out of credit, a payment required, and a plan whose window is
// spent hold the whole provider, since no model of it takes requests then.
func limitFor(provider string, model string, err error, now time.Time) *LimitError {
	if err == nil {
		return nil
	}
	if IsContextLengthError(err) || IsPolicyRefusal(err) || isLargerThanRateLimit(err) {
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
	heldModel := ""
	switch {
	case isOutOfCredit:
		until = now.Add(outOfCreditHoldLifetime)
	case status == http.StatusTooManyRequests || errorType == usageLimitReached:
		until = now.Add(unsaidLimitHoldLifetime)
		if retryAfter > 0 {
			until = now.Add(retryAfter)
		}
		if errorType != usageLimitReached && !resetsAt.After(now) {
			heldModel = model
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
	var planResetsAt time.Time
	if errorType == usageLimitReached {
		if recheck := now.Add(planRecheckInterval); until.After(recheck) {
			planResetsAt, until = until, recheck
		}
	}
	return &LimitError{Provider: provider, Model: heldModel, Until: until, ResetsAt: planResetsAt, IsOutOfCredit: isOutOfCredit, Err: err}
}

// isLargerThanRateLimit says a provider refused one request for being larger
// than its whole per-minute allowance. OpenAI answers that with 429 and the
// code of a rate limit ("Request too large for ... on tokens per min (TPM):
// Limit 30000, Requested 45000"), but waiting does not help: the same request
// is refused after every reset, so held as a limit it would be sent again for
// ever, and hold back the model each time.
func isLargerThanRateLimit(err error) bool {
	message := err.Error() // error-text-audit: compares provider refusal words
	var apiError *APIError
	if errors.As(err, &apiError) {
		message = apiError.Message
	}
	return strings.Contains(strings.ToLower(message), "request too large")
}

// providerHold is what the registry remembers of a provider, or of one of
// its models, that refused for want of allowance.
type providerHold struct {
	mutex         sync.Mutex
	until         time.Time
	resetsAt      time.Time
	isOutOfCredit bool
	errorMessage  string

	// isHeld says a refusal set the hold and no success has lifted it
	// since, whether or not until has passed: a plan held past until is
	// asked again, and only an answer says it is back.
	isHeld bool

	// setCount is how many times a refusal has set or extended the hold. A
	// call remembers it when it is admitted, so that a success can tell
	// whether the hold it would lift was set after the call began.
	setCount uint64
}

// holdGuard is the holds one model of a provider is subject to: the
// provider's own, shared by every client the registry hands out for that
// provider, and the model's, shared by every client for that model.
type holdGuard struct {
	provider     string
	model        string
	providerHold *providerHold
	modelHold    *providerHold
	now          func() time.Time

	// onBack is called when a success lifts a hold, and onPlanSpent when a
	// plan's spent window sets one; either may be nil. Both are called on
	// the request's path, so neither may wait on anything.
	onBack      func()
	onPlanSpent func()
}

// holdAdmission is the setCount of each of a guard's holds as they stood when
// check let a call through.
type holdAdmission struct {
	providerSetCount uint64
	modelSetCount    uint64
}

// guardOf is the guard for a model of a provider the registry holds.
func (self *Registry) guardOf(entry *providerEntry, model string) *holdGuard {
	name := entry.configuration.Name
	return &holdGuard{provider: name, model: model, providerHold: &entry.hold, modelHold: entry.modelHold(model), now: self.clock,
		onBack: func() { go self.providerBack(name) }}
}

// modelHold is the hold of one of the provider's models, made the first time
// the model is asked for.
func (self *providerEntry) modelHold(model string) *providerHold {
	self.modelHoldsMutex.Lock()
	defer self.modelHoldsMutex.Unlock()
	if self.modelHolds == nil {
		self.modelHolds = map[string]*providerHold{}
	}
	hold := self.modelHolds[model]
	if hold == nil {
		hold = &providerHold{}
		self.modelHolds[model] = hold
	}
	return hold
}

// clock is the time the holds are judged by.
func (self *Registry) clock() time.Time {
	if self.now != nil {
		return self.now()
	}
	return time.Now()
}

// check refuses a call while the provider, or the model, is held back,
// without a request. A call that is let through gets the holds' setCounts as
// they stood, to give back to observe.
func (self *holdGuard) check() (holdAdmission, error) {
	providerSetCount, err := self.providerHold.check(self.provider, "", self.now())
	if err != nil {
		return holdAdmission{}, err
	}
	modelSetCount, err := self.modelHold.check(self.provider, self.model, self.now())
	if err != nil {
		return holdAdmission{}, err
	}
	return holdAdmission{providerSetCount: providerSetCount, modelSetCount: modelSetCount}, nil
}

// check refuses while the hold stands, and otherwise answers its setCount.
// model is empty for the provider's own hold.
func (self *providerHold) check(provider string, model string, now time.Time) (uint64, error) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if !now.Before(self.until) {
		return self.setCount, nil
	}
	return 0, &LimitError{
		Provider:      provider,
		Model:         model,
		Until:         self.until,
		ResetsAt:      self.resetsAt,
		IsOutOfCredit: self.isOutOfCredit,
		Err:           errorprefix.Errorf("llm: the provider is held back, it last said: %s", self.errorMessage),
	}
}

// observe is what a call answered, with the admission check gave it. A
// success lifts the holds, since the provider is evidently taking requests,
// but only a hold that was already set when the call was admitted: a call
// that began before another one was refused says nothing about whether the
// provider takes requests now, and lifting that hold would send new requests
// out before the time the provider named. A refusal for want of allowance
// sets the provider's hold, or the model's for a plain rate limit, and comes
// back as a LimitError around the original error; any other error is
// returned as it is.
func (self *holdGuard) observe(admission holdAdmission, err error) error {
	if err == nil {
		isProviderBack := self.providerHold.lift(admission.providerSetCount)
		isModelBack := self.modelHold.lift(admission.modelSetCount)
		if (isProviderBack || isModelBack) && self.onBack != nil {
			self.onBack()
		}
		return nil
	}
	if _, isLimit := LimitOf(err); isLimit {
		return err
	}
	now := self.now()
	limit := limitFor(self.provider, self.model, err, now)
	if limit == nil {
		return err
	}
	hold := self.providerHold
	if limit.Model != "" {
		hold = self.modelHold
	}
	if hold.extend(limit, err) {
		switch {
		case limit.Model != "":
			log.Noticef("model %q of provider %q is rate limited until %s", limit.Model, self.provider, limit.Until.UTC().Format(time.RFC3339))
		case !limit.ResetsAt.IsZero():
			log.Noticef("provider %q is out of allowance until %s; asking it again every %s, since its window can be reset before then", self.provider, limit.ResetsAt.UTC().Format(time.RFC3339), planRecheckInterval)
		default:
			log.Noticef("provider %q is out of allowance until %s", self.provider, limit.Until.UTC().Format(time.RFC3339))
		}
	}
	if !limit.ResetsAt.IsZero() && self.onPlanSpent != nil {
		self.onPlanSpent()
	}
	return limit
}

// lift ends the hold if nothing set it again since the call was admitted,
// and says whether there was a hold to end.
func (self *providerHold) lift(admittedSetCount uint64) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.setCount != admittedSetCount {
		return false
	}
	wasHeld := self.isHeld
	self.until, self.resetsAt, self.isHeld = time.Time{}, time.Time{}, false
	return wasHeld
}

// isSpentPlan says the hold is a plan's spent window that no answer has
// lifted, and when it is next worth asking.
func (self *providerHold) isSpentPlan() (bool, time.Time) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.isHeld && !self.resetsAt.IsZero(), self.until
}

// extend holds until the limit's time, if that is later than the hold
// already stands, and says whether it was.
func (self *providerHold) extend(limit *LimitError, err error) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if !limit.Until.After(self.until) {
		return false
	}
	self.until = limit.Until
	self.resetsAt = limit.ResetsAt
	self.isHeld = true
	self.setCount++
	self.isOutOfCredit = limit.IsOutOfCredit
	self.errorMessage = errorprefix.ForPerson(err)
	return true
}

// ProviderLimits is the providers and models held back as of now, by
// provider and then model, a provider's own hold first.
func (self *Registry) ProviderLimits(now time.Time) []ProviderLimit {
	if self == nil {
		return nil
	}
	var limits []ProviderLimit
	for name, entry := range self.providers {
		if limit, isHeld := entry.hold.limitAt(name, "", now); isHeld {
			limits = append(limits, limit)
		}
		limits = append(limits, entry.modelLimits(name, now)...)
	}
	sort.Slice(limits, func(left, right int) bool {
		if limits[left].Provider != limits[right].Provider {
			return limits[left].Provider < limits[right].Provider
		}
		return limits[left].Model < limits[right].Model
	})
	return limits
}

// modelLimits is the holds of the provider's models that stand at now.
func (self *providerEntry) modelLimits(provider string, now time.Time) []ProviderLimit {
	self.modelHoldsMutex.Lock()
	defer self.modelHoldsMutex.Unlock()
	var limits []ProviderLimit
	for model, hold := range self.modelHolds {
		if limit, isHeld := hold.limitAt(provider, model, now); isHeld {
			limits = append(limits, limit)
		}
	}
	return limits
}

// limitAt is the hold as a ProviderLimit, and whether it stands at now. A
// spent plan stands until its reset or an answer, not only until it is next
// asked: what checks first, before starting work the plan would refuse,
// must not take the moments between two questions for the plan being back.
func (self *providerHold) limitAt(provider string, model string, now time.Time) (ProviderLimit, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	isSpentPlan := self.isHeld && now.Before(self.resetsAt)
	if !now.Before(self.until) && !isSpentPlan {
		return ProviderLimit{}, false
	}
	return ProviderLimit{
		Provider:      provider,
		Model:         model,
		Until:         self.until,
		ResetsAt:      self.resetsAt,
		IsOutOfCredit: self.isOutOfCredit,
		ErrorMessage:  self.errorMessage,
	}, true
}

// limitedProvider is a chat provider that refuses calls itself while it is
// held back. Kind and ListModels pass straight through: asking what a
// provider offers is how an operator finds out it is back.
type limitedProvider struct {
	Provider
	guard *holdGuard
}

func (self *limitedProvider) Chat(ctx context.Context, request *ChatRequest) (*ChatResponse, error) {
	admission, err := self.guard.check()
	if err != nil {
		return nil, err
	}
	response, err := self.Provider.Chat(ctx, request)
	if err := self.guard.observe(admission, err); err != nil {
		return nil, err
	}
	return response, nil
}

func (self *limitedProvider) ChatStream(ctx context.Context, request *ChatRequest) (<-chan StreamEvent, error) {
	admission, err := self.guard.check()
	if err != nil {
		return nil, err
	}
	source, err := self.Provider.ChatStream(ctx, request)
	if err != nil {
		return nil, self.guard.observe(admission, err)
	}
	observed := func(event StreamEvent) StreamEvent {
		switch event.Kind {
		case StreamError:
			event.Err = self.guard.observe(admission, event.Err)
		case StreamDone:
			_ = self.guard.observe(admission, nil)
		}
		return event
	}
	events := make(chan StreamEvent, 16)
	go func() {
		defer deferutil.Recover()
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
	admission, err := self.guard.check()
	if err != nil {
		return nil, Usage{}, err
	}
	vectors, usage, err := self.Embedder.Embed(ctx, request)
	if err := self.guard.observe(admission, err); err != nil {
		return nil, usage, err
	}
	return vectors, usage, nil
}

type limitedTranscriber struct {
	Transcriber
	guard *holdGuard
}

func (self *limitedTranscriber) Transcribe(ctx context.Context, request *TranscriptionRequest) (*TranscriptionResponse, error) {
	admission, err := self.guard.check()
	if err != nil {
		return nil, err
	}
	response, err := self.Transcriber.Transcribe(ctx, request)
	if err := self.guard.observe(admission, err); err != nil {
		return nil, err
	}
	return response, nil
}

type limitedDecider struct {
	Decider
	guard *holdGuard
}

func (self *limitedDecider) Decide(ctx context.Context, state string, questions map[string]decide.Question) (decide.Answers, error) {
	admission, err := self.guard.check()
	if err != nil {
		return nil, err
	}
	answers, err := self.Decider.Decide(ctx, state, questions)
	if err := self.guard.observe(admission, err); err != nil {
		return nil, err
	}
	return answers, nil
}
