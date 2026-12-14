package agent

import (
	"context"
	"time"
)

// CompactQuietConversations is one sweep of the quiet conversations past
// the soft limit, waited for.
func (self *Agent) CompactQuietConversations(ctx context.Context, now time.Time) {
	self.compactQuietConversations(ctx, now)
}

// PauseQuietCompaction keeps the sweep of quiet conversations from running
// on a tick, for a test about other work whose conversation the sweep would
// otherwise compact beside it: a sweep is taken to be running already.
func (self *Agent) PauseQuietCompaction() {
	self.compactingQuietly.Store(true)
}
