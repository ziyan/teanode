package calendar

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	calendarcommands "github.com/ziyan/teanode/internal/calendar/commands"
	"github.com/ziyan/teanode/internal/models"
)

// CalendarRequestArguments identifies completion without resending event content.
type CalendarRequestArguments struct {
	RequestID string `json:"requestId"`
}

// CalendarRequestView survives deletion of the event and calendar.
type CalendarRequestView struct {
	RequestID   string    `json:"requestId"`
	CalendarID  string    `json:"calendarId"`
	ObjectID    string    `json:"objectId"`
	Operation   string    `json:"operation"`
	CompletedAt time.Time `json:"completedAt"`
	IsMissing   bool      `json:"isMissing"`
}

// GetCalendarRequest returns only this account's receipt and current existence.
// An absent receipt can mean the original request has not committed yet.
func (self *CalendarResolver) GetCalendarRequest(ctx context.Context, arguments CalendarRequestArguments) (*CalendarRequestView, error) {
	principal, err := self.RequireCalendarPerson(ctx)
	if err != nil {
		return nil, err
	}
	receipt, err := api.ContextTransaction(ctx).GetCalendarRequest(principal.User.ID, arguments.RequestID)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	if receipt == nil {
		return nil, nil
	}
	if receipt.Operation == "answer" {
		if _, err := graphaccess.RequirePermission(ctx, models.PermissionMailRead); err != nil {
			return nil, err
		}
	}
	if receipt.IsMailWriteRequired {
		if _, err := graphaccess.RequirePermission(ctx, models.PermissionMailWrite); err != nil {
			return nil, err
		}
	}
	if receipt.IsMailSendRequired {
		if _, err := graphaccess.RequirePermission(ctx, models.PermissionMailSend); err != nil {
			return nil, err
		}
	}
	object, err := api.ContextTransaction(ctx).GetCalendarObject(receipt.CalendarID, receipt.ObjectID)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	return &CalendarRequestView{RequestID: receipt.RequestID, CalendarID: receipt.CalendarID, ObjectID: receipt.ObjectID, Operation: receipt.Operation, CompletedAt: receipt.CompletedAt, IsMissing: object == nil}, nil
}

// CancelCalendarRequest prevents a not-yet-completed request from committing.
// A non-nil result means the original change already completed; it is not undone.
func (self *CalendarResolver) CancelCalendarRequest(ctx context.Context, arguments CalendarRequestArguments) (*CalendarRequestView, error) {
	principal, err := self.RequireCalendarPerson(ctx)
	if err != nil {
		return nil, err
	}
	receipt, err := calendarcommands.New(api.ContextTransaction(ctx)).CancelRequest(ctx, principal, arguments.RequestID)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	if receipt == nil {
		return nil, nil
	}
	return self.GetCalendarRequest(ctx, arguments)
}
