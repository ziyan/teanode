package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/models"
)

// OwnCalendar is the caller's own, made by the server if they have never had
// one. Everything here works on one calendar, because a person has one; their
// reminders list beside it is teanode reminder's, and the calendars shared with
// them or kept by a circle are reached by name (--owner) rather than by
// being the first one listed.
func OwnCalendar(ctx context.Context, connection *client.Client) (*client.Calendar, error) {
	calendars, err := client.ListCalendars(ctx, connection)
	if err != nil {
		return nil, err
	}
	for _, found := range calendars {
		if found.CalendarKind != string(models.CalendarReminders) && found.IsOwn() {
			return found, nil
		}
	}
	return nil, fmt.Errorf("this account has no calendar")
}

// CalendarZone is the zone to read a written time in: the calendar's own, and
// otherwise this machine's, which is where the person typing is.
func CalendarZone(kept *client.Calendar) *time.Location {
	if kept != nil && strings.TrimSpace(kept.Timezone) != "" {
		if loaded, err := time.LoadLocation(kept.Timezone); err == nil {
			return loaded
		}
	}
	return time.Local
}

// MomentIn reads a time somebody typed. A moment carrying its own offset is
// taken as it stands; anything else is a wall-clock time where they are.
func MomentIn(value string, where *time.Location) (time.Time, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, fmt.Errorf("no time given")
	}
	if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return parsed, nil
	}
	for _, shape := range []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02"} {
		if parsed, err := time.ParseInLocation(shape, trimmed, where); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q is not a time: write it as YYYY-MM-DDTHH:MM", trimmed)
}
