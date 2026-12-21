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
		defer func() {
			self.recheckingMutex.Lock()
			delete(self.rechecking, name)
			self.recheckingMutex.Unlock()
		}()
		for self.recheckPlanOnce(entry, limited) {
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
	wait := until.Sub(self.clock())
	if wait < time.Second {
		// A question that failed for some other reason is not asked again
		// at once, with the hold already run out.
		wait = planRecheckInterval
	}
	if self.wait != nil {
		self.wait(wait)
	} else {
		time.Sleep(wait)
	}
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
			log.Infof("could not ask provider %q whether its plan is back: %s", entry.configuration.Name, err)
		}
	}
	isSpent, _ = entry.hold.isSpentPlan()
	return isSpent
}
