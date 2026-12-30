// Package recordingjobs transcribes recordings, curates speakers and prepares
// the transcript, summary and knowledge for the account that owns them.
package recordingjobs

import (
	"context"
	"sync"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("agent")

// Run belongs to one claim. OneShot keeps its conversation and usage on that claim.
type Run struct {
	Job     *models.AgentJob
	Agent   *models.Agent
	Owner   *models.User
	OneShot func(ctx context.Context, title, prompt string, kind models.AgentJobKind, work config.AgentWork) (string, error)
}

type Jobs struct {
	Enqueue                                  func(tx db.Transaction, kind models.AgentJobKind, agentId, mailboxId, subjectId string) (*models.AgentJob, error)
	ClaimSoon                                func()
	HoldRunningWork                          func(string, context.CancelCauseFunc) func()
	CancelRunningWork                        func(string)
	TranscribeChatCallSoon                   func(string)
	ReconcileRecordingReferenceInvalidations func(ctx context.Context, userId, recordingId string) error
	Defer                                    func(until time.Time, reason string) error
	DeferralReason                           func(error) (string, bool)
	Unavailable                              error
	CompletionTimeout                        time.Duration
}

type ModelCalls struct {
	RequireBudget         func(db.Transaction, *config.Configuration, *models.Agent, *models.User, time.Time) error
	RecordUsageIn         func(tx db.Transaction, agentId, mailboxId, model, kind string, usage llm.Usage) error
	ModelLimit            func(string) *llm.LimitError
	VoiceMessageModelName func() string
	HasOperations         func() bool
	Fenced                func(string) string
	ReadSummary           func(string) (*Summary, string)
}

type Worker struct {
	ctx           context.Context
	waitGroup     *sync.WaitGroup
	database      db.Database
	files         storage.StreamFiles
	configuration func() *config.Configuration
	registry      *llm.Registry
	jobs          Jobs
	calls         ModelCalls

	lastRecordingSummaryId               string
	lastRecordingMediaId                 string
	lastRecordingReferenceReconciliation time.Time
}

func New(ctx context.Context, workers *sync.WaitGroup, database db.Database, files storage.StreamFiles, configuration func() *config.Configuration, registry *llm.Registry, jobs Jobs, calls ModelCalls) *Worker {
	return &Worker{ctx: ctx, waitGroup: workers, database: database, files: files, configuration: configuration, registry: registry, jobs: jobs, calls: calls}
}
