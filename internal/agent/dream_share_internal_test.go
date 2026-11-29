package agent

import (
	"context"
	"testing"
	"time"
)

// The reading's share of a night ends partway to the night's deadline, and
// a night with no deadline is not cut.
func TestShareOfNightEndsPartwayToTheDeadline(t *testing.T) {
	night, stopNight := context.WithTimeout(context.Background(), 40*time.Minute)
	defer stopNight()
	reading, stopReading := shareOfNight(night, dreamReadingShare)
	defer stopReading()
	deadline, hasDeadline := reading.Deadline()
	if !hasDeadline {
		t.Fatal("the reading's share has no deadline")
	}
	if left := time.Until(deadline); left < 19*time.Minute || left > 20*time.Minute {
		t.Errorf("the reading has %s of a 40 minute night, want about 20 minutes", left)
	}

	whole, stopWhole := shareOfNight(night, 1)
	defer stopWhole()
	if deadline, _ := whole.Deadline(); time.Until(deadline) < 39*time.Minute {
		t.Errorf("the whole of the night left is %s, want about 40 minutes", time.Until(deadline))
	}

	open, stopOpen := shareOfNight(context.Background(), dreamReadingShare)
	defer stopOpen()
	if _, hasDeadline := open.Deadline(); hasDeadline {
		t.Error("a night with no deadline was given one")
	}
}
