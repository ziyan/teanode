// Package assistant resolves personal agent settings, administration, usage, providers and replies.
package assistant

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// AssistantResolver exports only API operations as methods.
type AssistantResolver struct {
	Database                  db.Database
	Config                    config.Store
	Storage                   storage.Storage
	Settings                  *api.Settings
	AgentWorker               func() *agent.Agent
	IsServiceEnabled          func(models.Service) bool
	RequireItems              func(context.Context, models.Permission, []string) ([]*models.MailboxItem, *models.Mailbox, error)
	AgentAttachmentPerson     func(http.ResponseWriter, *http.Request) (*models.User, *models.Agent, bool)
	OperatorName              func(context.Context) string
	WriteJSON                 func(http.ResponseWriter, int, any)
	ModelEntrySettings        func(*config.Agent, *config.AgentProvider) []*contracts.AgentModelEntry
	ConfigEntry               func(*contracts.AgentModelEntry) config.AgentModelEntry
	WithReportedContextWindow func(string, *contracts.AgentModelEntry)
	CollectionsOf             func(db.Transaction, string) ([]*contracts.AgentCollection, error)
}

// PictureView serves a picture shown by a tool in the conversation.
func PictureView(resolver *AssistantResolver) http.HandlerFunc { return resolver.agentPictureView }
