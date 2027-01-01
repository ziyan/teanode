package contacts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The item limit is 3 by default, at most 10, and the card says when a section
// has more.
func TestPersonCardItemLimit(test *testing.T) {
	test.Parallel()
	for asked, want := range map[int]int{-1: 3, 0: 3, 1: 1, 7: 7, 10: 10, 11: 10, 500: 10} {
		if got := personCardItemLimitOf(asked); got != want {
			test.Errorf("itemLimit %d is %d, not %d", asked, got, want)
		}
	}
}

// A section that fails, panics or does not answer in time is reported alone:
// the read stops waiting at its time, and what it reads late is not used.
func TestAPersonCardSectionThatIsSlowOrBrokenFailsAlone(test *testing.T) {
	section, err := readPersonCardSection(context.Background(), time.Second, func(context.Context) (*string, error) {
		answer := "read"
		return &answer, nil
	})
	if err != nil || section == nil || *section != "read" {
		test.Fatalf("a section that answers: %v %v", section, err)
	}

	released := make(chan struct{})
	defer close(released)
	startedAt := time.Now()
	section, err = readPersonCardSection(context.Background(), 100*time.Millisecond, func(ctx context.Context) (*string, error) {
		// One that ignores its context, as a query that does not stop might.
		<-released
		late := "late"
		return &late, nil
	})
	if section != nil || !errors.Is(err, context.DeadlineExceeded) || time.Since(startedAt) > 2*time.Second {
		test.Errorf("a section out of time: %v %v after %s", section, err, time.Since(startedAt))
	}

	if section, err = readPersonCardSection(context.Background(), time.Second, func(context.Context) (*string, error) {
		return nil, errorprefix.New("contacts: the query failed")
	}); section != nil || err == nil {
		test.Errorf("a section that fails: %v %v", section, err)
	}
	if section, err = readPersonCardSection(context.Background(), time.Second, func(context.Context) (*string, error) {
		panic("apigraph: something broke")
	}); section != nil || err == nil || !strings.Contains(err.Error(), "something broke") {
		test.Errorf("a section that panics: %v %v", section, err)
	}
}

// Today is the caller's day, from midnight to midnight in their time zone,
// whatever the server's is.
func TestPersonCardDayIsTheCallersDay(test *testing.T) {
	test.Parallel()
	now := time.Date(2026, time.March, 10, 23, 30, 0, 0, time.UTC)
	for name, expected := range map[string][2]string{
		"UTC":                {"2026-03-10T00:00:00Z", "2026-03-11T00:00:00Z"},
		"Pacific/Kiritimati": {"2026-03-11T00:00:00+14:00", "2026-03-12T00:00:00+14:00"},
		"Pacific/Pago_Pago":  {"2026-03-10T00:00:00-11:00", "2026-03-11T00:00:00-11:00"},
	} {
		location, err := time.LoadLocation(name)
		if err != nil {
			test.Fatal(err)
		}
		start, end := personCardDay(now, location)
		if start.Format(time.RFC3339) != expected[0] || end.Format(time.RFC3339) != expected[1] {
			test.Errorf("%s: %s to %s, want %v", name, start.Format(time.RFC3339), end.Format(time.RFC3339), expected)
		}
	}
}

// laterOf is the later of two times.
