package system

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/models"
)

// ServiceQuery describes hosted services without reading their collections.
type ServiceQuery interface {
	GetServiceCapabilities(context.Context) (*contracts.ServiceCapabilities, error)
}

// ServiceMutation changes operator choices through the configuration store.
type ServiceMutation interface {
	UpdateServices(context.Context, UpdateServicesArguments) (*contracts.ServiceCapabilities, error)
}

type UpdateServicesArguments struct {
	MailServerName       *string `json:"mailServerName" graphapi:"nullable"`
	IsMailRoutingEnabled *bool   `json:"isMailRoutingEnabled" graphapi:"nullable"`
	IsMailboxEnabled     *bool   `json:"isMailboxEnabled" graphapi:"nullable"`
	IsCalendarEnabled    *bool   `json:"isCalendarEnabled" graphapi:"nullable"`
	IsRemindersEnabled   *bool   `json:"isRemindersEnabled" graphapi:"nullable"`
	IsContactsEnabled    *bool   `json:"isContactsEnabled" graphapi:"nullable"`
	IsPhotosEnabled      *bool   `json:"isPhotosEnabled" graphapi:"nullable"`
	HasCompletedSetup    *bool   `json:"hasCompletedSetup" graphapi:"nullable"`
}

func (self *SystemResolver) GetServiceCapabilities(ctx context.Context) (*contracts.ServiceCapabilities, error) {
	if _, err := self.requireSignedIn(ctx); err != nil {
		return nil, err
	}
	return self.ServiceCapabilities(), nil
}

func (self *SystemResolver) UpdateServices(ctx context.Context, arguments UpdateServicesArguments) (*contracts.ServiceCapabilities, error) {
	if _, err := graphaccess.RequirePermission(ctx, models.PermissionServerManage); err != nil {
		return nil, err
	}
	if err := self.Config.Update(func(configuration *config.Configuration) error {
		for _, change := range []struct {
			target   **bool
			selected *bool
		}{
			{&configuration.Services.MailRouting.IsEnabled, arguments.IsMailRoutingEnabled}, {&configuration.Services.Mailboxes.IsEnabled, arguments.IsMailboxEnabled},
			{&configuration.Services.Calendar.IsEnabled, arguments.IsCalendarEnabled}, {&configuration.Services.Reminders.IsEnabled, arguments.IsRemindersEnabled},
			{&configuration.Services.Contacts.IsEnabled, arguments.IsContactsEnabled}, {&configuration.Services.Photos.IsEnabled, arguments.IsPhotosEnabled},
		} {
			if change.selected != nil {
				*change.target = new(*change.selected)
			}
		}
		if arguments.MailServerName != nil {
			configuration.Server.Name = *arguments.MailServerName
		}
		if arguments.HasCompletedSetup != nil {
			configuration.Services.HasCompletedSetup = *arguments.HasCompletedSetup
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return self.GetServiceCapabilities(ctx)
}

// ServiceSetupQuery returns desired operator choices without querying disabled services.
type ServiceSetupQuery interface {
	GetServiceSetup(context.Context) (*ServiceSetup, error)
}
type ServiceSetup struct {
	MailServerName   string                         `json:"mailServerName"`
	SelectedServices *contracts.ServiceCapabilities `json:"selectedServices"`
	RunningServices  *contracts.ServiceCapabilities `json:"runningServices"`
	HasModelProvider bool                           `json:"hasModelProvider"`
	HasMailDomain    bool                           `json:"hasMailDomain"`
}

func (self *SystemResolver) GetServiceSetup(ctx context.Context) (*ServiceSetup, error) {
	if _, err := graphaccess.RequirePermission(ctx, models.PermissionServerManage); err != nil {
		return nil, err
	}
	configuration := self.Config.Current()
	selected := configuration.Services
	choices := &contracts.ServiceCapabilities{IsMailRoutingEnabled: selected.IsEnabled(models.ServiceMailRouting), IsMailboxEnabled: selected.IsEnabled(models.ServiceMailboxes), IsCalendarEnabled: selected.IsEnabled(models.ServiceCalendar), IsRemindersEnabled: selected.IsEnabled(models.ServiceReminders), IsContactsEnabled: selected.IsEnabled(models.ServiceContacts), IsPhotosEnabled: selected.IsEnabled(models.ServicePhotos), IsPhotosChosen: selected.Photos.IsChosenOn(), IsAssistantEnabled: configuration.Agent.Enabled, HasCompletedSetup: selected.HasCompletedSetup}
	setup := &ServiceSetup{MailServerName: configuration.Server.Name, SelectedServices: choices, RunningServices: self.ServiceCapabilities(), HasModelProvider: len(configuration.Agent.Providers) > 0 && configuration.Agent.Models.Default != ""}
	if choices.IsMailRoutingEnabled {
		domains, err := api.ContextTransaction(ctx).ListDomains()
		if err != nil {
			return nil, err
		}
		setup.HasMailDomain = len(domains) > 0
	}
	return setup, nil
}
