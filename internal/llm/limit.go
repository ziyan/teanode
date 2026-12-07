package llm

import (
	"errors"
	"fmt"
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
