// Package sources resolves knowledge sources, their secrets and indexed documents.
package sources

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/skills"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// SourcesResolver exports only API operations as methods.
type SourcesResolver struct {
	Database              db.Database
	Storage               storage.Storage
	AgentWorker           func() *agent.Agent
	AgentAttachmentPerson func(http.ResponseWriter, *http.Request) (*models.User, *models.Agent, bool)
	AgentView             func(context.Context, db.Transaction, *models.User) (*contracts.AgentView, error)
	RequireAgentPerson    func(context.Context) (*api.Principal, *models.Agent, error)
	RequireMailbox        func(context.Context, models.Permission, string) (*models.Mailbox, error)
	RequireService        func(models.Service) error
	IsServiceEnabled      func(models.Service) bool
	Writing               func(context.Context) db.Transaction
	PersonYesterday       func(*api.Principal) string
	OperatorName          func(context.Context) string
	SkillMatches          func(*skills.Entry, string) bool
	WriteJSON             func(http.ResponseWriter, int, any)
}

// DocumentFileView serves files kept for indexed documents.
func DocumentFileView(resolver *SourcesResolver) http.HandlerFunc {
	return resolver.agentDocumentFileView
}
