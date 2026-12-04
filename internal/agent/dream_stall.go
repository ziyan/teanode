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
// A night's row says why its reading stopped, and nobody reads the rows: a
// run of nights each gave up after a few dozen documents while what was
// waiting grew tenfold, and nothing said so for over a week. One stopped
// night can be a provider's bad hour; two in a row are a fault, and the
// person hears of it the next morning. The card is replaced while the
// nights keep stopping, and resolved by the first night that reads again.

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
// night it runs after.
func (self *Agent) noteDreamStall(ctx context.Context, run *Run) {
	var dreams []*models.AgentDream
	var open *models.AgentFeedItem
	if err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) (err error) {
		if dreams, err = transaction.ListAgentDreams(run.Agent.ID, 10); err != nil {
			return err
		}
		open, err = transaction.GetOpenAgentFeedItemByCoalesceKey(run.Agent.ID, dreamStallCoalesceKey)
		return err
	}); err != nil {
		log.Warningf("cannot check whether agent %q's dreams have stopped reading: %s", run.Agent.ID, err)
		return
	}
	var stalled []*models.AgentDream
	isReadingAgain := false
	for _, dream := range dreams {
		if dream.FinishedAt == nil {
			continue
		}
		if !isStalledDream(dream) {
			isReadingAgain = len(stalled) == 0 && dream.Digested > 0
			break
		}
		stalled = append(stalled, dream)
	}
	if len(stalled) < dreamStallNights {
		if open != nil && isReadingAgain {
			if err := run.Database().TransactionContext(ctx, func(transaction db.Transaction) error {
				_, err := transaction.ResolveAgentFeedItem(open.ID, &models.FeedResolution{ResolutionNote: "The last night read again.", ResolvedByKind: models.FeedResolverAgent}, time.Now())
				return err
			}); err != nil {
				log.Warningf("cannot resolve the card saying agent %q's dreams stopped reading: %s", run.Agent.ID, err)
			}
		}
		return
	}
	read := 0
	for _, dream := range stalled {
		read += dream.Digested
	}
	latest := stalled[0]
	card := &models.AgentFeedItem{
		FeedItemKind: models.FeedItemAlert, FeedSourceKind: models.FeedSourceAgent, FeedUrgency: models.FeedUrgencyToday,
		PictureSymbol: "exclamationmark.triangle",
		Title:         "Dreams have stopped reading",
		Body: fmt.Sprintf("The last %d nights read %d documents between them, and %d are waiting. The last one stopped because %s.",
			len(stalled), read, latest.Backlog-latest.Digested, strings.TrimSuffix(latest.LastError, "; the reading stops here")),
		CoalesceKey: dreamStallCoalesceKey,
	}
	if _, _, err := self.PostFeedItem(ctx, &FeedPost{AgentID: run.Agent.ID, Item: card}); err != nil {
		log.Warningf("cannot tell agent %q's feed that its dreams stopped reading: %s", run.Agent.ID, err)
	}
}
