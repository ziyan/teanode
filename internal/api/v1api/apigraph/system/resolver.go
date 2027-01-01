// Package system resolves server status, settings, services, storage and upgrades.
package system

import (
	"context"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/upgrade"
)

var log = logging.MustGetLogger("apigraph")

// SystemResolver exports only API operations as methods.
type SystemResolver struct {
	Database                   db.Database
	Config                     config.Store
	Upgrade                    upgrade.Manager
	Started                    time.Time
	Settings                   *api.Settings
	AgentWorker                func() *agent.Agent
	RequireAccount             func(context.Context) (*models.User, error)
	UpdateOwnAgent             func(context.Context, contracts.UpdateAgentArguments) (*contracts.AgentView, error)
	ServiceCapabilities        func() *contracts.ServiceCapabilities
	WithReportedContextWindows func(*AgentSettings)
}

func (self *SystemResolver) requireSignedIn(ctx context.Context) (*api.Principal, error) {
	return graphaccess.RequireSignedIn(ctx)
}
