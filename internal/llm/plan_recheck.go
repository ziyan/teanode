package llm

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/util/deferutil"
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
	defer deferutil.Recover()
	onProviderBack := self.providerBackListener()
	if onProviderBack != nil {
		log.Noticef("provider %q takes requests again", provider)
		onProviderBack(provider)
	}
}

func (self *Registry) providerBackListener() func(provider string) {
	self.backMutex.Lock()
	defer self.backMutex.Unlock()
	return self.onProviderBack
}

// recheckPlan asks a provider whose plan window is spent a one-word
// question each time its hold runs out, until one is answered. Without it
// nothing would ask: the work waiting on the plan waits for the time the
// plan named, and a person may not write in the meantime.
func (self *Registry) recheckPlan(entry *providerEntry, limited *limitedProvider) {
	name := entry.configuration.Name
	if !self.claimRecheck(name) {
		return
	}
	go func() {
		defer deferutil.Recover()
		for {
			if self.recheckPlanOnce(entry, limited) {
				continue
			}
			if self.releaseRecheck(entry, name) {
				return
			}
		}
	}()
}

// claimRecheck says whether the caller is to ask the provider; false when
// somebody already does.
func (self *Registry) claimRecheck(name string) bool {
	self.recheckingMutex.Lock()
	defer self.recheckingMutex.Unlock()
	if self.rechecking == nil {
		self.rechecking = map[string]bool{}
	}
	if self.rechecking[name] {
		return false
	}
	self.rechecking[name] = true
	return true
}

// releaseRecheck clears the flag under the same lock claimRecheck takes, and
// only if no refusal has set the hold again meanwhile: one that did found the
// flag still set and started no asker of its own.
func (self *Registry) releaseRecheck(entry *providerEntry, name string) bool {
	self.recheckingMutex.Lock()
	defer self.recheckingMutex.Unlock()
	if isSpent, _ := entry.hold.isSpentPlan(); isSpent {
		return false
	}
	delete(self.rechecking, name)
	return true
}

// recheckPlanOnce waits for the hold to run out and asks once, and says
// whether the plan is still spent.
func (self *Registry) recheckPlanOnce(entry *providerEntry, limited *limitedProvider) bool {
	defer deferutil.Recover()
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
