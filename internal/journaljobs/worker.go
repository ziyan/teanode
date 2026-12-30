// Package journaljobs refreshes journals and writes requested and nightly narratives.
package journaljobs

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/journal"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
)

var log = logging.MustGetLogger("agent")

type Worker struct {
	database                   db.Database
	waitGroup                  *sync.WaitGroup
	jobs                       Jobs
	prompts                    Prompts
	lastLocationJournal        time.Time
	lastJournalRefresh         time.Time
	lastJournalEveningQuestion time.Time
	refreshingJournals         atomic.Bool
}

type Jobs struct {
	BudgetSpent  error
	OwnerOf      func(context.Context, *models.Agent) *models.User
	Enqueue      func(db.Transaction, models.AgentJobKind, string, string, string) (*models.AgentJob, error)
	TakeSweep    func(db.Transaction, string, time.Duration, time.Time) (bool, error)
	SweepRetry   time.Duration
	Weather      journal.WeatherFetcher
	PhoneSender  func() (push.Sender, error)
	NotifyPhones func(string, string, *push.Content)
	CanWrite     func() bool
	ChatNamesOf  func(*models.User) []string
}

type Prompts struct {
	PersonName func(*models.User) string
	Language   func(*models.Agent, *models.User) string
	Fence      func(string) string
	Render     func(string, any) (string, error)
}

type Run struct {
	Agent    *models.Agent
	Owner    *models.User
	Database func() db.Database
	Ask      func(context.Context, string, string, config.AgentWork) (string, error)
}

type Budget interface{ Left() bool }

func New(database db.Database, waitGroup *sync.WaitGroup, jobs Jobs, prompts Prompts) *Worker {
	return &Worker{database: database, waitGroup: waitGroup, jobs: jobs, prompts: prompts}
}

func cutRunes(text string, characters int) string {
	runes := []rune(text)
	if len(runes) <= characters {
		return text
	}
	return string(runes[:characters])
}
