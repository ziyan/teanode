package agent

import (
	"context"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

type recordingReconciliationDatabase struct {
	db.Database
	readCount       int
	reconciledCount int
}

func (self *recordingReconciliationDatabase) TransactionContext(_ context.Context, callback func(db.Transaction) error) error {
	return callback(&recordingReconciliationTransaction{database: self})
}

type recordingReconciliationTransaction struct {
	db.Transaction
	database *recordingReconciliationDatabase
}

func (self *recordingReconciliationTransaction) ListRecordingsAwaitingReferenceReconciliation(pageSize int) ([]*models.Recording, error) {
	self.database.readCount++
	if pageSize != 25 {
		return nil, db.ErrInvalidArguments
	}
	return []*models.Recording{{ID: "fixture-recording", UserID: "fixture-owner"}}, nil
}

func (self *recordingReconciliationTransaction) ReconcileRecordingReferenceInvalidations(userId, recordingId string) error {
	if userId != "fixture-owner" || recordingId != "fixture-recording" {
		return db.ErrNotFound
	}
	self.database.reconciledCount++
	return nil
}

// Another instance holds the storage sample lock.
func (self *recordingReconciliationTransaction) TryAdvisoryLock(int64) (bool, error) {
	return false, nil
}

// The voice message sweep runs with the agent off too; there is none here.
func (self *recordingReconciliationTransaction) FailStaleVoiceMessages(before time.Time) ([]*models.ChatMessage, error) {
	return nil, nil
}

func (self *recordingReconciliationTransaction) ListWaitingVoiceMessageIDs(retryAfter time.Duration, limit int) ([]string, error) {
	return nil, nil
}

func TestRecordingReferenceReconciliationContinuesWithAgentDisabled(test *testing.T) {
	test.Parallel()
	configuration := config.Default()
	configuration.Agent.Enabled = false
	database := &recordingReconciliationDatabase{}
	worker := New(&Settings{Database: database, Configuration: func() *config.Configuration { return configuration }})
	defer worker.Stop()
	now := time.Now()
	for _, tickTime := range []time.Time{now, now.Add(5 * time.Second), now.Add(time.Minute)} {
		// Skip place naming in this fixture.
		worker.lastPlaceNaming = tickTime
		if err := worker.TickAt(test.Context(), tickTime); err != nil {
			test.Fatal(err)
		}
	}
	if database.readCount != 2 || database.reconciledCount != 2 {
		test.Fatal("disabled model work prevented bounded reference memory reconciliation")
	}
}
