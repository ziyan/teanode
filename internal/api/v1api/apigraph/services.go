package apigraph

import (
	"reflect"

	"github.com/graphql-go/graphql"

	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) isServiceEnabled(service models.Service) bool {
	if self.config == nil {
		return true
	}
	if !self.config.Current().Services.IsEnabled(service) {
		return false
	}
	return self.settings == nil || self.settings.RunningServices == nil || self.settings.RunningServices.IsEnabled(service)
}

func (self *graph) requireService(service models.Service) error {
	if !self.isServiceEnabled(service) {
		return &models.ServiceUnavailableError{Service: service}
	}
	return nil
}

func (self *graph) serviceCapabilities() *ServiceCapabilities {
	selected := self.config.Current().Services
	pending := false
	if self.settings != nil && self.settings.RunningServices != nil {
		for _, service := range []models.Service{models.ServiceMailRouting, models.ServiceMailboxes, models.ServiceCalendar, models.ServiceReminders, models.ServiceContacts, models.ServicePhotos} {
			pending = pending || selected.IsEnabled(service) != self.settings.RunningServices.IsEnabled(service)
		}
	}
	agentSettings := self.config.Current().Agent
	return &ServiceCapabilities{
		HasModelProvider:     len(agentSettings.Providers) > 0 && agentSettings.Models.Default != "",
		IsMailRoutingEnabled: self.isServiceEnabled(models.ServiceMailRouting), IsMailboxEnabled: self.isServiceEnabled(models.ServiceMailboxes),
		IsCalendarEnabled: self.isServiceEnabled(models.ServiceCalendar), IsRemindersEnabled: self.isServiceEnabled(models.ServiceReminders),
		IsContactsEnabled: self.isServiceEnabled(models.ServiceContacts), IsPhotosEnabled: self.isServiceEnabled(models.ServicePhotos), IsPhotosChosen: selected.Photos.IsChosenOn(), IsAssistantEnabled: self.config.Current().Agent.Enabled && self.settings != nil && self.agentWorker() != nil,
		HasPendingServiceRestart: pending, HasCompletedSetup: selected.HasCompletedSetup || (selected.MailRouting.IsEnabled == nil && selected.Mailboxes.IsEnabled == nil && selected.Calendar.IsEnabled == nil && selected.Reminders.IsEnabled == nil && selected.Contacts.IsEnabled == nil && selected.Photos.IsEnabled == nil),
	}
}

// serviceOperations assigns requirements by the public operation interfaces.
// Keeping complete interfaces here makes a new operation inherit its service.
func serviceOperations() map[string]models.Service {
	operations := map[string]models.Service{}
	for _, group := range []struct {
		service    models.Service
		interfaces []reflect.Type
	}{
		{models.ServiceMailRouting, []reflect.Type{reflect.TypeOf((*DomainQuery)(nil)).Elem(), reflect.TypeOf((*DomainMutation)(nil)).Elem(), reflect.TypeOf((*AliasQuery)(nil)).Elem(), reflect.TypeOf((*AliasMutation)(nil)).Elem(), reflect.TypeOf((*CredentialQuery)(nil)).Elem(), reflect.TypeOf((*CredentialMutation)(nil)).Elem(), reflect.TypeOf((*SendQuery)(nil)).Elem(), reflect.TypeOf((*SendMutation)(nil)).Elem(), reflect.TypeOf((*MailQuery)(nil)).Elem(), reflect.TypeOf((*MailMutation)(nil)).Elem(), reflect.TypeOf((*ContentQuery)(nil)).Elem(), reflect.TypeOf((*DeliveryQuery)(nil)).Elem(), reflect.TypeOf((*DeliveryMutation)(nil)).Elem(), reflect.TypeOf((*ReportQuery)(nil)).Elem(), reflect.TypeOf((*ReportMutation)(nil)).Elem(), reflect.TypeOf((*LayoutQuery)(nil)).Elem(), reflect.TypeOf((*LayoutMutation)(nil)).Elem(), reflect.TypeOf((*TemplateQuery)(nil)).Elem(), reflect.TypeOf((*TemplateMutation)(nil)).Elem(), reflect.TypeOf((*SpamQuery)(nil)).Elem(), reflect.TypeOf((*SpamMutation)(nil)).Elem()}},
		{models.ServiceMailboxes, []reflect.Type{reflect.TypeOf((*MailboxQuery)(nil)).Elem(), reflect.TypeOf((*MailboxMutation)(nil)).Elem(), reflect.TypeOf((*MailboxComposeQuery)(nil)).Elem(), reflect.TypeOf((*MailboxComposeMutation)(nil)).Elem(), reflect.TypeOf((*MailboxRulesQuery)(nil)).Elem(), reflect.TypeOf((*MailboxAppPasswordQuery)(nil)).Elem(), reflect.TypeOf((*MailboxAppPasswordMutation)(nil)).Elem(), reflect.TypeOf((*MailboxSetupProfileMutation)(nil)).Elem(), reflect.TypeOf((*MailProgramQuery)(nil)).Elem(), reflect.TypeOf((*MailboxDirectoryQuery)(nil)).Elem(), reflect.TypeOf((*NoteQuery)(nil)).Elem(), reflect.TypeOf((*NoteMutation)(nil)).Elem(), reflect.TypeOf((*CalendarInvitationQuery)(nil)).Elem(), reflect.TypeOf((*CalendarInvitationMutation)(nil)).Elem()}},
		{models.ServiceContacts, []reflect.Type{reflect.TypeOf((*AddressBookQuery)(nil)).Elem(), reflect.TypeOf((*AddressBookMutation)(nil)).Elem()}},
		{models.ServicePhotos, []reflect.Type{reflect.TypeOf((*PhotoQuery)(nil)).Elem(), reflect.TypeOf((*PhotoMutation)(nil)).Elem()}},
		{models.ServiceCalendar, []reflect.Type{reflect.TypeOf((*CalendarQuery)(nil)).Elem(), reflect.TypeOf((*CalendarMutation)(nil)).Elem()}},
		{models.ServiceReminders, []reflect.Type{reflect.TypeOf((*ReminderQuery)(nil)).Elem(), reflect.TypeOf((*ReminderMutation)(nil)).Elem()}},
	} {
		for _, operationInterface := range group.interfaces {
			for index := 0; index < operationInterface.NumMethod(); index++ {
				operations[operationInterface.Method(index).Name] = group.service
			}
		}
	}
	// Metadata serves both event calendars and reminders; check their kind inside.
	delete(operations, "ListCalendars")
	delete(operations, "SaveCalendar")
	return operations
}

func (self *graph) wrapServiceOperations() {
	for operationName, service := range serviceOperations() {
		for _, root := range []*graphql.Object{self.schema.QueryType(), self.schema.MutationType()} {
			field := root.Fields()[operationName]
			if field == nil {
				continue
			}
			resolve := field.Resolve
			field.Resolve = func(parameters graphql.ResolveParams) (interface{}, error) {
				if _, err := self.requireSignedIn(parameters.Context); err != nil {
					return nil, err
				}
				if err := self.requireService(service); err != nil {
					return nil, err
				}
				return resolve(parameters)
			}
		}
	}
}
