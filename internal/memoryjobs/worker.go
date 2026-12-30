// Package memoryjobs files conversation evidence and runs nightly memory jobs.
package memoryjobs

import (
	"context"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

var log = logging.MustGetLogger("agent")

type Worker struct {
	database      db.Database
	configuration func() *config.Configuration
	jobs          Jobs
	calls         ModelCalls
	graph         Graph
	lastRemember  time.Time
	lastDream     time.Time
}

func New(database db.Database, configuration func() *config.Configuration, jobs Jobs, calls ModelCalls, graph Graph) *Worker {
	return &Worker{database: database, configuration: configuration, jobs: jobs, calls: calls, graph: graph}
}

type Jobs struct {
	OwnerOf        func(context.Context, *models.Agent) *models.User
	Location       func(*models.User) *time.Location
	HasRegistry    func() bool
	FeatureAllowed func(*config.Configuration, string) bool
	Enqueue        func(db.Transaction, models.AgentJobKind, string, string, string) (*models.AgentJob, error)
	Defer          func(time.Time, string) error
}

type ModelCalls struct {
	RewriteConcurrency int
	KnowledgeLanguage  func(*models.Agent, *models.User) string
	ReadConsolidation  func(string) (ConsolidateAnswer, bool, string)
	Unopenable         func(*models.AgentDocument) string
	TextualToolCall    func(string) bool
	AttachmentLine     func(*models.AgentDocument) string
	DeciderFor         func() (llm.Decider, bool)
	SumSpend           func(db.Transaction, *config.Configuration, string, time.Time) (int64, float64, error)
	DayStart           func(*models.User, time.Time) time.Time
	ChatNamesOf        func(*models.User) []string
	ScanConcurrency    int
	PersonName         func(*models.User) string
	Render             func(string, any) (string, error)
	CanThink           func(*config.Configuration) bool
	RequireBudget      func(db.Transaction, *config.Configuration, *models.Agent, *models.User, time.Time) error
	BatchRunes         int
	ShownText          func(*models.AgentMessage) string
	ChatName           func(*models.AgentConversation) string
	CutRunes           func(string, int) string
	WorthReading       func([]*models.AgentMessage, []*models.AgentMessage) []*models.AgentMessage
	LessonWindow       func([]*models.AgentMessage, string, *models.AgentMessage) []*models.AgentMessage
	SharedWords        func([]*models.AgentMessage) SharedCheck
	SharedPageRefusal  string
}

type SharedCheck func(RememberedFact, map[string]string, map[string]bool) bool

type Meaning struct {
	ModelName string
	Vector    []float32
}

type Graph struct {
	NewestFacts           func(db.Transaction, string, string) ([]*models.AgentFact, error)
	MergeSaidTwice        func(db.Transaction, string, []*models.AgentFact, [][]int) (int, error)
	EmbedGraph            func(context.Context, *models.Agent, int) (int, error)
	EmbedOverviewSections func(context.Context, *models.Agent, int) (int, error)
	EmbedChunks           func(context.Context, *models.Agent, int) (int, int64, error)
	NearestInGraph        func(context.Context, *models.Agent, string, int) ([]*models.AgentNode, []*models.AgentFact, error)
	StillStands           func(*models.AgentFact) bool
	PageIdentity          func(string, models.AgentNodeKind, string) (string, models.AgentNodeKind, string)
	MeaningOf             func(context.Context, string, string, string) *Meaning
	FactText              func(*models.AgentFact, string, string) string
	ResolvePage           func(db.Transaction, string, string, models.AgentNodeKind, string, *Meaning) (*models.AgentNode, error)
	AlreadySays           func(db.Transaction, string, *models.AgentNode, *models.AgentFact) (*models.AgentFact, error)
	TakeEvidence          func(db.Transaction, *models.AgentFact, *models.AgentFact) (*models.AgentFact, error)
	Fold                  func(db.Transaction, *models.AgentFact, *models.AgentNode, *Meaning) (*models.AgentFact, error)
}

// Run binds model calls and evidence checks to one job claim.
type Run struct {
	Job                    *models.AgentJob
	Agent                  *models.Agent
	Owner                  *models.User
	ReadLessons            func(context.Context, *models.AgentConversation, []*models.AgentMessage) (int, int, error)
	Ask                    func(context.Context, *models.AgentConversation, []*models.AgentMessage) (Answer, *models.AgentConversation, error)
	Retitle                func(context.Context, *models.AgentConversation, string)
	CheckRecordingEvidence func(context.Context, db.Transaction) error
}

type Answer struct {
	Value   RememberAnswer
	IsValid bool
	Problem string
}
