package agent

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestJobDeferralsKeepFailureAllowance(test *testing.T) {
	test.Parallel()
	finishedAt := time.Unix(1000, 0)
	job := &models.AgentJob{Attempts: 20, FailureCount: 0}
	for claimCount := 0; claimCount < 5; claimCount++ {
		until := finishedAt.Add(time.Minute)
		outcome := outcomeForJob(job, errorprefix.Errorf("agent: waiting: %w", &Deferral{Until: until, Reason: "budget"}), finishedAt)
		if outcome.JobStatus != models.AgentJobQueued || outcome.FailureCount != 0 || !outcome.NotBefore.Equal(until) {
			test.Fatalf("deferral consumed the failure allowance: %+v", outcome)
		}
		job.Attempts++
	}
	for failureCount := 1; failureCount <= len(retryLadder)+1; failureCount++ {
		outcome := outcomeForJob(job, errorprefix.New("agent: temporary failure"), finishedAt)
		if outcome.FailureCount != failureCount {
			test.Fatalf("failure count: %+v", outcome)
		}
		if failureCount <= len(retryLadder) {
			if outcome.JobStatus != models.AgentJobQueued || outcome.NotBefore == nil || !outcome.NotBefore.Equal(finishedAt.Add(retryLadder[failureCount-1])) {
				test.Fatalf("retry ladder: %+v", outcome)
			}
		} else if outcome.JobStatus != models.AgentJobDead {
			test.Fatalf("exhausted job: %+v", outcome)
		}
		job.FailureCount = outcome.FailureCount
	}
}

func TestShutdownDoesNotConsumeFailureAllowance(test *testing.T) {
	test.Parallel()
	outcome := outcomeForJob(&models.AgentJob{FailureCount: 2}, errorprefix.Errorf("agent: stopping: %w", context.Canceled), time.Now())
	if outcome.JobStatus != models.AgentJobQueued || outcome.FailureCount != 2 {
		test.Fatalf("shutdown outcome: %+v", outcome)
	}
}

func TestJobClaimsOutlastWorkAndCompletion(test *testing.T) {
	test.Parallel()
	for _, jobKind := range []models.AgentJobKind{models.AgentJobNoop, models.AgentJobDream, models.AgentJobIngest} {
		if jobClaimLifetime(jobKind) <= jobTimeout(jobKind)+jobCompletionTimeout {
			test.Fatalf("claim may expire during completion: %s", jobKind)
		}
	}
}

// A job that reached the bound this package gives it did not fail: it did
// the work it had time for, and the rest is still waiting. Counting it as a
// failure put it on the retry ladder, whose last rung is dead, and nothing
// could bring it forward: a night cannot be asked for while one is queued,
// and a retry is only offered for a job already given up on. A night that
// needed longer than its bound sat parked for an hour and forty minutes
// with two hundred and ten documents left to read.
func TestReachingTheBoundDoesNotConsumeFailureAllowance(test *testing.T) {
	test.Parallel()
	outcome := outcomeForJob(&models.AgentJob{FailureCount: 3}, errorprefix.Errorf("agent: the night: %w", context.DeadlineExceeded), time.Now())
	if outcome.JobStatus != models.AgentJobQueued {
		test.Fatalf("a job that ran out of time goes back in the queue: %+v", outcome)
	}
	if outcome.FailureCount != 3 {
		test.Errorf("it costs no failure allowance: %d, want 3", outcome.FailureCount)
	}
	if outcome.NotBefore != nil {
		test.Errorf("and waits for nothing: %v", outcome.NotBefore)
	}
	// A job that genuinely failed still climbs the ladder.
	failed := outcomeForJob(&models.AgentJob{FailureCount: 3}, errorprefix.Errorf("agent: the model refused"), time.Now())
	if failed.FailureCount != 4 || failed.NotBefore == nil {
		test.Errorf("a real failure still waits its turn: %+v", failed)
	}
}

// A provider that goes quiet is a deadline to errors.Is, but it is the
// provider failing: it takes the retry ladder and ends dead, where the job's
// own bound or a shutdown goes back in the queue with no mark against it.
func TestAHangingProviderCountsAsAFailure(test *testing.T) {
	test.Parallel()
	finishedAt := time.Unix(1000, 0)
	job := &models.AgentJob{}
	hung := errorprefix.Errorf("agent: asking: %w", llm.NewProviderTimeout("nothing arrived from the provider for 3m0s"))
	for failureCount := 1; failureCount <= len(retryLadder)+1; failureCount++ {
		outcome := outcomeForJob(job, hung, finishedAt)
		if outcome.FailureCount != failureCount {
			test.Fatalf("failure count: %+v", outcome)
		}
		if failureCount <= len(retryLadder) && (outcome.JobStatus != models.AgentJobQueued || outcome.NotBefore == nil) {
			test.Fatalf("a hung provider is retried after a wait: %+v", outcome)
		}
		if failureCount > len(retryLadder) && outcome.JobStatus != models.AgentJobDead {
			test.Fatalf("a provider that always hangs ends dead: %+v", outcome)
		}
		job.FailureCount = outcome.FailureCount
	}
	for name, cause := range map[string]error{"shutdown": context.Canceled, "the job's own bound": context.DeadlineExceeded} {
		outcome := outcomeForJob(&models.AgentJob{}, errorprefix.Errorf("agent: working: %w", cause), finishedAt)
		if outcome.JobStatus != models.AgentJobQueued || outcome.FailureCount != 0 || outcome.NotBefore != nil {
			test.Errorf("%s requeues freely: %+v", name, outcome)
		}
	}
}

// A provider that is out of allowance is not the work failing: the job waits
// for the time the provider gave, however far along the retry ladder it
// already is, and is never given up for it.
func TestProviderLimitDefersJobWithoutFailure(test *testing.T) {
	test.Parallel()
	finishedAt := time.Unix(1000, 0)
	until := finishedAt.Add(30 * time.Hour)
	cases := []struct {
		name                 string
		failureCount         int
		err                  error
		expectedErrorMessage string
	}{
		{name: "fresh job", failureCount: 0, err: &llm.LimitError{Provider: "fixture", Until: until, Err: errorprefix.New("agent: spent")}, expectedErrorMessage: `llm: provider "fixture" is out of allowance until 1970-01-02T06:16:40Z: spent`},
		{name: "at the end of the ladder", failureCount: len(retryLadder), err: &llm.LimitError{Provider: "fixture", Until: until, Err: errorprefix.New("agent: spent")}, expectedErrorMessage: `llm: provider "fixture" is out of allowance until 1970-01-02T06:16:40Z: spent`},
		{name: "wrapped by the turn", failureCount: len(retryLadder), err: errorprefix.Errorf("agent: the ask turn failed: %w", &llm.LimitError{Provider: "fixture", Until: until, IsOutOfCredit: true, Err: errorprefix.New("agent: no credit")}), expectedErrorMessage: `the ask turn failed: llm: provider "fixture" is out of credit; asking again after 1970-01-02T06:16:40Z: no credit`},
		// The plan is asked again in minutes, but the job waits for the
		// window to turn over and is woken if the plan comes back sooner.
		{name: "a spent plan", failureCount: 0, err: &llm.LimitError{Provider: "fixture", Until: finishedAt.Add(5 * time.Minute), ResetsAt: until, Err: errorprefix.New("agent: spent")}, expectedErrorMessage: `llm: provider "fixture" is out of allowance until 1970-01-02T06:16:40Z, asking again after 1970-01-01T00:21:40Z: spent`},
		{name: "wrapped with a cancelled context", failureCount: 2, err: fmt.Errorf("%w: %w", context.Canceled, &llm.LimitError{Provider: "fixture", Until: until, Err: errorprefix.New("agent: spent")}), expectedErrorMessage: `context canceled: llm: provider "fixture" is out of allowance until 1970-01-02T06:16:40Z: spent`},
	}
	for _, scenario := range cases {
		test.Run(scenario.name, func(test *testing.T) {
			job := &models.AgentJob{FailureCount: scenario.failureCount}
			outcome := outcomeForJob(job, scenario.err, finishedAt)
			if outcome.JobStatus != models.AgentJobQueued || outcome.FailureCount != scenario.failureCount {
				test.Fatalf("a limit counted against the job: %+v", outcome)
			}
			if outcome.NotBefore == nil || outcome.NotBefore.Before(until) || outcome.NotBefore.After(until.Add(time.Minute)) {
				test.Fatalf("not before = %v, want within a minute after %v", outcome.NotBefore, until)
			}
			if outcome.ErrorMessage != scenario.expectedErrorMessage {
				test.Fatalf("error message = %q, want %q", outcome.ErrorMessage, scenario.expectedErrorMessage)
			}
		})
	}
}

func TestAgentJobFailureKeepsStoredText(test *testing.T) {
	test.Parallel()
	cause := errorprefix.New("agent: unavailable")
	outcome := outcomeForJob(&models.AgentJob{}, errorprefix.Errorf("agent: cannot finish: %w", cause), time.Unix(1000, 0))
	if outcome.ErrorMessage != "cannot finish: unavailable" {
		test.Fatalf("stored error message = %q", outcome.ErrorMessage)
	}
}

// A limit that comes back after every reset is not one that passes: a job
// that has been claimed for it many times over two days takes the retry
// ladder, and ends dead like any other failure, instead of being claimed
// and refused for ever. A job that waited long but was claimed only a few
// times, for a plan's weekly window, or one claimed often within a day,
// keeps waiting.
func TestEndlessLimitTakesTheRetryLadder(test *testing.T) {
	test.Parallel()
	createdAt := time.Unix(1000, 0)
	limit := &llm.LimitError{Provider: "fixture", Until: createdAt.Add(time.Minute), Err: errorprefix.New("agent: slow down")}
	cases := []struct {
		name           string
		attempts       int
		age            time.Duration
		wantIsDeferred bool
	}{
		{name: "few claims over a week", attempts: 3, age: 7 * 24 * time.Hour, wantIsDeferred: true},
		{name: "many claims within a day", attempts: limitWaitAttemptBound + 1, age: 20 * time.Hour, wantIsDeferred: true},
		{name: "many claims over two days", attempts: limitWaitAttemptBound + 1, age: limitWaitAgeBound + time.Hour, wantIsDeferred: false},
	}
	for _, scenario := range cases {
		test.Run(scenario.name, func(test *testing.T) {
			job := &models.AgentJob{CreatedAt: createdAt, Attempts: scenario.attempts}
			finishedAt := createdAt.Add(scenario.age)
			outcome := outcomeForJob(job, limit, finishedAt)
			isDeferred := outcome.JobStatus == models.AgentJobQueued && outcome.FailureCount == 0
			if isDeferred != scenario.wantIsDeferred {
				test.Fatalf("outcome = %+v, want deferred %v", outcome, scenario.wantIsDeferred)
			}
			if scenario.wantIsDeferred {
				return
			}
			// From here on every limit counts, and the ladder ends in dead.
			for failureCount := 1; failureCount <= len(retryLadder)+1; failureCount++ {
				if outcome.FailureCount != failureCount {
					test.Fatalf("failure count: %+v", outcome)
				}
				if failureCount > len(retryLadder) && outcome.JobStatus != models.AgentJobDead {
					test.Fatalf("an endless limit never ends the job: %+v", outcome)
				}
				job.FailureCount = outcome.FailureCount
				job.Attempts++
				outcome = outcomeForJob(job, limit, finishedAt)
			}
		})
	}
}
