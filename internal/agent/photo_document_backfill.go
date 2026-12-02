package agent

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// The one-time pass over the library: a photo described before photos were
// kept as documents never said whether it is a whiteboard, notes or a paper
// document. Once for each person, the photos described already whose words
// read or description suggest one are described again from their picture,
// which classifies them, and a document is then transcribed and kept as any
// new one is.
//
// Nothing is classified here and no model chooses: a photo is a candidate by
// the length of the words read in it or the words of its description (see
// db.ListPhotosToReadAgainAsDocuments), a net that is allowed to catch too
// much, since the description that follows looks at the picture.
//
// That the pass began for a person is a column on the account
// (photo_documents_backfilled_at), claimed by a single conditional update, so
// a restart or a second instance cannot begin it twice. Only photos described
// before the claim are candidates, so what the pass has described again is
// not a candidate again. It queues the descriptions in batches, beside the
// new photos and under the same limit of waiting descriptions, over as many
// sweeps as it takes; where it has got to is kept in memory, so that a photo
// the model cannot describe is not asked for again by every sweep.

// photoDocumentBackfillProgress is where the pass has got to for one person
// in this process.
type photoDocumentBackfillProgress struct {
	// afterPhotoId is the last photo queued, which the next batch continues
	// after.
	afterPhotoId string

	// isFinished says the last look found no candidate left.
	isFinished bool
}

// queuePhotoDocumentBackfills queues the next batch of the pass for each
// person whose switch for reading photos is on and who has candidates left.
func (self *Agent) queuePhotoDocumentBackfills(ctx context.Context, now time.Time) {
	if now.Sub(self.lastPhotoDocumentBackfill) < photoReadingEvery || self.PhotoDescriptionUnavailableMessage(self.settings.Configuration()) != "" {
		return
	}
	self.lastPhotoDocumentBackfill = now
	var agents []*models.Agent
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		agents, err = tx.ListAgents(nil)
		return err
	}); err != nil {
		log.Warningf("cannot list the agents to read photos as documents for: %s", err)
		return
	}
	if self.photoDocumentBackfills == nil {
		self.photoDocumentBackfills = map[string]*photoDocumentBackfillProgress{}
	}
	for _, agent := range agents {
		if ctx.Err() != nil {
			return
		}
		if !agent.Active() || agent.UserID == "" {
			continue
		}
		progress := self.photoDocumentBackfills[agent.UserID]
		if progress == nil {
			progress = &photoDocumentBackfillProgress{}
			self.photoDocumentBackfills[agent.UserID] = progress
		}
		if progress.isFinished {
			continue
		}
		if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
			queuedCount, err := self.queuePhotoDocumentBackfill(tx, agent, progress, now)
			if err == nil && queuedCount > 0 {
				log.Infof("queued %d photos of agent %q to be read again as documents", queuedCount, agent.ID)
			}
			return err
		}); err != nil {
			log.Warningf("cannot queue the photos of agent %q to be read again as documents: %s", agent.ID, err)
		}
	}
}

// queuePhotoDocumentBackfill queues the next batch of candidates of one
// person, claiming the pass for them first when it has not begun, and
// answers how many it queued. It queues nothing while their switch for
// reading photos is off, and leaves the pass unclaimed then.
func (self *Agent) queuePhotoDocumentBackfill(tx db.Transaction, agent *models.Agent, progress *photoDocumentBackfillProgress, now time.Time) (int, error) {
	isEnabled, err := tx.IsPhotoReadingEnabled(agent.UserID)
	if err != nil || !isEnabled {
		return 0, err
	}
	waitingCount, err := tx.CountAgentJobs(&db.AgentJobFilter{
		AgentID: agent.ID, Kinds: []models.AgentJobKind{models.AgentJobDescribePhoto},
		Statuses: []models.AgentJobStatus{models.AgentJobQueued, models.AgentJobRunning},
	})
	if err != nil || waitingCount >= photoReadingWaitingMost {
		return 0, err
	}
	claimedAt, err := tx.GetPhotoDocumentsBackfilledAt(agent.UserID)
	if err != nil {
		return 0, err
	}
	if claimedAt == nil {
		claimed, err := tx.ClaimPhotoDocumentsBackfill(agent.UserID, now)
		if err != nil {
			return 0, err
		}
		if !claimed {
			// Another instance began it a moment ago, and queues the batch.
			return 0, nil
		}
		claimedAt = &now
	}
	photos, err := tx.ListPhotosToReadAgainAsDocuments(agent.UserID, *claimedAt, progress.afterPhotoId, min(photoReadingBatch, photoReadingWaitingMost-int(waitingCount)))
	if err != nil {
		return 0, err
	}
	if len(photos) == 0 {
		progress.isFinished = true
		return 0, nil
	}
	for _, photo := range photos {
		if _, err := self.QueuePhotoDescription(tx, agent.ID, photo.ID); err != nil {
			return 0, err
		}
	}
	progress.afterPhotoId = photos[len(photos)-1].ID
	return len(photos), nil
}
