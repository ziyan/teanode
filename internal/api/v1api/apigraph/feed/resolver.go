// Package feed resolves feed cards, alerts, goals, ideas and background work.
package feed

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// FeedResolver exports only API operations as methods.
type FeedResolver struct {
	// agentFeedEvents is the one listener for changes to the agent's feed,
	// fanned out to the tabs and phones of the person each is for
	// (agent_feed_events.go).
	agentFeedEvents agentFeedEventHub

	Database           db.Database
	Storage            storage.Storage
	AgentWorker        func() *agent.Agent
	RequireAgentPerson func(context.Context) (*api.Principal, *models.Agent, error)
	Writing            func(context.Context) db.Transaction
	OperatorName       func(context.Context) string
	MainConversation   func(db.Transaction, *models.Agent) (*models.AgentConversation, error)
	OwnConversation    func(db.Transaction, *models.Agent, string, bool) (*models.AgentConversation, error)
	CommandAgentRun    func(context.Context, *models.Agent, *agent.Agent, agent.RunCommand) (bool, error)
	NewAgentOperations func(*models.User, *models.EffectivePermissions, *models.User) agent.Operations
	NonNil             func([]string) []string
}

// MediaHandler serves pictures on feed cards to their owner.
func MediaHandler(resolver *FeedResolver) http.HandlerFunc { return resolver.feedMediaView }
