package apigraph

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	calendarapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/calendar"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeCalendar() {
	self.CalendarResolver = &calendarapi.CalendarResolver{
		Database: self.database, Locator: self.locator, Mailer: self.mailer,
		RequireCircleAdmin: self.requireCircleAdmin, RequireItems: self.requireItems,
		RequireCalendarPerson: self.requireCalendarPerson, CalendarProposal: self.calendarProposal,
		RequireService: self.requireService, IsServiceEnabled: self.isServiceEnabled, TellAboutShare: self.tellAboutShare,
	}
}

// requireCalendarPerson is the caller, if they may keep a calendar.
func (self *graph) requireCalendarPerson(ctx context.Context) (*api.Principal, error) {
	if !self.isServiceEnabled(models.ServiceCalendar) && !self.isServiceEnabled(models.ServiceReminders) {
		return nil, &models.ServiceUnavailableError{Service: models.ServiceCalendar}
	}
	principal, err := self.requirePermission(ctx, models.PermissionCalendarUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotLoggedIn
	}
	return principal, nil
}

type AnswerMailInvitationArguments = calendarapi.AnswerMailInvitationArguments
type CalendarAttendee = calendarapi.CalendarAttendee
type CalendarBusyPeriod = calendarapi.CalendarBusyPeriod
type CalendarEventArguments = calendarapi.CalendarEventArguments
type CalendarEventView = calendarapi.CalendarEventView
type CalendarFreeBusyView = calendarapi.CalendarFreeBusyView
type CalendarInvitationMutation = calendarapi.CalendarInvitationMutation
type CalendarInvitationQuery = calendarapi.CalendarInvitationQuery
type CalendarMutation = calendarapi.CalendarMutation
type CalendarQuery = calendarapi.CalendarQuery
type CalendarRequestArguments = calendarapi.CalendarRequestArguments
type CalendarRequestView = calendarapi.CalendarRequestView
type CalendarShareView = calendarapi.CalendarShareView
type CalendarView = calendarapi.CalendarView
type CreateCircleCalendarArguments = calendarapi.CreateCircleCalendarArguments
type DeleteCalendarEventArguments = calendarapi.DeleteCalendarEventArguments
type DeleteCircleCalendarArguments = calendarapi.DeleteCircleCalendarArguments
type ListCalendarEventsArguments = calendarapi.ListCalendarEventsArguments
type ListCalendarFreeBusyArguments = calendarapi.ListCalendarFreeBusyArguments
type ListCalendarSharesArguments = calendarapi.ListCalendarSharesArguments
type MailInvitationArguments = calendarapi.MailInvitationArguments
type MailInvitationView = calendarapi.MailInvitationView
type SaveCalendarArguments = calendarapi.SaveCalendarArguments
type SaveCalendarEventArguments = calendarapi.SaveCalendarEventArguments
type ShareCalendarArguments = calendarapi.ShareCalendarArguments
type UnshareCalendarArguments = calendarapi.UnshareCalendarArguments
