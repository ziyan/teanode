package cmd

import (
	"strings"
	"testing"
	"time"
)

// A span reaches back from now; anything else, a day included, is refused
// with the forms it takes.
func TestFinanceDayBack(test *testing.T) {
	test.Parallel()
	now := time.Date(2026, time.March, 31, 12, 0, 0, 0, time.UTC)
	for span, wanted := range map[string]string{
		"30d": "2026-03-01", "2w": "2026-03-17", "1m": "2026-03-03", "1y": "2025-03-31",
	} {
		have, err := dayBack(span, now)
		if err != nil || have != wanted {
			test.Errorf("%s: %q %v, not %q", span, have, err, wanted)
		}
	}
	for _, refused := range []string{"", "d", "thirty days", "-3d", "3x", "2026-01-15", "2026-01"} {
		_, err := dayBack(refused, now)
		if err == nil {
			test.Errorf("%q was taken as a span", refused)
			continue
		}
		if !strings.Contains(err.Error(), "30d, 12w, 6m or 1y") {
			test.Errorf("%q: the refusal does not give the forms: %s", refused, err)
		}
	}
}

// A month is its first and last day, February's last day included, and
// anything that is not a month is refused with the form it takes.
func TestFinanceMonthDays(test *testing.T) {
	test.Parallel()
	for month, wanted := range map[string][2]string{
		"2026-09": {"2026-09-01", "2026-09-30"},
		"2028-02": {"2028-02-01", "2028-02-29"},
		"2026-12": {"2026-12-01", "2026-12-31"},
	} {
		firstDay, lastDay, err := monthDays(month)
		if err != nil || firstDay != wanted[0] || lastDay != wanted[1] {
			test.Errorf("%s: %s to %s %v, not %s to %s", month, firstDay, lastDay, err, wanted[0], wanted[1])
		}
	}
	for _, refused := range []string{"", "2026-13", "2026-09-01", "September"} {
		if _, _, err := monthDays(refused); err == nil || !strings.Contains(err.Error(), "2026-09") {
			test.Errorf("%q was taken as a month, or refused without the form: %v", refused, err)
		}
	}
}
