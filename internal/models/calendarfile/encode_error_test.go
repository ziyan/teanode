package calendarfile_test

import (
	"testing"

	"github.com/ziyan/teanode/internal/models/calendarfile"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestEncodeKeepsTheOldVisibleErrorText(t *testing.T) {
	_, err := calendarfile.Encode(nil)
	if err == nil {
		t.Fatal("a nil calendar was encoded")
	}
	if got := err.Error(); got != "calendarfile: calendar: there is nothing to write" {
		t.Fatalf("error text = %q", got)
	}
	if got := errorprefix.ForPerson(err); got != "calendar: there is nothing to write" {
		t.Fatalf("visible error text = %q", got)
	}
}
