package agent

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/journaljobs"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/memoryjobs"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/recordingjobs"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

const jobCompletionTimeout = 10 * time.Second

var retryLadder = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 4 * time.Hour}

// A job waits out a provider's limits with no mark against it, but not for
// ever: a refusal that comes back after every reset is not a limit that
// passes, and the job would be claimed and refused again without end. A job
// that has been claimed more than limitWaitAttemptBound times and was made
// more than limitWaitAgeBound ago takes the retry ladder for its next limit,
// as it would for any failure. Both have to hold, so that a job waiting days
// for a plan's weekly window (a handful of claims) keeps waiting, and so
// does one that is refused often during a few hours of heavy use. A limit
// that always names a minute reaches both in about two days.
const (
	limitWaitAttemptBound = 500
	limitWaitAgeBound     = 48 * time.Hour
)

// hasOutwaitedLimits says a job has waited out limits for as long as it is
// allowed to; see limitWaitAttemptBound.
func hasOutwaitedLimits(job *models.AgentJob, finishedAt time.Time) bool {
	return job.Attempts > limitWaitAttemptBound && finishedAt.Sub(job.CreatedAt) > limitWaitAgeBound
}

// jobTimeout bounds the work; claim release also leaves time to record its outcome.
func jobTimeout(jobKind models.AgentJobKind) time.Duration {
	switch jobKind {
	case models.AgentJobDream:
		return memoryjobs.DreamLongest
	case models.AgentJobIngest:
		return ingestLongest
	case models.AgentJobRecording:
		return recordingjobs.TranscriptionTimeout
	case models.AgentJobEvaluate:
		return evaluationLongest
	case models.AgentJobCategorize:
		return categorizeLongest
	case models.AgentJobRecordingSummary:
		return recordingjobs.SummaryTimeout
	case models.AgentJobJournal:
		return journaljobs.Longest
	default:
		return 10 * time.Minute
	}
}

// jobHasNoDeadline says a kind of job is not stopped at a time: background
// work, which goes on until it is done or somebody stops it, and a turn that
// speaks first, which is a conversation held at the person's pace. Such a job
// renews its claim while it runs (see keepJobClaimed) and is taken for lost
// only when it stops doing so.
func jobHasNoDeadline(jobKind models.AgentJobKind) bool {
	return jobKind == models.AgentJobBackground || jobKind == models.AgentJobSpeakFirst
}

// isJobClaimRenewed says a job renews its claim while it runs. So does a dream,
// because what it must finish however the night went (see graceAfter) has time
// of its own after the deadline, and taken for lost then, it was begun a second
// time beside itself.
func isJobClaimRenewed(jobKind models.AgentJobKind) bool {
	return jobHasNoDeadline(jobKind) || jobKind == models.AgentJobDream
}

// jobClaimLapsesAfter is how long after a job with no deadline last renewed its
// claim it is put back in the queue as lost.
const jobClaimLapsesAfter = 5 * time.Minute

func jobClaimLifetime(jobKind models.AgentJobKind) time.Duration {
	if jobHasNoDeadline(jobKind) {
		return jobClaimLapsesAfter
	}
	return jobTimeout(jobKind) + 5*time.Minute
}

func outcomeForJob(job *models.AgentJob, err error, finishedAt time.Time) *db.AgentJobOutcome {
	outcome := &db.AgentJobOutcome{JobStatus: models.AgentJobDone, FailureCount: job.FailureCount, FinishedAt: finishedAt}
	if err == nil {
		return outcome
	}
	outcome.ErrorMessage = errorprefix.ForPerson(err)
	var deferral *Deferral
	if errors.As(err, &deferral) {
		outcome.JobStatus = models.AgentJobQueued
		outcome.ErrorMessage = deferral.Reason
		outcome.NotBefore = &deferral.Until
		return outcome
	}
	// A provider that is out of allowance is not the work going wrong, and a
	// ladder that ends in dead would give the work up for a limit that lasts
	// longer than the ladder does. The job waits for the time the provider
	// gave, with no mark against it; the spread keeps every job that was
	// waiting on the same reset from starting in the same second. A spent
	// plan is asked again well before the time it named, and the jobs
	// waiting on it are woken when it answers, so they wait for the named
	// time rather than each coming back to be refused every few minutes.
	if limit, isLimit := llm.LimitOf(err); isLimit && !hasOutwaitedLimits(job, finishedAt) {
		until := limit.Until
		if limit.ResetsAt.After(until) {
			until = limit.ResetsAt
		}
		notBefore := until.Add(time.Duration(rand.Int64N(int64(time.Minute))))
		outcome.JobStatus = models.AgentJobQueued
		outcome.NotBefore = &notBefore
		return outcome
	}
	// A job that was stopped, rather than one that went wrong, goes back
	// in the queue without a mark against it.
	//
	// Cancelled means the server is going down. Deadline exceeded means
	// the job reached the bound this very package gives it, which is not
	// the job failing: it did the work it had time for and the rest is
	// still waiting. Counting it as a failure put a night that needed
	// longer than its bound on the retry ladder, and the ladder ends in
	// dead. A night whose reading was nearly done spent an hour and forty
	// minutes parked before its next attempt, and nothing could bring it
	// forward: asking for a dream now cannot make a second job while one
	// is queued, and a retry is only offered for a job already given up
	// on.
	//
	// A provider that went quiet or never finished answering is also a
	// deadline to errors.Is, but it is the provider failing: requeued with
	// no mark against it, a job against a provider that hangs would come
	// back for ever. It takes the retry ladder like any other failure.
	if !llm.IsProviderTimeout(err) && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		outcome.JobStatus = models.AgentJobQueued
		return outcome
	}
	outcome.FailureCount++
	if outcome.FailureCount > len(retryLadder) {
		outcome.JobStatus = models.AgentJobDead
	} else {
		outcome.JobStatus = models.AgentJobQueued
		retryAt := finishedAt.Add(retryLadder[outcome.FailureCount-1])
		outcome.NotBefore = &retryAt
	}
	return outcome
}
