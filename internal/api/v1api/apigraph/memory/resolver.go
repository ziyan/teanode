// Package memory resolves graph pages, shared knowledge, dreams and evaluations.
package memory

import (
	"context"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

var log = logging.MustGetLogger("apigraph")

// MemoryResolver exports only API operations as methods.
type MemoryResolver struct {
	Config              config.Store
	AgentWorker         func() *agent.Agent
	RequireAgentPerson  func(context.Context) (*api.Principal, *models.Agent, error)
	RequireRecallPerson func(context.Context) (*api.Principal, *models.Agent, error)
	RequireCirclePerson func(context.Context) (*models.User, error)
	Writing             func(context.Context) db.Transaction
	AnswerInteraction   func(context.Context, *models.Agent, *agent.Agent, string, string, agent.RunCommand) (bool, error)
	TellAboutShare      func(context.Context, *models.User, models.ShareReceivedNote, string, string) error
	NonNil              func([]string) []string
	PersonYesterday     func(*api.Principal) string
	AvatarURL           func(*models.User) *string
}
