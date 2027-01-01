// Package chat resolves chats, messages and calls.
package chat

import (
	"context"
	"sync"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/chat"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// ChatResolver exposes only API operations as methods.
type ChatResolver struct {
	Database            db.Database
	Config              config.Store
	Storage             storage.Storage
	Settings            *api.Settings
	ChatHub             func() *chat.Hub
	AgentWorker         func() *agent.Agent
	NewAgentOperations  func(*models.User, *models.EffectivePermissions, *models.User) agent.Operations
	RequireCirclePerson func(context.Context) (*models.User, error)

	// chatLimits are what one person may do in chats a minute on this
	// instance; made the first time they are wanted (chat.go).
	chatLimitsOnce  sync.Once
	chatLimitsValue *chatRateLimits

	// chatCallEvents is the one listener for changes to calls, fanned out
	// to the tabs and phones of the people on them; chatCallSignals holds
	// the media server's offers until each device reads them
	// (chat_call_events.go).
	chatCallEvents  chatCallEventHub
	chatCallSignals chatCallSignals
}

func DeviceLost(resolver *ChatResolver) func(string, string) { return resolver.deviceLost }
