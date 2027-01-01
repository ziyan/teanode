package graphaccess

import "github.com/ziyan/teanode/internal/models"

func CalendarService(kind models.CalendarKind) models.Service {
	if kind == models.CalendarReminders {
		return models.ServiceReminders
	}
	return models.ServiceCalendar
}
