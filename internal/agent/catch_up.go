package agent

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// Catching up after an outage. A provider that refuses for want of allowance
// makes the work that needs it wait (see LimitError), but some work is never
// queued by anything that remembers it: a message that arrived while the
// queue lost its job, a photo whose vector could not be made when it was
// described. This sweep looks for that work and queues it, whatever its age,
// because a person who was without the agent for a week wants the week done
// and not only the last few days of it.

const (
	// catchUpEvery is how often the sweep looks.
	catchUpEvery = 10 * time.Minute

	// catchUpPhotoBatch is the most photos of one person given a vector in
	// one look. Each is one call to the embedding model.
	catchUpPhotoBatch = 50
)

// queueCatchUp is the sweep: triage and embedding for the mail of granted
// mailboxes that has neither, and vectors for described photos that have
// none. A kind of work whose model is held back is left for the next look,
// so that an outage queues nothing that would only be refused.
func (self *Agent) queueCatchUp(ctx context.Context, now time.Time) {
	if now.Sub(self.lastCatchUpSweep) < catchUpEvery {
		return
	}
	self.lastCatchUpSweep = now
	configuration := self.settings.Configuration()
	isTriageHeld := self.isModelHeld(configuration.Agent.Models.ForWork(config.AgentWorkTriage))
	isEmbeddingHeld := self.isModelHeld(configuration.Agent.Models.Embedding)
	if isTriageHeld && isEmbeddingHeld {
		return
	}
	var agents []*models.Agent
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		// Once for the whole server, not once for each instance, so that
		// two instances do not queue the same batch twice. Taken after the
		// hold is checked: a look that queued nothing is not a look.
		isFree, err := takeSweep(tx, "catch-up", catchUpEvery, now)
		if err != nil || !isFree {
			self.lastCatchUpSweep = now.Add(-catchUpEvery + sweepRetry)
			return err
		}
		agents, err = tx.ListAgents(nil)
		return err
	}); err != nil {
		log.Warningf("cannot list the agents to catch up: %s", err)
		return
	}
	var photoAgents []*models.Agent
	for _, agent := range agents {
		if ctx.Err() != nil {
			return
		}
		if !agent.Active() || agent.UserID == "" {
			continue
		}
		if err := self.queueMailCatchUp(ctx, configuration, agent, isTriageHeld, isEmbeddingHeld); err != nil {
			log.Warningf("cannot queue the mail agent %q missed: %s", agent.ID, err)
		}
		photoAgents = append(photoAgents, agent)
	}
	if !isEmbeddingHeld {
		self.fillPhotoVectorsInBackground(ctx, photoAgents)
	}
}

// fillPhotoVectorsInBackground runs fillPhotoVectors beside the tick rather
// than in it, as describeInBackground does: it makes up to catchUpPhotoBatch
// calls to the embedding model for each person, one after the other, and a
// slow model would otherwise keep the worker from claiming jobs for minutes.
// One run at a time; a sweep that finds the last still going leaves its
// photos for the next sweep, which lists them again.
func (self *Agent) fillPhotoVectorsInBackground(ctx context.Context, agents []*models.Agent) {
	if len(agents) == 0 || !self.fillingPhotoVectors.CompareAndSwap(false, true) {
		return
	}
	self.waitGroup.Add(1)
	go func() {
		defer deferutil.Recover()
		defer self.waitGroup.Done()
		defer self.fillingPhotoVectors.Store(false)
		for _, agent := range agents {
			if ctx.Err() != nil {
				return
			}
			self.fillPhotoVectors(ctx, agent)
		}
	}()
}

// queueMailCatchUp queues triage and embedding for what the agent's mailboxes
// hold that has neither, newest first, a batch at a time: the sweep comes
// back for the next batch once these are done.
func (self *Agent) queueMailCatchUp(ctx context.Context, configuration *config.Configuration, agent *models.Agent, isTriageHeld, isEmbeddingHeld bool) error {
	var selection *llm.EmbeddingSelection
	if !isEmbeddingHeld && self.settings.Registry.HasEmbedding() && FeatureAllowed(configuration, "search") {
		var err error
		if selection, err = self.settings.Registry.Embedding(); err != nil {
			return err
		}
	}
	return self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		mailboxes, err := tx.ListMailboxes(agent.UserID)
		if err != nil {
			return err
		}
		for _, mailbox := range mailboxes {
			source := mailbox.Agent
			if source == nil || !source.Granted {
				continue
			}
			if !isTriageHeld && source.Triage != nil && source.Triage.Enabled && FeatureAllowed(configuration, "triage") {
				if err := self.queueTriageCatchUp(tx, agent, mailbox); err != nil {
					return err
				}
			}
			if selection != nil && source.Search {
				if err := self.queueEmbeddingCatchUp(tx, agent, mailbox, selection.Name); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// queueEmbeddingCatchUp queues vectors for the mailbox's mail that has none,
// with the same respect for what the person chose about old mail as triage
// has: unless the mailbox's backfill is "all", only mail added since the
// mailbox first had a vector. Without that boundary the first look would
// embed a whole archive, and a change of embedding model would embed it
// again, which nobody asked for and which costs money.
//
// The boundary is the mailbox's first vector, of any model, and not its first
// insight as for triage: a mailbox that searches by meaning but does not
// triage has no insight. The grant's backfill job embeds what was already
// there, so the first vector is written within minutes of the grant. A
// mailbox with no vector yet is left alone; what arrives has its embedding
// queued on delivery, and waits for the provider there.
func (self *Agent) queueEmbeddingCatchUp(tx db.Transaction, agent *models.Agent, mailbox *models.Mailbox, modelName string) error {
	var addedSince time.Time
	if mailbox.Agent.Triage == nil || mailbox.Agent.Triage.Backfill != "all" {
		firstAt, hasEmbedding, err := tx.GetFirstMailEmbeddingAt(mailbox.ID)
		if err != nil || !hasEmbedding {
			return err
		}
		addedSince = firstAt
	}
	ids, err := tx.ListMailToEmbedAgain(mailbox.ID, agent.ID, modelName, addedSince, backfillBatch)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := self.Enqueue(tx, models.AgentJobEmbed, agent.ID, mailbox.ID, id); err != nil {
			return err
		}
	}
	return nil
}

// queueTriageCatchUp queues triage for the mailbox's mail with no insight,
// respecting what the person chose for the mail that was already there when
// the mailbox was granted: "all" reaches back to the first message, anything
// else only to mail that came after the grant.
//
// The grant is not recorded anywhere, so its time is taken to be when the
// mailbox's first insight was written: the backfill that follows a grant, or
// the first message after it, is sorted within minutes. A mailbox that has no
// insight yet is left alone; what arrives after the grant has its triage
// queued on delivery, and waits for the provider there.
//
// A message whose triage already ended, whether it was done, given up on or
// cancelled, is not offered again (ListMailToTriageAgain): triage that ends
// without an insight (the mailbox was revoked meanwhile) would otherwise be
// queued by every look, forever.
func (self *Agent) queueTriageCatchUp(tx db.Transaction, agent *models.Agent, mailbox *models.Mailbox) error {
	var addedSince time.Time
	if mailbox.Agent.Triage.Backfill != "all" {
		firstAt, hasInsight, err := tx.GetFirstMailInsightAt(mailbox.ID)
		if err != nil || !hasInsight {
			return err
		}
		addedSince = firstAt
	}
	ids, err := tx.ListMailToTriageAgain(mailbox.ID, agent.ID, addedSince, backfillBatch)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := self.Enqueue(tx, models.AgentJobTriage, agent.ID, mailbox.ID, id); err != nil {
			return err
		}
	}
	return nil
}

// fillPhotoVectors gives the described photos of the agent's person that have
// no vector their vector. A photo described while the embedding model was
// refusing keeps its description (see runDescribePhoto) and is found by its
// words; this makes it findable by meaning too.
func (self *Agent) fillPhotoVectors(ctx context.Context, agent *models.Agent) {
	embedder, model, modelName, dimensions, ok := self.embedderFor()
	if !ok {
		return
	}
	var photos []*models.Photo
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		photos, err = tx.ListDescribedPhotosWithoutVector(agent.UserID, modelName, catchUpPhotoBatch)
		return err
	}); err != nil {
		log.Warningf("cannot list the photos of agent %q that have no vector: %s", agent.ID, err)
		return
	}
	for _, photo := range photos {
		if ctx.Err() != nil {
			return
		}
		text := photoMeaningText(photo)
		// Embedded before the transaction that keeps it: embedding is a call
		// to another service.
		vectors, usage, err := embedder.Embed(ctx, llm.EmbedRequest{Model: model, Inputs: []string{text}, Dimensions: dimensions})
		RecordUsage(self.settings.Database, agent.ID, "", modelName, string(models.AgentJobDescribePhoto), usage)
		if _, isLimit := llm.LimitOf(err); isLimit {
			return // the rest wait for the reset
		}
		if err != nil || len(vectors) == 0 || len(vectors[0]) == 0 {
			log.Warningf("cannot give photo %q a vector yet: %v", photo.ID, err)
			continue
		}
		if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
			// Described again while the model read the old words: the vector
			// would be of words the photo no longer has.
			current, err := tx.LockPhoto(agent.UserID, photo.ID)
			if err != nil {
				return err
			}
			if photoMeaningText(current) != text {
				return nil
			}
			return tx.PutPhotoVector(agent.UserID, photo.ID, modelName, vectors[0])
		}); err != nil && !errors.Is(err, db.ErrNotFound) {
			log.Warningf("cannot keep the vector of photo %q: %s", photo.ID, err)
		}
	}
}

// photoMeaningText is the words a photo's vector is made from, as the job
// that describes it makes them: the description, the words read in the
// picture and the place.
func photoMeaningText(photo *models.Photo) string {
	return cutRunes(strings.TrimSpace(strings.Join([]string{photo.PhotoDescription, photo.DescriptionVisibleText, photo.PlaceName}, "\n")), graphEmbedCharacters)
}
