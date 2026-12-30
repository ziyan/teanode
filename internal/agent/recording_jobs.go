package agent

import (
	"context"
	"errors"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/recordingjobs"
	"github.com/ziyan/teanode/internal/storage"
)

func (self *Agent) Recordings() *recordingjobs.Worker { return self.recordings }

func (self *Agent) registerRecordingJobs() {
	self.recordings = self.newRecordingJobs()
	self.Register(models.AgentJobRecording, self.recordingHandler(self.recordings.Transcribe))
	self.Register(models.AgentJobRecordingSummary, self.recordingHandler(self.recordings.Summarize))
	self.Register(models.AgentJobRecordingTerms, self.recordingHandler(self.recordings.CorrectTerms))
	self.Register(models.AgentJobRecordingKnowledge, self.recordingHandler(self.recordings.SyncKnowledge))
}

func (self *Agent) newRecordingJobs() *recordingjobs.Worker {
	files, _ := self.settings.Storage.(storage.StreamFiles)
	jobs := recordingjobs.Jobs{
		Enqueue:                                  self.Enqueue,
		ClaimSoon:                                self.claimSoon,
		HoldRunningWork:                          self.holdRunningWork,
		CancelRunningWork:                        self.cancelRunningWork,
		TranscribeChatCallSoon:                   self.TranscribeChatCallSoon,
		ReconcileRecordingReferenceInvalidations: self.ReconcileRecordingReferenceInvalidations,
		Unavailable:                              ErrUnavailable,
		CompletionTimeout:                        jobCompletionTimeout,
		Defer:                                    func(until time.Time, reason string) error { return &Deferral{Until: until, Reason: reason} },
		DeferralReason: func(err error) (string, bool) {
			var deferral *Deferral
			if !errors.As(err, &deferral) {
				return "", false
			}
			return deferral.Reason, true
		},
	}
	calls := recordingjobs.ModelCalls{
		RequireBudget:         RequireBudget,
		RecordUsageIn:         RecordUsageIn,
		ModelLimit:            self.modelLimit,
		VoiceMessageModelName: self.voiceMessageModelName,
		HasOperations:         func() bool { return self.operations != nil },
		Fenced:                fenced,
		ReadSummary: func(said string) (*recordingjobs.Summary, string) {
			answer := readModelAnswer[recordingjobs.Summary](said, "recordingSummary")
			if !answer.IsValid {
				return nil, answer.Problem
			}
			return &answer.Value, ""
		},
	}
	return recordingjobs.New(self.ctx, &self.waitGroup, self.settings.Database, files, self.settings.Configuration, self.settings.Registry, jobs, calls)
}

func (self *Agent) recordingRun(run *Run) *recordingjobs.Run {
	return &recordingjobs.Run{Job: run.Job, Agent: run.Agent, Owner: run.Owner,
		OneShot: func(ctx context.Context, title, prompt string, kind models.AgentJobKind, work config.AgentWork) (string, error) {
			thinking, err := self.oneShot(ctx, run, title, prompt, kind, work)
			if err != nil {
				return "", err
			}
			return thinking.Text, nil
		},
	}
}

func (self *Agent) recordingHandler(handle func(context.Context, *recordingjobs.Run) error) Handler {
	return func(ctx context.Context, run *Run) error { return handle(ctx, self.recordingRun(run)) }
}

func (self *Agent) CurateRecordingSpeakers(ctx context.Context, userId, recordingId string) error {
	return self.recordings.CurateRecordingSpeakers(ctx, userId, recordingId)
}
