// Package financejobs syncs bank accounts and processes statements, receipts and tax documents.
package financejobs

import (
	"context"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

var log = logging.MustGetLogger("agent")

type Database interface {
	TransactionContext(context.Context, func(db.Transaction) error) error
}

type Files interface {
	Get(context.Context, string) ([]string, []byte, error)
	GetFile(context.Context, string) ([]byte, error)
	PutFile(context.Context, string, []byte) error
	DeleteFile(context.Context, string) error
}

type Secrets interface {
	OpenSecret(string) (string, error)
	SealSecret(string) (string, error)
}

type Jobs interface {
	Enqueue(db.Transaction, models.AgentJobKind, string, string, string) (*models.AgentJob, error)
	QueueShoppingReceiptMatch(db.Transaction, *models.Agent, *models.FinanceReceipt) error
	Location(*models.User) *time.Location
	AttachmentContentType(string, []byte) string
	IsImageAttachment(string) bool
}

type Service struct {
	database      Database
	files         Files
	secrets       Secrets
	jobs          Jobs
	syncHooks     SyncHooks
	configuration func() *config.Configuration
}

func New(database Database, files Files, secrets Secrets, jobs Jobs, hooks SyncHooks, configuration func() *config.Configuration) *Service {
	return &Service{database: database, files: files, secrets: secrets, jobs: jobs, syncHooks: hooks, configuration: configuration}
}

type Run struct {
	Agent      *models.Agent
	Owner      *models.User
	Job        *models.AgentJob
	Model      Model
	Documents  Documents
	PersonName string
	Render     func(string, any) (string, error)
	Fenced     func(string) string
}

// IsFinanceOffered says the operator offers at least one provider people
// can link an institution through.
func IsFinanceOffered(configuration *config.Configuration) bool {
	for _, providerKind := range config.AgentFinanceProviders {
		if configuration.Agent.Finance.Offers(providerKind) {
			return true
		}
	}
	return false
}
