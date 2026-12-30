package calendar

import (
	"bytes"

	"github.com/emersion/go-ical"

	"github.com/ziyan/teanode/internal/models/calendarfile"
)

// Encode writes a calendar back out in the form this server stores.
func Encode(cal *ical.Calendar) ([]byte, error) { return calendarfile.Encode(cal) }

// Unfold puts a folded line back together, which is what a reader does before
// looking at it. Exported for the tests, which prove that what folding did
// can be undone.
func Unfold(encoded []byte) []byte {
	return bytes.ReplaceAll(encoded, []byte("\r\n "), nil)
}
