package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// DateRange reads --from, --to, --since and --month into days, "2006-01-02".
// A month is the shorthand the finance tool takes too, so a range asked
// for either way means the same days.
func DateRange(command *cli.Command) (string, string, error) {
	from, to := strings.TrimSpace(command.String("from")), strings.TrimSpace(command.String("to"))
	since := strings.TrimSpace(command.String("since"))
	if month := strings.TrimSpace(command.String("month")); month != "" {
		if from != "" || to != "" || since != "" {
			return "", "", usage("give --month, or --from, --to and --since, not both")
		}
		return monthDays(month)
	}
	if since == "" {
		return from, to, nil
	}
	if from != "" {
		return "", "", usage("give --from or --since, not both")
	}
	day, err := dayBack(since, time.Now())
	if err != nil {
		return "", "", err
	}
	return day, to, nil
}

// monthDays is the first and last day of a month given as "2006-01".
func monthDays(month string) (string, string, error) {
	firstDay, err := time.Parse("2006-01", month)
	if err != nil {
		return "", "", usage(fmt.Sprintf("--month %q is not a month; give it as 2026-09", month))
	}
	return firstDay.Format(time.DateOnly), firstDay.AddDate(0, 1, -1).Format(time.DateOnly), nil
}

// dayBack is the day a span such as 30d, 12w, 6m or 1y reaches back from
// now. Anything else is refused, a day included: taken as a span, a day
// once gave a range of one day with nothing said.
func dayBack(span string, now time.Time) (string, error) {
	if _, err := time.Parse(time.DateOnly, span); err == nil {
		return "", usage(fmt.Sprintf("--since takes a span back from today, as 30d, 12w, 6m or 1y; for a range from the day %s give --from %s", span, span))
	}
	if len(span) >= 2 {
		count, err := strconv.Atoi(span[:len(span)-1])
		if err == nil && count >= 0 {
			switch span[len(span)-1] {
			case 'd':
				return now.AddDate(0, 0, -count).Format(time.DateOnly), nil
			case 'w':
				return now.AddDate(0, 0, -7*count).Format(time.DateOnly), nil
			case 'm':
				return now.AddDate(0, -count, 0).Format(time.DateOnly), nil
			case 'y':
				return now.AddDate(-count, 0, 0).Format(time.DateOnly), nil
			}
		}
	}
	return "", usage(fmt.Sprintf("--since %q is not a span; give days, weeks, months or years back from today, as 30d, 12w, 6m or 1y", span))
}

// ParseSince reads a date, timestamp or duration for a --since filter.
func ParseSince(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02", time.RFC3339} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return &parsed, nil
		}
	}
	if duration, err := time.ParseDuration(value); err == nil {
		since := time.Now().Add(-duration)
		return &since, nil
	}
	return nil, fmt.Errorf("%q is not a date like 2026-09-01 or a duration like 72h", value)
}
