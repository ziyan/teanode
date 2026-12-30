package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// A provider that is out of allowance refuses every request until a time it
// usually says: a plan's window turns over, a rate limit clears, or somebody
// pays the bill. Until then a request is a wasted call and, for work on the
// queue, a failure that counts toward giving the work up. So the registry
// remembers, per provider, until when it was refused, refuses calls itself
// until then, and says so with a LimitError that the queue reads as "come
// back at this time" rather than as the work going wrong.

// LimitError is a provider refusing for want of allowance, with the time it
// is expected to take requests again.
type LimitError struct {
	// Provider is the name of the provider in the configuration.
	Provider string

	// Model is the one model of the provider that is held back, for a plain
	// rate limit; empty when the whole provider is.
	Model string

	// Until is when the provider is expected to take requests again. For an
	// account out of credit, which says no such time, it is when it is next
	// worth asking.
	Until time.Time

	// ResetsAt is when a plan said its allowance comes back, for a plan
	// whose window is spent; zero otherwise. It is later than Until: the
	// plan's owner can reset the window early, so the plan is asked again
	// at Until rather than waited for.
	ResetsAt time.Time

	// IsOutOfCredit says the account cannot pay, as opposed to an allowance
	// that turns over by itself.
	IsOutOfCredit bool

	// Err is what the provider answered, kept so that errors.As still finds
	// the APIError under it.
	Err error
}

func (self *LimitError) Error() string {
	message := fmt.Sprintf("%s", self.Err) // error-text-audit: preserves nil error formatting
	if self.Err != nil {
		message = errorprefix.ForPerson(self.Err)
	}
	if self.IsOutOfCredit {
		return fmt.Sprintf("llm: provider %q is out of credit; asking again after %s: %s", self.Provider, self.Until.UTC().Format(time.RFC3339), message)
	}
	if self.Model != "" {
		return fmt.Sprintf("llm: model %q of provider %q is rate limited until %s: %s", self.Model, self.Provider, self.Until.UTC().Format(time.RFC3339), message)
	}
	if self.ResetsAt.After(self.Until) {
		return fmt.Sprintf("llm: %s %s, asking again after %s: %s", OutOfAllowanceWords(self.Provider), self.ResetsAt.UTC().Format(time.RFC3339), self.Until.UTC().Format(time.RFC3339), message)
	}
	return fmt.Sprintf("llm: %s %s: %s", OutOfAllowanceWords(self.Provider), self.Until.UTC().Format(time.RFC3339), message)
}

// OutOfAllowanceWords is how a LimitError names a provider held back for
// want of allowance, up to the time: what a job that waits on it keeps in
// its error, and so how the jobs waiting on a provider are found when it is
// back. The empty provider is any provider.
func OutOfAllowanceWords(provider string) string {
	if provider == "" {
		return "is out of allowance until"
	}
	return fmt.Sprintf("provider %q is out of allowance until", provider)
}

// BackAt is when the provider is expected to take requests again: the reset
// a spent plan named, and otherwise Until.
func (self *LimitError) BackAt() time.Time {
	if self.ResetsAt.After(self.Until) {
		return self.ResetsAt
	}
	return self.Until
}

func (self *LimitError) Unwrap() error {
	return self.Err
}

// LimitOf is the LimitError in an error's chain, if there is one.
func LimitOf(err error) (*LimitError, bool) {
	var limit *LimitError
	if errors.As(err, &limit) {
		return limit, true
	}
	return nil, false
}

// ProviderLimit is a provider, or one model of it, that the registry holds
// back.
type ProviderLimit struct {
	Provider string

	// Model is the one model held back for a plain rate limit; empty when
	// the whole provider is.
	Model string

	Until         time.Time
	ResetsAt      time.Time
	IsOutOfCredit bool

	// ErrorMessage is what the provider last said when it refused.
	ErrorMessage string
}

// HoldsModel says whether the hold stands in the way of a model written
// provider:model: every model of the provider for the provider's own hold,
// that model alone for a rate limit on it.
func (self ProviderLimit) HoldsModel(providerModelName string) bool {
	providerName, model, _ := strings.Cut(providerModelName, ":")
	return providerName == self.Provider && (self.Model == "" || self.Model == model)
}

// LimitError is the hold as the error a call refused by it gets.
func (self ProviderLimit) LimitError() *LimitError {
	return &LimitError{Provider: self.Provider, Model: self.Model, Until: self.Until, ResetsAt: self.ResetsAt, IsOutOfCredit: self.IsOutOfCredit, Err: errors.New(self.ErrorMessage)}
}

// streamErrorCode is the code of an error event, which providers write as a
// string or as a number.
type streamErrorCode string

func (self *streamErrorCode) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*self = streamErrorCode(text)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(data, &number); err == nil {
		*self = streamErrorCode(number.String())
	}
	// Anything else is a code this package does not read, not a stream
	// that cannot be read.
	return nil
}

// streamLimitError is the APIError for an error event inside a stream that
// opened, when the event is a provider refusing for want of allowance, and
// nil when it is anything else. A stream that opened has already answered
// 200, so the event's own type and code are all there is to tell it by, and
// they are kept so that the registry classifies it as it does an HTTP 429.
//
// resetsAt is a Unix time and resetsInSeconds a delay, either of which is
// zero when the event does not say.
func streamLimitError(message string, errorType string, errorCode streamErrorCode, resetsAt int64, resetsInSeconds int64) *APIError {
	code := string(errorCode)
	isLimit := false
	for _, name := range []string{errorType, code} {
		switch name {
		case usageLimitReached, "rate_limit_exceeded", "insufficient_quota", strconv.Itoa(http.StatusTooManyRequests):
			isLimit = true
		}
	}
	if !isLimit {
		return nil
	}
	// IsOutOfCreditError reads words, so the code is put where it can.
	if code != "" && !strings.Contains(message, code) {
		message += " (" + code + ")"
	}
	apiError := &APIError{Status: http.StatusTooManyRequests, Message: message, Type: errorType}
	if resetsAt > 0 {
		apiError.ResetsAt = time.Unix(resetsAt, 0)
	} else if resetsInSeconds > 0 {
		apiError.RetryAfter = time.Duration(resetsInSeconds) * time.Second
	}
	return apiError
}
