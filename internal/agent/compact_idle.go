package agent

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// A conversation is compacted while it is quiet, not while somebody waits
// on it. A turn whose history passed the soft limit asks for it, and once no
// turn has run in the conversation for a while the older turns are read
// into a note; the next turn starts compacted. A sweep also looks for quiet
// conversations past the soft limit every few minutes, for the ones no turn
// asked about: a compaction that failed or was cut short by a restart, and
// a history grown by what was written into it without a turn, such as an
// alert. Only past the hard limit does
// a turn compact before its round, on the reply's path, because the
// request would otherwise not fit.
//
// The soft limit is a size rather than a share of the window: a round costs
// what it sends and the person waits for all of it, so a model that can
// read half a million tokens is no reason to send it that many each time.
const (
	// askSoftHistoryTokens is the history past which a quiet conversation
	// is compacted, when the window is large enough to hold more.
	askSoftHistoryTokens = 100000

	// askHardWindowFifths is the part of a known window, in fifths, the
	// history may fill before a turn compacts it before its round: the rest
	// is the prompt, the tools and the answer, and the estimate is rough.
	askHardWindowFifths = 4

	// idleCompactionAttempts is how many times a compaction waits for the
	// conversation to fall quiet before giving up until the next turn asks.
	idleCompactionAttempts = 8

	// idleCompactionTimeout bounds one compaction, the notes of every chunk
	// included, and is how long another instance leaves it to this one. A
	// part's note takes a minute or two on a large model, and a compaction
	// out of time keeps the parts it read, so the next one goes on.
	idleCompactionTimeout = 15 * time.Minute
)

// The sweep of quiet conversations: how often it looks, how long a
// conversation must have been quiet and how recently used to be looked at,
// and how many it compacts at a time.
const (
	quietCompactionEvery  = 10 * time.Minute
	quietCompactionQuiet  = 5 * time.Minute
	quietCompactionActive = 14 * 24 * time.Hour
	quietCompactionBatch  = 5

	// quietCompactionCandidates is how many the database offers a sweep:
	// more than it compacts, as its first cut also offers some that prove
	// to be under the soft limit once measured.
	quietCompactionCandidates = 20

	// quietCompactionBytesPerToken is the fewest bytes a token of history
	// is taken to hold when the database picks the conversations worth
	// loading. What agents read is about three bytes to an estimated token,
	// and Chinese or Japanese two, so in bytes no conversation past the soft
	// limit is missed, in any script; a count of characters missed Chinese
	// and Japanese until well past it.
	// Each one is measured properly once loaded.
	quietCompactionBytesPerToken = 2

	// quietCompactionWindowWait is how long a sweep waits for the providers
	// to say how large their models' windows are, all told; past it a window
	// counts as unknown, which gives the lowest soft limit.
	quietCompactionWindowWait = 30 * time.Second
)

// idleCompactionDelay is how long a conversation is quiet before it is
// compacted: past the moment a person reads the answer and writes again
// at once. A variable for the tests.
var idleCompactionDelay = 45 * time.Second

// softHistoryLimit is the history past which a conversation is compacted
// once it is quiet, for a model whose window is contextLength tokens, or
// zero when it is not known.
func softHistoryLimit(contextLength int) int {
	return min(askSoftHistoryTokens, historyLimit(contextLength))
}

// hardHistoryLimit is the history past which a turn compacts before its
// round, on the reply's path: four fifths of a known window, and
// askHistoryTokens when the window is not known, as before there was a
// soft limit.
func hardHistoryLimit(contextLength int) int {
	return max(askHistoryTokens, contextLength*askHardWindowFifths/5)
}

// isIdleCompactionDue says the turn that just ended left a history worth
// compacting while the conversation is quiet, in a chat as in any other
// conversation. A member's turn and a read-then-answer run carry history of
// their own making and are not compacted.
func (self *AskRun) isIdleCompactionDue() bool {
	settings := self.settings
	if settings.Conversation == nil || settings.Conversation.ID == "" || settings.isMemberTurn() || settings.ReadThenAnswer {
		return false
	}
	return self.lastHistoryTokens > softHistoryLimit(self.lastContextLength)
}

// compactWhenIdle compacts the conversation of a finished turn once no turn
// has run in it for idleCompactionDelay, when the turn asked for it.
func (self *Agent) compactWhenIdle(run *AskRun) {
	if self.settings.Database == nil || !run.isIdleCompactionDue() {
		return
	}
	conversationId := run.settings.Conversation.ID
	go func() {
		defer deferutil.Recover()
		for attempt := 0; attempt < idleCompactionAttempts; attempt++ {
			timer := time.NewTimer(idleCompactionDelay)
			select {
			case <-timer.C:
			case <-self.ctx.Done():
				timer.Stop()
				return
			}
			// A turn running now compacts what it needs itself; this one
			// waits for the quiet after it.
			if self.isTurnRunning(conversationId) {
				continue
			}
			self.waitGroup.Add(1)
			defer self.waitGroup.Done()
			if _, err := run.compactQuietly(); err != nil {
				log.Warningf("cannot compact the quiet conversation %q: %s", conversationId, err)
			}
			return
		}
	}()
}

// compactQuietly compacts the conversation of this finished turn as it now
// stands, saying nothing to anyone watching: nobody is waiting on it. One
// instance does it at a time, and a conversation another turn has brought
// back under the soft limit is left alone. It says whether it compacted.
func (self *AskRun) compactQuietly() (bool, error) {
	ctx, cancel := context.WithTimeout(self.agent.ctx, idleCompactionTimeout)
	defer cancel()
	isTaken := false
	var history []llm.ChatMessage
	if err := self.agent.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		conversation, err := tx.GetAgentConversation(self.settings.Conversation.ID)
		if err != nil || conversation == nil {
			return err
		}
		if isTaken, err = tx.TakeThrottle("compact:"+conversation.ID, 2*idleCompactionTimeout, time.Now()); err != nil || !isTaken {
			return err
		}
		// Where the last compaction left off, which a turn since may have
		// moved: the history is read from there.
		self.settings.Conversation.CompactedThrough = conversation.CompactedThrough
		history, err = self.loadHistory(tx)
		return err
	}); err != nil || !isTaken {
		return false, err
	}
	historyTokens := llm.EstimateTokens(renderHistory(history))
	if historyTokens <= softHistoryLimit(self.lastContextLength) {
		return false, nil
	}
	self.isQuietCompaction = true
	compactedBefore := self.settings.Conversation.CompactedThrough
	if _, err := self.compact(ctx, nil, "", "", history, askTailMessages); err != nil {
		return false, err
	}
	// A history that is mostly its last turn has nothing older to fold
	// into a note: no note is written, and it does not count as done.
	if self.settings.Conversation.CompactedThrough == compactedBefore {
		return false, nil
	}
	log.Infof("compacted the quiet conversation %q, about %d tokens of history", self.settings.Conversation.ID, historyTokens)
	return true, nil
}

// compactQuietConversationsInBackground runs compactQuietConversations beside
// the tick rather than in it, at most once every quietCompactionEvery: one
// compaction is several model calls of a minute each. A tick that finds the
// last sweep still going leaves it.
func (self *Agent) compactQuietConversationsInBackground(ctx context.Context, now time.Time) {
	if self.settings.Registry == nil || now.Sub(self.lastQuietCompaction) < quietCompactionEvery {
		return
	}
	if !self.compactingQuietly.CompareAndSwap(false, true) {
		return
	}
	self.lastQuietCompaction = now
	self.waitGroup.Add(1)
	go func() {
		defer deferutil.Recover()
		defer self.waitGroup.Done()
		defer self.compactingQuietly.Store(false)
		self.compactQuietConversations(ctx, now)
	}()
}

// compactQuietConversations compacts the conversations used lately, quiet
// for a while, whose history has passed the soft limit, so that the next
// turn in one starts from its note instead of carrying the whole history or
// compacting it while the person waits.
func (self *Agent) compactQuietConversations(ctx context.Context, now time.Time) {
	configuration := self.settings.Configuration()
	registry := self.settings.Registry
	activeSince, quietSince := now.Add(-quietCompactionActive), now.Add(-quietCompactionQuiet)
	// First the database alone, at the lowest soft limit any window gives:
	// a sweep with nothing near the line asks no model anything. Asking a
	// provider for its window can wait on the network, and a sweep that
	// waits holds up the agent's shutdown.
	var isAnyDue bool
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		isFree, err := takeSweep(tx, "compact-quiet", quietCompactionEvery, now)
		if err != nil || !isFree {
			return err
		}
		lowest, err := tx.ListAgentConversationsToCompact(activeSince, quietSince, softHistoryLimit(0)*quietCompactionBytesPerToken, 1)
		isAnyDue = len(lowest) > 0
		return err
	}); err != nil {
		log.Warningf("cannot list the quiet conversations to compact: %s", err)
		return
	}
	if !isAnyDue {
		return
	}
	// The windows come from the providers, under a time limit of their own.
	windowContext, cancel := context.WithTimeout(ctx, quietCompactionWindowWait)
	defer cancel()
	// The database's cut is the soft limit of the server's own model for a
	// turn; each conversation is then measured against its agent's.
	softLimit := softHistoryLimit(registry.ContextLength(windowContext, registry.Configuration().Models.ForWork(config.AgentWorkAsk)))
	var due []*models.AgentConversation
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		due, err = tx.ListAgentConversationsToCompact(activeSince, quietSince, softLimit*quietCompactionBytesPerToken, quietCompactionCandidates)
		return err
	}); err != nil {
		log.Warningf("cannot list the quiet conversations to compact: %s", err)
		return
	}
	compactedCount := 0
	for _, conversation := range due {
		if ctx.Err() != nil || compactedCount >= quietCompactionBatch {
			return
		}
		if self.isTurnRunning(conversation.ID) {
			continue
		}
		var found *models.Agent
		var owner *models.User
		if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
			if found, err = tx.GetAgent(conversation.AgentID); err != nil || found == nil {
				return err
			}
			owner, err = tx.GetUser(found.UserID)
			return err
		}); err != nil {
			log.Warningf("cannot read whose conversation %q is to compact it: %s", conversation.ID, err)
			continue
		}
		if found == nil || owner == nil || !found.Enabled {
			continue
		}
		run := &AskRun{agent: self, settings: &AskSettings{Agent: found, Owner: owner, Conversation: conversation}}
		run.lastContextLength = registry.ContextLength(windowContext, run.askModelName(configuration, registry, false))
		isCompacted, err := run.compactQuietly()
		if err != nil {
			log.Warningf("cannot compact the quiet conversation %q: %s", conversation.ID, err)
		}
		if isCompacted {
			compactedCount++
		}
	}
}
