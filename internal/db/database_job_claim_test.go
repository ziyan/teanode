package db_test

import (
	"slices"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/db/migrations"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

func TestOldJobClaimCannotFinishAReplacement(test *testing.T) {
	test.Parallel()
	for _, nextInstance := range []string{"first-instance", "other-instance"} {
		test.Run(nextInstance, func(test *testing.T) {
			database, closeDatabase := dbtest.AcquireDatabase(test)
			defer closeDatabase()
			dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
				user, err := transaction.CreateUser(&models.User{Username: "claim-fixture"})
				if err != nil {
					test.Fatal(err)
				}
				owner, err := transaction.CreateAgent(&models.Agent{UserID: user.ID, Enabled: true})
				if err != nil {
					test.Fatal(err)
				}
				if _, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: models.AgentJobNoop}); err != nil {
					test.Fatal(err)
				}
				now := time.Now()
				first, err := transaction.ClaimAgentJobs("first-instance", 1, now)
				if err != nil || len(first) != 1 {
					test.Fatalf("first claim: %v", err)
				}
				if _, err := transaction.ReleaseStaleAgentJobs(now.Add(time.Second)); err != nil {
					test.Fatal(err)
				}
				second, err := transaction.ClaimAgentJobs(nextInstance, 1, now.Add(time.Minute))
				if err != nil || len(second) != 1 {
					test.Fatalf("second claim: %v", err)
				}
				if first[0].ClaimID == "" || first[0].ClaimID == second[0].ClaimID {
					test.Fatal("claim identity was reused")
				}
				outcome := &db.AgentJobOutcome{JobStatus: models.AgentJobDone, FinishedAt: now.Add(time.Minute)}
				if hasFinished, err := transaction.FinishAgentJob(first[0].ID, first[0].ClaimID, outcome); err != nil || hasFinished {
					test.Fatalf("old claim overwrote replacement: %v", err)
				}
				if hasRetried, err := transaction.RetryAgentJob(second[0].ID); err != nil || hasRetried {
					test.Fatalf("manual retry changed a running job: %v", err)
				}
				if _, err := transaction.FinishAgentJob(second[0].ID, "", outcome); err == nil {
					test.Fatal("empty claim identity was accepted")
				}
				if hasFinished, err := transaction.FinishAgentJob(second[0].ID, second[0].ClaimID, outcome); err != nil || !hasFinished {
					test.Fatalf("current claim did not finish: %v", err)
				}
			})
		})
	}
}

// A job that renews its claim is not put back in the queue as a lost one, and
// an old claim cannot renew a replacement.
func TestRenewedJobClaimIsNotReleased(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		user, err := transaction.CreateUser(&models.User{Username: "renew-fixture"})
		if err != nil {
			test.Fatal(err)
		}
		owner, err := transaction.CreateAgent(&models.Agent{UserID: user.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		if _, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: models.AgentJobBackground}); err != nil {
			test.Fatal(err)
		}
		now := time.Now()
		claimed, err := transaction.ClaimAgentJobs("first-instance", 1, now.Add(-10*time.Minute))
		if err != nil || len(claimed) != 1 {
			test.Fatalf("claim: %v", err)
		}
		if _, err := transaction.RenewAgentJobClaim(claimed[0].ID, "", now); err == nil {
			test.Fatal("empty claim identity was accepted")
		}
		if isRenewed, err := transaction.RenewAgentJobClaim(claimed[0].ID, "another-claim", now); err != nil || isRenewed {
			test.Fatalf("a claim that is not the job's renewed it: %v", err)
		}
		if isRenewed, err := transaction.RenewAgentJobClaim(claimed[0].ID, claimed[0].ClaimID, now); err != nil || !isRenewed {
			test.Fatalf("the job's claim did not renew: %v", err)
		}
		released, err := transaction.ReleaseStaleAgentJobsOfKind(models.AgentJobBackground, now.Add(-5*time.Minute))
		if err != nil || released != 0 {
			test.Fatalf("a job renewed a moment ago was put back: %d %v", released, err)
		}
		released, err = transaction.ReleaseStaleAgentJobsOfKind(models.AgentJobBackground, now.Add(time.Minute))
		if err != nil || released != 1 {
			test.Fatalf("a job that stopped renewing was not put back: %d %v", released, err)
		}
	})
}

func TestJobClaimMigrationCanBeReversedAndReapplied(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	var migration *migrations.Migration
	for _, candidate := range migrations.Migrations() {
		if candidate.ID == "0090_agent_job_claims" {
			migration = &candidate
			break
		}
	}
	if migration == nil {
		test.Fatal("job claim migration is missing")
	}
	var jobId string
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		user, err := transaction.CreateUser(&models.User{Username: "migration-fixture"})
		if err != nil {
			test.Fatal(err)
		}
		owner, err := transaction.CreateAgent(&models.Agent{UserID: user.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		job, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: models.AgentJobNoop})
		if err != nil {
			test.Fatal(err)
		}
		jobId = job.ID
		if _, err := transaction.ClaimAgentJobs("fixture", 1, time.Now()); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, database, migration.ReverseSQL)
	if jobStatus := dbtest.QueryString(test, database, `SELECT status FROM agent_job`); jobStatus != "queued" {
		test.Fatalf("downgrade stranded work: %s", jobStatus)
	}
	dbtest.Exec(test, database, migration.SQL)
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		claimed, err := transaction.ClaimAgentJobs("fixture", 1, time.Now())
		if err != nil || len(claimed) != 1 || claimed[0].ID != jobId || claimed[0].FailureCount != 0 || claimed[0].ClaimID == "" {
			test.Fatalf("reapplied migration lost job: %v %+v", err, claimed)
		}
	})
}

func TestAQueuedJobIsPostponedOnlyLater(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		user, err := transaction.CreateUser(&models.User{Username: "postpone-fixture"})
		if err != nil {
			test.Fatal(err)
		}
		owner, err := transaction.CreateAgent(&models.Agent{UserID: user.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		first := time.Now().Add(5 * time.Minute).UTC().Truncate(time.Microsecond)
		job, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: models.AgentJobNoop, SubjectID: "postponed-subject", NotBefore: &first})
		if err != nil {
			test.Fatal(err)
		}
		later := first.Add(3 * time.Minute)
		// A second change coalesces into the queued job and moves its start.
		again, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: models.AgentJobNoop, SubjectID: "postponed-subject", NotBefore: &later})
		if err != nil || again.ID != job.ID {
			test.Fatal("the second change queued another job", err)
		}
		for _, notBefore := range []time.Time{later, first} {
			if err := transaction.PostponeAgentJob(job.ID, notBefore); err != nil {
				test.Fatal(err)
			}
		}
		stored, err := transaction.GetAgentJob(job.ID)
		if err != nil || stored.NotBefore == nil || !stored.NotBefore.Equal(later) {
			test.Fatalf("the job starts at %v, not the later time", stored.NotBefore)
		}
	})
}

// Retrying every dead job puts back the ones of the kind asked for, or all
// of them, and leaves a job that is not dead alone.
func TestRetryAgentJobsPutsBackDeadJobs(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		user, err := transaction.CreateUser(&models.User{Username: "retry-all-fixture"})
		if err != nil {
			test.Fatal(err)
		}
		owner, err := transaction.CreateAgent(&models.Agent{UserID: user.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		kinds := []models.AgentJobKind{models.AgentJobNoop, models.AgentJobBackground, models.AgentJobTriage}
		for _, kind := range kinds {
			if _, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: kind}); err != nil {
				test.Fatal(err)
			}
		}
		now := time.Now()
		var claimed []*models.AgentJob
		for len(claimed) < 3 {
			more, err := transaction.ClaimAgentJobs("retry-instance", 3, now)
			if err != nil || len(more) == 0 {
				test.Fatalf("claimed %d of 3: %v", len(claimed), err)
			}
			claimed = append(claimed, more...)
		}
		for _, job := range claimed[:2] {
			outcome := &db.AgentJobOutcome{JobStatus: models.AgentJobDead, FinishedAt: now}
			if hasFinished, err := transaction.FinishAgentJob(job.ID, job.ClaimID, outcome); err != nil || !hasFinished {
				test.Fatalf("finish: %v", err)
			}
		}
		diedSince := now.Add(-models.AgentJobRetryAllWindow)
		retriedCount, err := transaction.RetryAgentJobs(models.AgentJobKind("no-such-kind"), diedSince)
		if err != nil || retriedCount != 0 {
			test.Fatalf("a kind with no dead job retried %d: %v", retriedCount, err)
		}
		retriedCount, err = transaction.RetryAgentJobs("", diedSince)
		if err != nil || retriedCount != 2 {
			test.Fatalf("retry all put back %d, want 2: %v", retriedCount, err)
		}
		again, err := transaction.RetryAgentJobs("", diedSince)
		if err != nil || again != 0 {
			test.Fatalf("a second retry put back %d: %v", again, err)
		}
	})
}

// Recurring work leaves a dead row for each failed run, and may have been
// queued again since. Putting them all back would break the unique index on
// open jobs and roll the whole retry back: each agent, kind and subject comes
// back once, and not at all while it has open work.
func TestRetryAgentJobsReopensOneDeadJobForEachKeyAndSkipsOpenWork(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		user, err := transaction.CreateUser(&models.User{Username: "retry-duplicates-fixture"})
		if err != nil {
			test.Fatal(err)
		}
		owner, err := transaction.CreateAgent(&models.Agent{UserID: user.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		now := time.Now()
		// dieOnce queues the job and lets it die, as a run that failed for good.
		dieOnce := func(kind models.AgentJobKind, subjectID string) {
			if _, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: kind, SubjectID: subjectID}); err != nil {
				test.Fatal(err)
			}
			claimed, err := transaction.ClaimAgentJobs("retry-duplicates", 10, now)
			if err != nil || len(claimed) != 1 {
				test.Fatalf("claimed %d: %v", len(claimed), err)
			}
			outcome := &db.AgentJobOutcome{JobStatus: models.AgentJobDead, FinishedAt: now.Add(time.Duration(len(claimed[0].ID)) * time.Nanosecond)}
			if hasFinished, err := transaction.FinishAgentJob(claimed[0].ID, claimed[0].ClaimID, outcome); err != nil || !hasFinished {
				test.Fatalf("finish: %v", err)
			}
		}
		// Two dead rows of one key, and two of another that was queued again.
		dieOnce(models.AgentJobTriage, "message-one")
		dieOnce(models.AgentJobTriage, "message-one")
		dieOnce(models.AgentJobEmbed, "message-two")
		dieOnce(models.AgentJobEmbed, "message-two")
		if _, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: models.AgentJobEmbed, SubjectID: "message-two"}); err != nil {
			test.Fatal(err)
		}
		retriedCount, err := transaction.RetryAgentJobs("", now.Add(-models.AgentJobRetryAllWindow))
		if err != nil || retriedCount != 1 {
			test.Fatalf("retry put back %d, want the one key with no open work: %v", retriedCount, err)
		}
		queued, err := transaction.ListAgentJobs(&db.AgentJobFilter{AgentID: owner.ID, Statuses: []models.AgentJobStatus{models.AgentJobQueued}}, nil)
		if err != nil || len(queued) != 2 {
			test.Fatalf("%d queued jobs, want the reopened one and the one already open: %v", len(queued), err)
		}
		dead, err := transaction.ListAgentJobs(&db.AgentJobFilter{AgentID: owner.ID, Statuses: []models.AgentJobStatus{models.AgentJobDead}}, nil)
		if err != nil || len(dead) != 3 {
			test.Fatalf("%d dead jobs left, want 3: %v", len(dead), err)
		}
	})
}

// Retrying every dead job at once leaves alone a job that died long ago, and
// the kinds that send something to somebody, which would act now on what was
// true when they died. Naming the kind retries a recent one of those.
func TestRetryAgentJobsLeavesOldAndOutwardJobs(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		user, err := transaction.CreateUser(&models.User{Username: "retry-bounds-fixture"})
		if err != nil {
			test.Fatal(err)
		}
		owner, err := transaction.CreateAgent(&models.Agent{UserID: user.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		now := time.Now()
		// dieAt queues the job and lets it die at the time.
		dieAt := func(kind models.AgentJobKind, subjectId string, diedAt time.Time) {
			if _, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: kind, SubjectID: subjectId}); err != nil {
				test.Fatal(err)
			}
			claimed, err := transaction.ClaimAgentJobs("retry-bounds", 10, now)
			if err != nil || len(claimed) != 1 {
				test.Fatalf("claimed %d: %v", len(claimed), err)
			}
			outcome := &db.AgentJobOutcome{JobStatus: models.AgentJobDead, FinishedAt: diedAt}
			if hasFinished, err := transaction.FinishAgentJob(claimed[0].ID, claimed[0].ClaimID, outcome); err != nil || !hasFinished {
				test.Fatalf("finish: %v", err)
			}
		}
		dieAt(models.AgentJobTriage, "recent-message", now.Add(-time.Hour))
		dieAt(models.AgentJobTriage, "old-message", now.Add(-30*24*time.Hour))
		dieAt(models.AgentJobSend, "recent-reply", now.Add(-time.Hour))
		dieAt(models.AgentJobSend, "old-reply", now.Add(-30*24*time.Hour))
		dieAt(models.AgentJobSpeakFirst, "recent-reason", now.Add(-time.Hour))

		diedSince := now.Add(-models.AgentJobRetryAllWindow)
		queuedSubjects := func() []string {
			queued, err := transaction.ListAgentJobs(&db.AgentJobFilter{AgentID: owner.ID, Statuses: []models.AgentJobStatus{models.AgentJobQueued}}, nil)
			if err != nil {
				test.Fatal(err)
			}
			var subjects []string
			for _, job := range queued {
				subjects = append(subjects, job.SubjectID)
			}
			slices.Sort(subjects)
			return subjects
		}
		retriedCount, err := transaction.RetryAgentJobs("", diedSince)
		if err != nil || retriedCount != 1 {
			test.Fatalf("retry all put back %d, want only the recent triage: %v", retriedCount, err)
		}
		if subjects := queuedSubjects(); !slices.Equal(subjects, []string{"recent-message"}) {
			test.Fatalf("queued %v, want only the recent triage", subjects)
		}
		// Named, a kind that sends is retried, but only what died recently.
		retriedCount, err = transaction.RetryAgentJobs(models.AgentJobSend, diedSince)
		if err != nil || retriedCount != 1 {
			test.Fatalf("retry of send put back %d, want the recent one: %v", retriedCount, err)
		}
		if subjects := queuedSubjects(); !slices.Equal(subjects, []string{"recent-message", "recent-reply"}) {
			test.Fatalf("queued %v, want the recent triage and the recent send", subjects)
		}
	})
}

// The jobs put off by a provider out of allowance are woken when it is back,
// by its name, and no others: not another provider's, not one that failed
// for some other reason, and not a provider whose name only looks alike.
func TestJobsWaitingOnAnAllowanceAreWoken(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		user, err := transaction.CreateUser(&models.User{Username: "allowance-fixture"})
		if err != nil {
			test.Fatal(err)
		}
		owner, err := transaction.CreateAgent(&models.Agent{UserID: user.ID, Enabled: true})
		if err != nil {
			test.Fatal(err)
		}
		now := time.Now()
		days := now.Add(5 * 24 * time.Hour)
		errorMessages := map[string]string{
			"plan-subject":      "the triage turn failed: asking the model: llm: " + llm.OutOfAllowanceWords("plan_one") + " 2031-03-09T10:00:00Z: the usage limit has been reached",
			"alike-subject":     "asking the model: llm: " + llm.OutOfAllowanceWords("planXone") + " 2031-03-09T10:00:00Z",
			"other-subject":     "asking the model: llm: " + llm.OutOfAllowanceWords("other") + " 2031-03-09T10:00:00Z",
			"unrelated-subject": "asking the model: the connection was reset",
		}
		jobs := map[string]*models.AgentJob{}
		for subject := range errorMessages {
			job, err := transaction.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, Kind: models.AgentJobNoop, SubjectID: subject})
			if err != nil {
				test.Fatal(err)
			}
			jobs[subject] = job
		}
		for len(jobs) > 0 {
			claimed, err := transaction.ClaimAgentJobs("allowance-instance", len(jobs), now)
			if err != nil || len(claimed) == 0 {
				test.Fatalf("claimed nothing with %d left: %v", len(jobs), err)
			}
			for _, job := range claimed {
				outcome := &db.AgentJobOutcome{JobStatus: models.AgentJobQueued, FinishedAt: now, NotBefore: &days, ErrorMessage: errorMessages[job.SubjectID]}
				if hasFinished, err := transaction.FinishAgentJob(job.ID, job.ClaimID, outcome); err != nil || !hasFinished {
					test.Fatalf("finish: %v", err)
				}
				delete(jobs, job.SubjectID)
			}
		}
		isDueSoon := func(subject string) bool {
			stored, err := transaction.ListAgentJobs(&db.AgentJobFilter{AgentID: owner.ID}, nil)
			if err != nil {
				test.Fatal(err)
			}
			for _, job := range stored {
				if job.SubjectID == subject {
					return job.NotBefore != nil && job.NotBefore.Before(now.Add(2*time.Minute))
				}
			}
			test.Fatalf("no job for %s", subject)
			return false
		}

		wokenCount, err := transaction.ReleaseAgentJobsWaitingForAllowance(llm.OutOfAllowanceWords("plan_one"), now)
		if err != nil || wokenCount != 1 || !isDueSoon("plan-subject") || isDueSoon("alike-subject") || isDueSoon("other-subject") {
			test.Fatalf("woke %d for one provider: %v", wokenCount, err)
		}
		wokenCount, err = transaction.ReleaseAgentJobsWaitingForAllowance(llm.OutOfAllowanceWords(""), now)
		if err != nil || wokenCount != 2 || !isDueSoon("other-subject") || isDueSoon("unrelated-subject") {
			test.Fatalf("woke %d for any provider: %v", wokenCount, err)
		}
	})
}
