package calendar

import (
	"strings"
	"testing"
	"time"
)

// Two people's busy times are taken out of the day together, and one person
// asking alone gets the answer the single-person path always gave.
func TestFreeByDayUsesEveryonesBusyTimes(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 9, 14, 0, 0, 0, 0, time.UTC)
	ada := []Occurrence{{StartsAt: dayAt(10, 0), EndsAt: dayAt(11, 0)}}
	ben := []Occurrence{{StartsAt: dayAt(10, 30), EndsAt: dayAt(12, 0)}, {StartsAt: dayAt(15, 0), EndsAt: dayAt(16, 0)}}

	describe := func(stretches []FreeStretch) string {
		said := make([]string, 0, len(stretches))
		for _, stretch := range stretches {
			said = append(said, stretch.Day.Format("02")+" "+stretch.StartsAt.Format("15:04")+"-"+stretch.EndsAt.Format("15:04"))
		}
		return strings.Join(said, ", ")
	}
	together := describe(FreeByDay(append(append([]Occurrence{}, ada...), ben...), day, day.AddDate(0, 0, 2), 9*time.Hour, 17*time.Hour))
	if want := "14 09:00-10:00, 14 12:00-15:00, 14 16:00-17:00, 15 09:00-17:00"; together != want {
		t.Errorf("together:\n got %s\nwant %s", together, want)
	}
	alone := describe(FreeByDay(ada, day, day.AddDate(0, 0, 1), 9*time.Hour, 17*time.Hour))
	if want := "14 09:00-10:00, 14 11:00-17:00"; alone != want {
		t.Errorf("alone:\n got %s\nwant %s", alone, want)
	}
}
