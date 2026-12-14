package agent

import (
	"time"

	"github.com/ziyan/teanode/internal/llm"
)

// ProviderLimits is the providers that refused for want of allowance and are
// held back until a time, as the registry remembers them; nothing when none
// is, or when there is no registry.
func (self *Agent) ProviderLimits() []llm.ProviderLimit {
	if self == nil || self.settings == nil || self.settings.Registry == nil {
		return nil
	}
	return self.settings.Registry.ProviderLimits(time.Now())
}

// isModelHeld says whether a model, written provider:model, is held back as
// of now: its provider is, or the model itself is rate limited. A sweep that
// only exists to queue work for that model asks first, so that an outage
// does not fill the queue with jobs that would each be refused without a
// request.
func (self *Agent) isModelHeld(modelName string) bool {
	return self.modelLimit(modelName) != nil
}

// modelLimit is the hold standing in the way of a model, written
// provider:model, as the error a call to it would get; nil when it takes
// requests.
func (self *Agent) modelLimit(modelName string) *llm.LimitError {
	for _, limit := range self.ProviderLimits() {
		if limit.HoldsModel(modelName) {
			return limit.LimitError()
		}
	}
	return nil
}
