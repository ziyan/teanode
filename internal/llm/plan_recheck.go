package llm

import (
	"context"
	"time"
)

// planRecheckTimeout bounds one question to a spent plan.
const planRecheckTimeout = 2 * time.Minute

// OnProviderBack sets who is told when a success lifts a hold on a
// provider, so that the work waiting on it can run without waiting for the
// time the provider named.
func (self *Registry) OnProviderBack(onProviderBack func(provider string)) {
	self.backMutex.Lock()
	defer self.backMutex.Unlock()
	self.onProviderBack = onProviderBack
}

func (self *Registry) providerBack(provider string) {
	self.backMutex.Lock()
	onProviderBack := self.onProviderBack
	self.backMutex.Unlock()
	if onProviderBack != nil {
		log.Noticef("provider %q takes requests again", provider)
		onProviderBack(provider)
	}
}

// recheckPlan asks a provider whose plan window is spent a one-word
// question each time its hold runs out, until one is answered. Without it
// nothing would ask: the work waiting on the plan waits for the time the
// plan named, and a person may not write in the meantime.
func (self *Registry) recheckPlan(entry *providerEntry, limited *limitedProvider) {
	name := entry.configuration.Name
	self.recheckingMutex.Lock()
	if self.rechecking == nil {
		self.rechecking = map[string]bool{}
	}
	if self.rechecking[name] {
		self.recheckingMutex.Unlock()
		return
	}
	self.rechecking[name] = true
	self.recheckingMutex.Unlock()
	go func() {
		for {
			if self.recheckPlanOnce(entry, limited) {
				continue
			}
			// The flag is cleared under the same lock recheckPlan takes, and
			// only if no refusal has set the hold again meanwhile: one that
			// did found the flag still set and started no asker of its own.
			self.recheckingMutex.Lock()
			if isSpent, _ := entry.hold.isSpentPlan(); isSpent {
				self.recheckingMutex.Unlock()
				continue
			}
			delete(self.rechecking, name)
			self.recheckingMutex.Unlock()
			return
		}
	}()
}

// recheckPlanOnce waits for the hold to run out and asks once, and says
// whether the plan is still spent.
func (self *Registry) recheckPlanOnce(entry *providerEntry, limited *limitedProvider) bool {
	isSpent, until := entry.hold.isSpentPlan()
	if !isSpent {
		return false
	}
	self.sleep(until.Sub(self.clock()))
	if isSpent, _ = entry.hold.isSpentPlan(); !isSpent {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), planRecheckTimeout)
	defer cancel()
	_, err := limited.Chat(ctx, &ChatRequest{
		Model:    limited.guard.model,
		Messages: []ChatMessage{{Role: RoleUser, Content: "Answer with the word OK."}},
	})
	if err != nil {
		if _, isLimit := LimitOf(err); !isLimit {
			// The hold has run out and nothing set it again: without a
			// pause this would ask again at once, for as long as the
			// failure lasts.
			log.Infof("could not ask provider %q whether its plan is back: %s", entry.configuration.Name, err)
			self.sleep(planRecheckInterval)
		}
	}
	isSpent, _ = entry.hold.isSpentPlan()
	return isSpent
}

// sleep waits, by the test's clock where it set one.
func (self *Registry) sleep(duration time.Duration) {
	if duration <= 0 {
		return
	}
	if self.wait != nil {
		self.wait(duration)
		return
	}
	time.Sleep(duration)
}
