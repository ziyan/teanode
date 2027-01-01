// Package connections resolves tool servers, reach, skills, skill sharing and MCP requests.
package connections

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mcpserve"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/web"
)

var log = logging.MustGetLogger("apigraph")

// ConnectionsResolver exports only API operations as methods.
type ConnectionsResolver struct {
	Database            db.Database
	Config              config.Store
	Authenticator       web.Authenticator
	AgentWorker         func() *agent.Agent
	RequireAgentPerson  func(context.Context) (*api.Principal, *models.Agent, error)
	RequireCirclePerson func(context.Context) (*models.User, error)
	TellAboutShare      func(context.Context, *models.User, models.ShareReceivedNote, string, string) error
	OwnConversation     func(db.Transaction, *models.Agent, string, bool) (*models.AgentConversation, error)
	NewAgentOperations  func(*models.User, *models.EffectivePermissions, *models.User) agent.Operations
	OriginOf            func(*http.Request) string
	ImpersonatorOf      func(*http.Request, *models.User) (*models.User, error)
	OperatorName        func(context.Context) string
	AvatarURL           func(*models.User) *string
	WriteJSON           func(http.ResponseWriter, int, any)

	// MCPResults holds the rest of a tool's long answer over MCP until the
	// caller reads on with result_more, in the database, so the next request
	// may reach any instance; see agent_mcp.go. Nil in a test that built the
	// graph by hand.
	MCPResults *mcpserve.ResultStore
}

// MCPView serves the agent tool catalog and calls over HTTP.
func MCPView(resolver *ConnectionsResolver) http.HandlerFunc {
	return resolver.mcpView
}
