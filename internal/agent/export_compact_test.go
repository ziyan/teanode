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
