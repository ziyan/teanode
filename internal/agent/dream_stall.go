package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// Dreams that stop reading say so in the feed.
//
// A night's row says why its reading stopped, and nobody reads the rows, so a
// reading that keeps stopping early can go unnoticed while the documents
// waiting pile up. One stopped night can be a provider's bad hour; two in a
// row are a fault, and the person hears of it the next morning. The card is
// replaced while the nights keep stopping, and resolved by the first night
// that reads again or finds nothing waiting.

const (
	dreamStallCoalesceKey = "dreams-stalled"
	// dreamStallNights is how many finished nights in a row must have
	// stopped reading before the feed is told.
	dreamStallNights = 2
)

// isStalledDream says a finished night's reading stopped on a fault, with
// documents still waiting: the model went quiet, the allowance ran out, or
// the provider refused. A night the server restarted under, or one that
// simply ran out of time, is not one.
func isStalledDream(dream *models.AgentDream) bool {
	return dream.FinishedAt != nil && strings.HasSuffix(dream.LastError, "the reading stops here") && dream.Backlog-dream.Digested > 0
}

// noteDreamStall tells the feed when the last nights stopped reading, and
// resolves what it said once a night reads again. It never fails the
// night it runs after. The number waiting is the queue as it stands,
// counted the way the reading counts it, not what the night's row recorded.
func (self *Agent) noteDreamStall(ctx context.Context, run *Run) {
	var dreams []*models.AgentDream
	var open *models.AgentFeedItem
	var counts *db.AgentReadingCounts
	if err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) (err error) {
		if dreams, err = transaction.ListAgentDreams(run.Agent.ID, 10); err != nil {
			return err
		}
		if open, err = transaction.GetOpenAgentFeedItemByCoalesceKey(run.Agent.ID, dreamStallCoalesceKey); err != nil {
			return err
		}
		counts, err = transaction.CountAgentDocumentsReading(run.Agent.ID, chatNamesOf(run.Owner))
		return err
	}); err != nil {
		log.Warningf("cannot check whether agent %q's dreams have stopped reading: %s", run.Agent.ID, err)
		return
	}
	// What is waiting now decides first: with nothing waiting there is
	// nothing to be stalled on, whatever the nights before said.
	if counts.Waiting == 0 {
		if open != nil && !open.IsResolved() {
			self.resolveDreamStall(ctx, run, open)
		}
		return
	}
	var stalled []*models.AgentDream
	var latest *models.AgentDream
	for _, dream := range dreams {
		if dream.FinishedAt == nil {
			continue
		}
		if latest == nil {
			latest = dream
		}
		if !isStalledDream(dream) {
			break
		}
		stalled = append(stalled, dream)
	}
	if latest == nil {
		return
	}
	if len(stalled) < dreamStallNights {
		isLatestStalled := len(stalled) > 0
		if open != nil && !open.IsResolved() && !isLatestStalled && latest.Digested > 0 {
			self.resolveDreamStall(ctx, run, open)
		}
		return
	}
	read := 0
	for _, dream := range stalled {
		read += dream.Digested
	}
	card := &models.AgentFeedItem{
		FeedItemKind: models.FeedItemAlert, FeedSourceKind: models.FeedSourceAgent, FeedUrgency: models.FeedUrgencyToday,
		PictureSymbol: "exclamationmark.triangle",
		Title:         "Dreams have stopped reading",
		Body: fmt.Sprintf("The last %d nights read %d documents between them, and %d are waiting. The last one stopped because %s.",
			len(stalled), read, counts.Waiting, strings.TrimSuffix(stalled[0].LastError, "; the reading stops here")),
		CoalesceKey: dreamStallCoalesceKey,
	}
	if _, _, err := self.PostFeedItem(ctx, &FeedPost{AgentID: run.Agent.ID, Item: card}); err != nil {
		log.Warningf("cannot tell agent %q's feed that its dreams stopped reading: %s", run.Agent.ID, err)
	}
}

// resolveDreamStall marks the card resolved the way every other resolution
// is, and tells the open feeds.
func (self *Agent) resolveDreamStall(ctx context.Context, run *Run, open *models.AgentFeedItem) {
	if err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) error {
		resolved, err := ResolveFeedItem(transaction, &FeedResolver{Kind: models.FeedResolverAgent}, open, "The last night read again.", time.Now())
		if err != nil {
			return err
		}
		if resolved == nil {
			return nil
		}
		return self.announceFeedChange(transaction, resolved, models.FeedChangeResolved)
	}); err != nil {
		log.Warningf("cannot resolve the card saying agent %q's dreams stopped reading: %s", run.Agent.ID, err)
	}
}
