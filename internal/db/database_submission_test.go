package db_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/db/migrations"
	"github.com/ziyan/teanode/internal/models"
)

func submissionFixture() *models.Submission {
	return &models.Submission{
		OwnerID: "fixture-owner", SubmissionID: "fixture-request", MailboxID: "fixture-mailbox",
		RequestDigest: strings.Repeat("a", 64), MailID: "fixture-mail", SentItemID: "fixture-sent",
		DraftItemID: "fixture-draft", ReplyItemID: "fixture-reply", ForwardItemID: "fixture-forward",
		AcceptedAt: time.Now().UTC().Truncate(time.Microsecond),
	}
}

func TestSubmissionAcceptanceAndRecoveryShareTransaction(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	submission := submissionFixture()
	injectedErr := errors.New("db_test: acceptance interrupted")
	err := database.Transaction(func(transaction db.Transaction) error {
		mail, err := transaction.CreateMail(&models.Mail{Subject: "Submission fixture"}, nil)
		if err != nil {
			return err
		}
		submission.MailID = mail.ID
		if err := transaction.CreateSubmission(submission); err != nil {
			return err
		}
		return injectedErr
	})
	if !errors.Is(err, injectedErr) {
		test.Fatal(err)
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		stored, err := transaction.LockSubmission(submission.OwnerID, submission.SubmissionID)
		if err != nil || stored != nil {
			test.Fatalf("rolled-back identity survived: %+v, %v", stored, err)
		}
		mail, err := transaction.GetMail(submission.MailID, nil)
		if err != nil || mail != nil {
			test.Fatalf("rolled-back message survived: %+v, %v", mail, err)
		}
		mail, err = transaction.CreateMail(&models.Mail{Subject: "Accepted fixture"}, nil)
		if err != nil {
			test.Fatal(err)
		}
		submission.MailID = mail.ID
		if err := transaction.CreateSubmission(submission); err != nil {
			test.Fatal(err)
		}
	})
	// A failed bookkeeping transaction leaves the accepted identity and work.
	err = database.Transaction(func(transaction db.Transaction) error {
		if err := transaction.MarkSubmissionReconciled(submission.OwnerID, submission.SubmissionID, time.Now()); err != nil {
			return err
		}
		return injectedErr
	})
	if !errors.Is(err, injectedErr) {
		test.Fatal(err)
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		pending, err := transaction.ListSubmissionsToReconcile(1)
		if err != nil || len(pending) != 1 {
			test.Fatalf("pending recovery = %+v, %v", pending, err)
		}
		stored := *pending[0]
		stored.AcceptedAt = stored.AcceptedAt.UTC()
		if stored != *submission {
			test.Fatalf("acceptance changed: %+v, want %+v", stored, submission)
		}
		if err := transaction.MarkSubmissionReconciled(submission.OwnerID, submission.SubmissionID, time.Now()); err != nil {
			test.Fatal(err)
		}
		if err := transaction.DeleteMail(submission.MailID, nil); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		stored, err := transaction.LockSubmission(submission.OwnerID, submission.SubmissionID)
		if err != nil || stored == nil || stored.MailID != submission.MailID || stored.ReconciledAt == nil {
			test.Fatalf("retention erased accepted identity: %+v, %v", stored, err)
		}
		pending, err := transaction.ListSubmissionsToReconcile(100)
		if err != nil || len(pending) != 0 {
			test.Fatalf("completed work stayed pending: %+v, %v", pending, err)
		}
	})
}

func TestSubmissionLocksAreScopedToOwnerAndReleasedOnRollback(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	test.Cleanup(closeDatabase)
	hasLocked := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstFinished := make(chan error, 1)
	injectedErr := errors.New("db_test: rollback first acceptance")
	go func() {
		defer close(hasLocked)
		firstFinished <- database.Transaction(func(transaction db.Transaction) error {
			if _, err := transaction.LockSubmission("first-owner", "same-request"); err != nil {
				return err
			}
			hasLocked <- struct{}{}
			<-releaseFirst
			return injectedErr
		})
	}()
	finishFirst := sync.OnceFunc(func() {
		close(releaseFirst)
		if err := <-firstFinished; !errors.Is(err, injectedErr) {
			test.Errorf("first transaction: %v", err)
		}
	})
	test.Cleanup(finishFirst)
	<-hasLocked
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := database.TransactionContext(ctx, func(transaction db.Transaction) error {
		_, err := transaction.LockSubmission("second-owner", "same-request")
		return err
	}); err != nil {
		test.Fatalf("different owner waited on first: %v", err)
	}
	ctx, cancelSame := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancelSame()
	if err := database.TransactionContext(ctx, func(transaction db.Transaction) error {
		_, err := transaction.LockSubmission("first-owner", "same-request")
		return err
	}); err == nil || ctx.Err() == nil {
		test.Fatalf("same identity was not serialized: %v", err)
	}
	finishFirst()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		stored, err := transaction.LockSubmission("first-owner", "same-request")
		if err != nil || stored != nil {
			test.Fatalf("rollback did not release the unused identity: %+v, %v", stored, err)
		}
	})
}

func TestSubmissionMigrationCanBeReversedAndReapplied(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	for migrationIndex, migration := range migrations.Migrations() {
		if migration.ID != "0091_mail_submission" {
			continue
		}
		allMigrations := migrations.Migrations()
		for reverseIndex := len(allMigrations) - 1; reverseIndex >= migrationIndex; reverseIndex-- {
			dbtest.Exec(test, database, allMigrations[reverseIndex].ReverseSQL)
		}
		for _, reapplied := range allMigrations[migrationIndex:] {
			dbtest.Exec(test, database, reapplied.SQL)
		}
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			if err := transaction.CreateSubmission(submissionFixture()); err != nil {
				test.Fatal(err)
			}
		})
		return
	}
	test.Fatal("submission migration is missing")
}

func TestSubmissionRecoveryWorkersTakeSeparateRecords(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	test.Cleanup(closeDatabase)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		for _, submissionId := range []string{"first-request", "second-request"} {
			submission := submissionFixture()
			submission.SubmissionID = submissionId
			if err := transaction.CreateSubmission(submission); err != nil {
				test.Fatal(err)
			}
		}
	})
	firstClaim := make(chan []*models.Submission, 1)
	firstFinished := make(chan error, 1)
	releaseFirst := make(chan struct{})
	go func() {
		defer close(firstClaim)
		firstFinished <- database.Transaction(func(transaction db.Transaction) error {
			submissions, err := transaction.ListSubmissionsToReconcile(1)
			firstClaim <- submissions
			if err != nil {
				return err
			}
			<-releaseFirst
			return nil
		})
	}()
	test.Cleanup(func() {
		close(releaseFirst)
		if err := <-firstFinished; err != nil {
			test.Errorf("first recovery worker: %v", err)
		}
	})
	firstBatch := <-firstClaim
	if len(firstBatch) != 1 {
		test.Fatalf("first recovery batch = %d", len(firstBatch))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := database.TransactionContext(ctx, func(transaction db.Transaction) error {
		secondBatch, err := transaction.ListSubmissionsToReconcile(1)
		if err != nil {
			return err
		}
		if len(secondBatch) != 1 || secondBatch[0].SubmissionID == firstBatch[0].SubmissionID {
			return errors.New("db_test: recovery workers selected the same record")
		}
		return transaction.MarkSubmissionReconciled(secondBatch[0].OwnerID, secondBatch[0].SubmissionID, time.Now())
	}); err != nil {
		test.Fatal(err)
	}
}

func TestSubmissionRetryMigrationPreservesAcceptance(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	submission := submissionFixture()
	submission.ReconcileAfter = new(time.Now().Add(time.Hour))
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if err := transaction.CreateSubmission(submission); err != nil {
			test.Fatal(err)
		}
	})
	for _, migration := range migrations.Migrations() {
		if migration.ID != "0092_submission_reconciliation_retry" {
			continue
		}
		dbtest.Exec(test, database, migration.ReverseSQL)
		dbtest.Exec(test, database, migration.SQL)
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			stored, err := transaction.LockSubmission(submission.OwnerID, submission.SubmissionID)
			if err != nil || stored == nil || stored.MailID != submission.MailID || stored.RequestDigest != submission.RequestDigest || stored.ReconcileAfter != nil {
				test.Fatalf("migration lost acceptance: %+v, %v", stored, err)
			}
			pending, err := transaction.ListSubmissionsToReconcile(1)
			if err != nil || len(pending) != 1 {
				test.Fatalf("reapplied retry migration lost pending work: %d, %v", len(pending), err)
			}
		})
		return
	}
	test.Fatal("submission retry migration is missing")
}

func TestSubmissionCancellationMigrationReversesAndReapplies(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if _, err := transaction.CancelSubmission("fixture-owner", "fixture-request"); err != nil {
			test.Fatal(err)
		}
	})
	for _, migration := range migrations.Migrations() {
		if migration.ID != "0093_submission_cancellation" {
			continue
		}
		dbtest.Exec(test, database, migration.ReverseSQL)
		dbtest.Exec(test, database, migration.SQL)
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			isCancelled, err := transaction.IsSubmissionCancelled("fixture-owner", "fixture-request")
			if err != nil || isCancelled {
				test.Fatalf("recreated cancellation = %v, %v", isCancelled, err)
			}
			if _, err := transaction.CancelSubmission("fixture-owner", "fixture-request"); err != nil {
				test.Fatal(err)
			}
		})
		return
	}
	test.Fatal("cancellation migration is missing")
}

func TestDomainSubmissionMigrationPreservesMailOnReverse(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	var mailId string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		mail, err := transaction.CreateMail(&models.Mail{Subject: "Retained fixture"}, nil)
		if err != nil {
			test.Fatal(err)
		}
		mailId = mail.ID
		if err := transaction.CreateDomainSubmission(&models.DomainSubmission{PrincipalID: "console", SubmissionID: "fixture", DomainID: "fixture-domain", RequestDigest: strings.Repeat("a", 64), MailID: mailId, AcceptedAt: time.Now()}); err != nil {
			test.Fatal(err)
		}
	})
	for _, migration := range migrations.Migrations() {
		if migration.ID != "0094_domain_submission" {
			continue
		}
		dbtest.Exec(test, database, migration.ReverseSQL)
		dbtest.Exec(test, database, migration.SQL)
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			mail, err := transaction.GetMail(mailId, nil)
			if err != nil || mail == nil {
				test.Fatalf("mail after reverse=%+v, %v", mail, err)
			}
			accepted, err := transaction.LockDomainSubmission("console", "fixture")
			if err != nil || accepted != nil {
				test.Fatalf("recreated identity=%+v, %v", accepted, err)
			}
		})
		return
	}
	test.Fatal("domain submission migration is missing")
}

func TestDraftSubmissionIndexMigrationPreservesAcceptance(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if err := transaction.CreateSubmission(&models.Submission{OwnerID: "owner", SubmissionID: "send", MailboxID: "mailbox", DraftItemID: "draft", MailID: "mail", RequestDigest: strings.Repeat("a", 64), AcceptedAt: time.Now()}); err != nil {
			test.Fatal(err)
		}
	})
	for _, migration := range migrations.Migrations() {
		if migration.ID != "0099_submission_draft_lookup" {
			continue
		}
		dbtest.Exec(test, database, migration.ReverseSQL)
		dbtest.Exec(test, database, migration.SQL)
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			receipt, err := transaction.GetDraftSubmission("owner", "mailbox", "draft")
			if err != nil || receipt == nil || receipt.MailID != "mail" {
				test.Fatalf("receipt=%+v, %v", receipt, err)
			}
			for _, lookup := range [][3]string{{"other", "mailbox", "draft"}, {"owner", "other", "draft"}} {
				receipt, err := transaction.GetDraftSubmission(lookup[0], lookup[1], lookup[2])
				if err != nil || receipt != nil {
					test.Fatalf("foreign receipt=%+v, %v", receipt, err)
				}
			}
		})
		return
	}
	test.Fatal("draft lookup migration is missing")
}
