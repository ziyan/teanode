// Package search resolves searches across services.
package search

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/models"
)

// SearchResolver exports only API operations as methods. Everything else the parent needs is a function.
type SearchResolver struct {
	CanUseAgentConversations  func(*api.Principal, *models.Agent) bool
	FinanceError              func(error) error
	ReadInPhase               func(context.Context, func(context.Context) error) error
	RequireConversationPerson func(context.Context) (*api.Principal, *models.Agent, error)
	RequireService            func(models.Service) error
	RequireAgentPerson        func(context.Context) (*api.Principal, *models.Agent, error)
	RequireFinanceOffered     func() error
	RequireAddressBookPerson  func(context.Context) (*api.Principal, error)
	RequireOwnAddressBook     func(context.Context, string) (*models.AddressBook, error)
	RequirePhotosPerson       func(context.Context) (*api.Principal, error)
	ReachLocation             func(context.Context, *api.Principal, string, models.LocationShareLevel) (*contracts.LocationReach, error)
	ReadMailboxThreads        func(context.Context, contracts.ListMailboxThreadsArguments) (*contracts.MailboxThreadPage, error)
}
