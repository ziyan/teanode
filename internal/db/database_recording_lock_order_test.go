package db_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestRecordingKnowledgeQueueAndOwnerLockDoNotDeadlock(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	userId := dbtest.CreateUser(test, database, "recording-lock-owner")
	var recordingId string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if _, err := transaction.CreateAgent(&models.Agent{UserID: userId, Name: "Recording assistant", Enabled: true}); err != nil {
			test.Fatal(err)
		}
		recording, err := transaction.CreateRecording(&models.Recording{UserID: userId, ClientRecordingID: "lock-order", RecordingOrigin: models.RecordingOriginCapture})
		if err != nil {
			test.Fatal(err)
		}
		recordingId = recording.ID
	})

	databaseName := dbtest.QueryString(test, database, "SELECT current_database()")
	connection, err := sql.Open("postgres", fmt.Sprintf("host=%s port=5432 user=teanode password=teanode dbname=%s sslmode=disable", os.Getenv("TEANODE_TEST_DATABASE_HOST"), databaseName))
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = connection.Close() }()

	ctx, cancel := context.WithTimeout(test.Context(), 10*time.Second)
	defer cancel()
	recordingLocked := make(chan struct{})
	userLockAttempted := make(chan struct{})
	queueResult := make(chan error, 1)
	go func() {
		queueResult <- database.TransactionContext(ctx, func(transaction db.Transaction) error {
			if _, err := transaction.LockRecording(userId, recordingId); err != nil {
				return err
			}
			close(recordingLocked)
			select {
			case <-userLockAttempted:
			case <-ctx.Done():
				return ctx.Err()
			}
			if _, err := transaction.UpdateRecordingCapture(userId, recordingId, 1, models.RecordingCaptureStopped, 1000, nil); err != nil {
				return err
			}
			return transaction.QueueRecordingKnowledgeSync(userId, recordingId)
		})
	}()

	select {
	case <-recordingLocked:
	case err := <-queueResult:
		test.Fatalf("recording lock: %v", err)
	case <-ctx.Done():
		test.Fatal(ctx.Err())
	}
	ownerTransaction, err := connection.BeginTx(ctx, nil)
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = ownerTransaction.Rollback() }()
	if _, err := ownerTransaction.ExecContext(ctx, "SAVEPOINT owner_lock_probe"); err != nil {
		test.Fatal(err)
	}
	var lockedUserId string
	err = ownerTransaction.QueryRowContext(ctx, `SELECT id FROM "user" WHERE id = $1 FOR UPDATE NOWAIT`, userId).Scan(&lockedUserId)
	if err != nil {
		var postgresError *pq.Error
		if !errors.As(err, &postgresError) || postgresError.Code != "55P03" {
			test.Fatal(err)
		}
		if _, err := ownerTransaction.ExecContext(ctx, "ROLLBACK TO SAVEPOINT owner_lock_probe"); err != nil {
			test.Fatal(err)
		}
	}
	close(userLockAttempted)
	if err != nil {
		err = ownerTransaction.QueryRowContext(ctx, `SELECT id FROM "user" WHERE id = $1 FOR UPDATE`, userId).Scan(&lockedUserId)
	}
	if err == nil {
		var lockedRecordingId string
		err = ownerTransaction.QueryRowContext(ctx, `SELECT id FROM recording WHERE id = $1 FOR UPDATE`, recordingId).Scan(&lockedRecordingId)
	}
	if err == nil {
		err = ownerTransaction.Commit()
	}
	queueErr := <-queueResult
	if err != nil || queueErr != nil {
		test.Fatalf("owner then recording lock: %v; recording then knowledge queue: %v", err, queueErr)
	}
	var syncedGeneration sql.NullInt64
	if err := connection.QueryRowContext(ctx, "SELECT knowledge_synced_generation FROM recording WHERE id = $1", recordingId).Scan(&syncedGeneration); err != nil {
		test.Fatal(err)
	}
	if !syncedGeneration.Valid || syncedGeneration.Int64 != 0 {
		test.Fatalf("knowledge sync was not queued: generation %v", syncedGeneration)
	}
}
