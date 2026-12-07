package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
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

	// Until is when the provider is expected to take requests again. For an
	// account out of credit, which says no such time, it is when it is next
	// worth asking.
	Until time.Time

	// IsOutOfCredit says the account cannot pay, as opposed to an allowance
	// that turns over by itself.
	IsOutOfCredit bool

	// Err is what the provider answered, kept so that errors.As still finds
	// the APIError under it.
	Err error
}

func (self *LimitError) Error() string {
	if self.IsOutOfCredit {
		return fmt.Sprintf("llm: provider %q is out of credit; asking again after %s: %s", self.Provider, self.Until.UTC().Format(time.RFC3339), self.Err)
	}
	return fmt.Sprintf("llm: provider %q is out of allowance until %s: %s", self.Provider, self.Until.UTC().Format(time.RFC3339), self.Err)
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

// ProviderLimit is a provider the registry holds back, as the settings pages
// show it.
type ProviderLimit struct {
	Provider      string
	Until         time.Time
	IsOutOfCredit bool

	// ErrorMessage is what the provider last said when it refused.
	ErrorMessage string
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
