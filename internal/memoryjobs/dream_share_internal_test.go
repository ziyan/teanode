package memoryjobs

import (
	"context"
	"testing"
	"time"
)

// The reading's share of a night ends partway to the night's deadline, and
// a night with no deadline is not cut.
func TestShareOfNightEndsPartwayToTheDeadline(t *testing.T) {
	t.Parallel()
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

// Each phase that asks a model has an equal part of what is left when it
// starts, so time one leaves goes to the next; one that asks none runs even
// when the night is out.
func TestDreamPhasesShareWhatIsLeft(t *testing.T) {
	t.Parallel()
	night, stopNight := context.WithTimeout(context.Background(), 60*time.Minute)
	defer stopNight()
	var shares []time.Duration
	measure := func(ctx context.Context) {
		deadline, _ := ctx.Deadline()
		shares = append(shares, time.Until(deadline))
	}
	isQuickRun := false
	runDreamPhases(night, []dreamPhase{
		{run: measure},
		{isWithoutModel: true, run: func(ctx context.Context) { isQuickRun = ctx.Err() == nil }},
		{run: measure},
		{run: measure},
	})
	if len(shares) != 3 || !isQuickRun {
		t.Fatalf("shares %v, quick phase run %v", shares, isQuickRun)
	}
	// Nothing used its time, so each has a larger part than the one before:
	// a third, a half, then all of the hour.
	for index, want := range []time.Duration{20 * time.Minute, 30 * time.Minute, 60 * time.Minute} {
		if shares[index] < want-time.Minute || shares[index] > want {
			t.Errorf("phase %d had %s, want about %s", index, shares[index], want)
		}
	}

	over, stopOver := context.WithTimeout(context.Background(), time.Nanosecond)
	defer stopOver()
	time.Sleep(time.Millisecond)
	isQuickRun = false
	runDreamPhases(over, []dreamPhase{{isWithoutModel: true, run: func(ctx context.Context) { isQuickRun = ctx.Err() == nil }}})
	if !isQuickRun {
		t.Error("a phase that asks no model did not run after the night was out")
	}
}
