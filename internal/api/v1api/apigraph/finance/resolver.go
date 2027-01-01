// Package finance resolves accounts, transactions, budgets, assets, tax documents and sharing.
package finance

import (
	"context"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// FinanceResolver exports only API operations as methods.
type FinanceResolver struct {
	Database           db.Database
	Config             config.Store
	Storage            storage.Storage
	AgentWorker        func() *agent.Agent
	RequireAgentPerson func(context.Context) (*api.Principal, *models.Agent, error)
	RequireShareOwner  func(context.Context) (*api.Principal, error)
	RequireItems       func(context.Context, models.Permission, []string) ([]*models.MailboxItem, *models.Mailbox, error)
	TellAboutShare     func(context.Context, *models.User, models.ShareReceivedNote, string, string) error
	Writing            func(context.Context) db.Transaction
}
