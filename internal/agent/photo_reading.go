package agent

import (
	"context"
	"path"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/financejobs"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Reading new photos: a picture that arrives in a person's library is
// described as soon as its previews are made, and a receipt, a statement or
// a tax document in it is handed to the job that records it
// (docs/decisions/20261031-a-new-photo-is-read-as-it-arrives.md). Older
// photos are still described only when somebody looks at them.

const (
	// photoReadingEvery is how often the new photos are looked for.
	photoReadingEvery = time.Minute

	// photoReadingWindow is how recent a photo is to be new: taken, or
	// added when it carries no date, this long ago at most. An archive
	// of old pictures imported today is not read.
	photoReadingWindow = 30 * 24 * time.Hour

	// photoReadingBatch is the most photos of one person queued in one look,
	// so that a day of a thousand pictures is read over a quarter of an hour
	// rather than queued all at once.
	photoReadingBatch = 10

	// photoReadingWaitingMost is how many descriptions of one person may wait
	// before more are queued: with a model slower than the sweep, the queue
	// stays short and the person's own turns do not wait behind a backlog.
	photoReadingWaitingMost = 2 * photoReadingBatch
)

// queuePhotoReading queues the description of each person's new photos,
// for the people whose switch is on.
func (self *Agent) queuePhotoReading(ctx context.Context, now time.Time) {
	if now.Sub(self.lastPhotoReading) < photoReadingEvery || self.PhotoDescriptionUnavailableMessage(self.settings.Configuration()) != "" {
		return
	}
	self.lastPhotoReading = now
	var agents []*models.Agent
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		agents, err = tx.ListAgents(nil)
		return err
	}); err != nil {
		log.Warningf("cannot list the agents to read new photos for: %s", err)
		return
	}
	for _, agent := range agents {
		if ctx.Err() != nil {
			return
		}
		if !agent.Active() || agent.UserID == "" {
			continue
		}
		// Every instance lists the same photos; the job queue keeps one job
		// per photo, and the mark keeps a photo from being listed again.
		if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
			isEnabled, err := tx.IsPhotoReadingEnabled(agent.UserID)
			if err != nil || !isEnabled {
				return err
			}
			waitingCount, err := tx.CountAgentJobs(&db.AgentJobFilter{
				AgentID: agent.ID, Kinds: []models.AgentJobKind{models.AgentJobDescribePhoto},
				Statuses: []models.AgentJobStatus{models.AgentJobQueued, models.AgentJobRunning},
			})
			if err != nil || waitingCount >= photoReadingWaitingMost {
				return err
			}
			photos, err := tx.ListPhotosToRead(agent.UserID, now.Add(-photoReadingWindow), min(photoReadingBatch, photoReadingWaitingMost-int(waitingCount)))
			if err != nil {
				return err
			}
			for _, photo := range photos {
				if _, err := self.QueuePhotoDescription(tx, agent.ID, photo.ID); err != nil {
					return err
				}
				if err := tx.MarkPhotoReadingQueued(agent.UserID, photo.ID); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			log.Warningf("cannot queue the new photos of agent %q to be read: %s", agent.ID, err)
		}
	}
}

// photoDocumentUnavailableMessage says why a document photo of the person
// is not handed on to be recorded, or "" when it is: their switch is on,
// the server offers finance, and the photo is their own.
func (self *Agent) photoDocumentUnavailableMessage(tx db.Transaction, configuration *config.Configuration, photo *models.Photo) (string, error) {
	if photo.PhotoSource == models.PhotoSourceShared {
		return "it was saved from somebody else's share", nil
	}
	if !financejobs.IsFinanceOffered(configuration) {
		return "this server does not offer finance", nil
	}
	isEnabled, err := tx.IsPhotoReadingEnabled(photo.UserID)
	if err != nil {
		return "", err
	}
	if !isEnabled {
		return "reading new photos is off", nil
	}
	return "", nil
}

// handOnPhotoDocument copies a photo the description said is a document into
// an upload of the agent's and queues the job that records that kind of
// document. A photo is handed on once: a second description of it finds its
// copy and does nothing. It answers what it did, for the run's title.
func (self *Agent) handOnPhotoDocument(ctx context.Context, run *Run, photo *models.Photo, documentKind models.PhotoDocumentKind, picture []byte, contentType string) (string, error) {
	if documentKind == models.PhotoDocumentNone || documentKind == "" {
		return "", nil
	}
	if run.Storage() == nil {
		return "", errorprefix.Errorf("agent: there is no storage to keep the document of photo %s in", photo.ID)
	}
	handedOn := ""
	err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		why, err := self.photoDocumentUnavailableMessage(tx, run.Configuration(), photo)
		if err != nil {
			return err
		}
		if why != "" {
			handedOn = "not recorded, since " + why
			return nil
		}
		existing, err := tx.GetAgentAttachmentOfPhoto(run.Agent.ID, photo.ID)
		if err != nil || existing != nil {
			return err
		}
		attachment, err := tx.CreateAgentAttachment(&models.AgentAttachment{
			AgentID: run.Agent.ID, Name: photoDocumentName(photo), ContentType: contentType, Size: int64(len(picture)),
			PhotoID: photo.ID, IsTaxDocument: documentKind == models.PhotoDocumentTaxDocument,
		})
		if err != nil {
			return err
		}
		if err := run.Storage().PutFile(ctx, attachment.ID, picture); err != nil {
			return err
		}
		switch documentKind {
		case models.PhotoDocumentReceipt:
			_, err = self.QueueReceiptReading(tx, run.Agent.ID, "", attachment.ID, "")
			handedOn = "queued to be recorded as a receipt"
		case models.PhotoDocumentStatement:
			_, err = self.Enqueue(tx, models.AgentJobStatementPhoto, run.Agent.ID, "", attachment.ID)
			handedOn = "queued for its transactions to be imported"
		case models.PhotoDocumentTaxDocument:
			_, err = self.QueueTaxDocumentReading(tx, run.Agent.ID, attachment.ID)
			handedOn = "queued to be recorded as a tax document"
		}
		return err
	})
	return handedOn, err
}

// photoDocumentName is the name a photo's document copy has: the photo's
// own, as a JPEG, since the copy is its large preview.
func photoDocumentName(photo *models.Photo) string {
	name := strings.TrimSpace(photo.OriginalFilename)
	if name == "" {
		return "photo-" + photo.ID + ".jpg"
	}
	return strings.TrimSuffix(name, path.Ext(name)) + ".jpg"
}
