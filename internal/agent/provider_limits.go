package agent

import (
	"time"

	"github.com/ziyan/teanode/internal/config"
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

// isModelHeld says whether the provider behind a model, written
// provider:model, is held back as of now. A sweep that only exists to queue
// work for that model asks first, so that an outage does not fill the queue
// with jobs that would each be refused without a request.
func (self *Agent) isModelHeld(modelName string) bool {
	providerName, _ := config.SplitModelName(modelName)
	if providerName == "" {
		return false
	}
	for _, limit := range self.ProviderLimits() {
		if limit.Provider == providerName {
			return true
		}
	}
	return false
}
