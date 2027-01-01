// Package computers resolves attached devices, coding sessions and teams.
package computers

import (
	"context"
	"net/http"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/web"
)

var log = logging.MustGetLogger("apigraph")

type SocketCredential interface{ StillHolds() bool }

type ComputersResolver struct {
	Database                  db.Database
	Config                    config.Store
	Authenticator             web.Authenticator
	HelloWait                 time.Duration
	MaximumRequestSize        int64
	AgentWorker               func() *agent.Agent
	RequireAgentPerson        func(context.Context) (*api.Principal, *models.Agent, error)
	RequireRecallPerson       func(context.Context) (*api.Principal, *models.Agent, error)
	RequireConversationPerson func(context.Context) (*api.Principal, *models.Agent, error)
	Writing                   func(context.Context) db.Transaction
	PhoneNotifier             func() *agent.PhoneNotifier
	AnswerInteraction         func(context.Context, *models.Agent, *agent.Agent, string, string, agent.RunCommand) (bool, error)
	AgentAttachmentPersonFor  func(http.ResponseWriter, *http.Request, bool) (*models.User, *models.Agent, bool)
	MakeAgentUpload           func(context.Context, *models.Agent, *models.AgentAttachment) (*contracts.AgentFileUpload, error)
	UsernameOfToken           func(*http.Request, string) string
	AgentOfPerson             func(string) (*models.Agent, error)
	NewSocketCredential       func(*http.Request, string, string) SocketCredential
	WriteJSON                 func(http.ResponseWriter, int, any)
}

func ComputerView(resolver *ComputersResolver) http.HandlerFunc { return resolver.computerView }

func TabView(resolver *ComputersResolver) http.HandlerFunc { return resolver.tabView }

func TabViewerView(resolver *ComputersResolver) http.HandlerFunc { return resolver.tabViewerView }

func HerdrFileHandler(resolver *ComputersResolver) http.HandlerFunc {
	return resolver.agentHerdrFileView
}
