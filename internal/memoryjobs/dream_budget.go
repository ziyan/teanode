package memoryjobs

import (
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

// DreamBudget is what a night may spend.
//
// The allowance is what the daily limit has left when the night begins,
// whoever spent the rest of the day: the person's conversations and the
// earlier nights, which run as often as every six hours.
type DreamBudget struct {
	// Read and written from several batches at once when the reading
	// runs concurrently.
	mutex   sync.Mutex
	allowed int64
	spent   int64

	// reserved is what the calls in flight are assumed to cost until they
	// come back and say what they really cost.
	reserved int64

	// exhausted is a night that began with the day's tokens gone. Its own field because an allowance of zero has always meant
	// "nothing caps this", and today's earlier nights leaving nothing is
	// the opposite of that.
	exhausted bool

	// refused is a provider that will not answer anything, because the
	// account it bills cannot pay. Nothing the night does next changes
	// that, so it counts as having nothing left to spend.
	refused bool

	// limit is the provider's limit that made the night stop asking, when
	// it was one: an allowance that turns over at a time, as opposed to an
	// account that cannot pay. The night's job waits for that time.
	limit *llm.LimitError
}

// whyItStopped is what to write on the night's row when the allowance,
// rather than the model, is what ended the reading.
func (self *DreamBudget) whyItStopped() string {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.limit != nil {
		return dreamLimitWords(self.limit) + "; the reading stops here"
	}
	if self.refused {
		return "the provider would not bill this account; the reading stops here"
	}
	return "the night has spent what the day allows; the reading stops here"
}

// Refuse records that the provider will not answer again tonight.
func (self *DreamBudget) Refuse() {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if !self.refused {
		log.Warningf("the night stops: the provider will not bill this account")
	}
	self.refused = true
}

// RefuseForLimit records that the provider is out of allowance until the
// time the limit names: every call until then would be refused, so the night
// stops asking at once and its job comes back after it.
func (self *DreamBudget) RefuseForLimit(limit *llm.LimitError) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.limit == nil {
		log.Warningf("the night stops: %s", limit)
		self.limit = limit
	}
	self.refused = true
}

// dreamLimitWords says in a night's row why a provider's limit stopped it.
func dreamLimitWords(limit *llm.LimitError) string {
	until := limit.BackAt().UTC().Format(time.RFC3339)
	if limit.IsOutOfCredit {
		return "the provider was out of credit; it is asked again after " + until
	}
	return "the provider was out of allowance until " + until
}

// limitReached is the limit the night stopped on, or nil.
func (self *DreamBudget) limitReached() *llm.LimitError {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.limit
}

// dreamCallEstimate is what one call of a night is held against the
// allowance while it is in flight.
//
// It only has to be the right order of magnitude: the real cost replaces
// it the moment the call returns, and its job is to stop three batches
// reading at once from each being told the whole remainder is free. A
// batch of documents is the largest prompt a night sends and the answer
// is capped at four thousand tokens, so this is about one of those.
const dreamCallEstimate = 10000

// NewDreamBudget is what this night may spend: the person's daily tokens
// less what the day has already spent, in conversation and in earlier
// nights.
func NewDreamBudget(configuration *config.Configuration, agent *models.Agent, spentToday int64) *DreamBudget {
	daily := agent.DailyTokens
	if daily <= 0 {
		daily = configuration.Agent.Limits.DailyTokensPerAgent
	}
	if daily <= 0 {
		return &DreamBudget{allowed: 0} // no cap
	}
	allowed := daily - spentToday
	if allowed <= 0 {
		return &DreamBudget{exhausted: true}
	}
	return &DreamBudget{allowed: allowed}
}

// left says whether there is budget for another call, counting what the
// calls in flight have claimed.
// spentSoFar is what the night has spent, for a record written while the
// night is still going. Under the lock, because the batches settle their
// own calls from several goroutines.
func (self *DreamBudget) spentSoFar() int64 {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.spent
}

func (self *DreamBudget) Left() bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.room()
}

// room is left without the lock, for a caller that already holds it.
func (self *DreamBudget) room() bool {
	if self.exhausted || self.refused {
		return false
	}
	return self.allowed == 0 || self.spent+self.reserved < self.allowed
}

// Reserve claims the estimate for a call about to be made and says
// whether there was room for it. Asking and claiming happen under the one
// lock, which is the whole point of it.
func (self *DreamBudget) Reserve() bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if !self.room() {
		return false
	}
	self.reserved += dreamCallEstimate
	return true
}

// ReserveBeyondAllowance is Reserve for the one call that must run whatever
// the night has spent: the look for ideas, at most once a day (see
// dreamIdeas). Only a provider that will not bill the account stops it,
// because nothing the night does changes that. The estimate is still
// claimed and the cost still booked, so the calls after it see what it
// spent.
func (self *DreamBudget) ReserveBeyondAllowance() bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.refused {
		return false
	}
	self.reserved += dreamCallEstimate
	return true
}

// Settle gives back the estimate and books what the call really cost.
func (self *DreamBudget) Settle(usage llm.Usage) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.reserved = max(self.reserved-dreamCallEstimate, 0)
	self.spent += int64(usage.PromptTokens + usage.CompletionTokens)
}

// CountOne adds to one of the night's counts, under the budget's lock.
func (self *DreamBudget) CountOne(count *int) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	*count++
}
