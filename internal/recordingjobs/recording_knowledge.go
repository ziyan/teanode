package recordingjobs

import (
	"context"
	"errors"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// SyncKnowledge is the handler of a recording knowledge job. Naming a
// speaker only stores the naming and queues this, so a request on a long
// recording does not wait for its passages to be rewritten.
//
// A pass reads the recording in slices, each in a transaction of its own, so
// that a naming made while it runs is not held up behind the recording's lock.
// A naming that lands while the job is open finds it still queued or running
// and queues nothing more, so the job compares the recording's generation
// before and after and reads again when it moved, for as long as it does.
// Every document is written
// under a hash of its words, so reading twice leaves what did not change alone.
func (self *Worker) SyncKnowledge(ctx context.Context, run *Run) error {
	userId, recordingId := run.Agent.UserID, run.Job.SubjectID
	readGeneration := func() (generation int64, err error) {
		err = self.database.TransactionContext(ctx, func(transaction db.Transaction) error {
			recordingSource, err := transaction.GetRecording(userId, recordingId)
			if err != nil {
				return err
			}
			generation = recordingSource.SourceGeneration
			return nil
		})
		return generation, err
	}
	for {
		startGeneration, err := readGeneration()
		if err != nil {
			return ignoreDeletedRecording(err)
		}
		progress := &db.RecordingKnowledgeSyncProgress{}
		for isFinished := false; !isFinished; {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := self.database.TransactionContext(ctx, func(transaction db.Transaction) (err error) {
				isFinished, err = transaction.SyncRecordingKnowledgeStep(userId, recordingId, progress)
				return err
			}); err != nil {
				return ignoreDeletedRecording(err)
			}
		}
		endGeneration, err := readGeneration()
		if err != nil {
			return ignoreDeletedRecording(err)
		}
		if endGeneration == startGeneration {
			return nil
		}
	}
}

// QueueKnowledgeSync asks again for the recordings whose knowledge is
// behind their generation and have no sync open: a naming that landed in the
// moment a sync was finishing, or a job that was lost. The marker is on the
// recording, so this survives a restart.
func (self *Worker) QueueKnowledgeSync(ctx context.Context) {
	var sources []*models.Recording
	if err := self.database.TransactionContext(ctx, func(transaction db.Transaction) (err error) {
		sources, err = transaction.ListRecordingsAwaitingKnowledgeSync(25)
		return err
	}); err != nil {
		log.Warningf("cannot find recordings whose knowledge is behind: %s", err)
		return
	}
	for _, source := range sources {
		if err := self.database.TransactionContext(ctx, func(transaction db.Transaction) error {
			return transaction.QueueRecordingKnowledgeSync(source.UserID, source.ID)
		}); err != nil && ctx.Err() == nil {
			log.Warningf("cannot queue the knowledge sync of recording %q: %s", source.ID, err)
		}
	}
}

// ignoreDeletedRecording lets a job end quietly when its recording is gone,
// since there is nothing left to publish.
func ignoreDeletedRecording(err error) error {
	if errors.Is(err, db.ErrNotFound) || errors.Is(err, db.ErrRecordingDeleted) {
		return nil
	}
	return err
}
