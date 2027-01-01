package location_test

import (
	"fmt"
	"testing"
	"time"

	locationapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/location"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
)

// departureOfOnlyVisit is the departure of the only visit as stored, nil while open.
func (self *locationWorld) departureOfOnlyVisit(t *testing.T) *time.Time {
	t.Helper()
	visits := self.visitsOf(t, self.ada)
	if len(visits) != 1 {
		t.Fatalf("one visit wanted: %v", visits)
	}
	if visits[0]["departedAt"] == nil {
		return nil
	}
	departedAt := pauseTimeOf(t, visits[0]["departedAt"])
	return &departedAt
}

func wantDeparture(t *testing.T, got *time.Time, want time.Time) {
	t.Helper()
	if got == nil || !got.Equal(want) {
		t.Errorf("the visit departs at %v, want %s", got, want)
	}
}

// A visit whose departure the phone never sent ends when positions measured
// after it are far away: at the last position inside the place before the
// first one outside, however the positions are batched or ordered.
func TestAVisitTheMapSaysWasLeftEndsAtTheLastPositionInside(t *testing.T) {
	t.Parallel()
	base := time.Now().Add(-6 * 24 * time.Hour).UTC().Truncate(time.Second)
	at := func(hours float64) string {
		return base.Add(time.Duration(hours * float64(time.Hour))).Format(time.RFC3339)
	}
	inside := func(hours float64) string { return graphtest.PointInput(10.0001, 20.0001, at(hours)) }
	far := func(hours float64) string { return graphtest.PointInput(10.0001+26, 20.0001, at(hours)) }
	wantAt := base.Add(2 * time.Hour)

	orders := map[string][][]string{
		"in order":            {{inside(1), inside(2)}, {far(50), far(60)}},
		"one batch, shuffled": {{far(60), inside(2), far(50), inside(1)}},
		"one report each":     {{inside(1)}, {inside(2)}, {far(50)}},
	}
	for name, batches := range orders {
		t.Run(name, func(t *testing.T) {
			world := newLocationWorld(t)
			world.report(t, world.ada, "", graphtest.VisitInput("stale", 10, 20, at(0), ""))
			for _, batch := range batches {
				points := ""
				for index, point := range batch {
					if index > 0 {
						points += ","
					}
					points += point
				}
				world.report(t, world.ada, points, "")
			}
			wantDeparture(t, world.departureOfOnlyVisit(t), wantAt)

			// Again, and a position inside afterwards: a closed visit stays.
			world.report(t, world.ada, far(70)+","+inside(3), "")
			wantDeparture(t, world.departureOfOnlyVisit(t), wantAt)
		})
	}
}

// With no position inside the place after the arrival, the visit ends at the
// first position outside.
func TestAVisitWithNoPositionInsideEndsAtTheFirstOutside(t *testing.T) {
	t.Parallel()
	world := newLocationWorld(t)
	base := time.Now().Add(-3 * 24 * time.Hour).UTC().Truncate(time.Second)
	world.report(t, world.ada, "", graphtest.VisitInput("stale", 10, 20, base.Format(time.RFC3339), ""))
	world.report(t, world.ada, graphtest.PointInput(36, 20, base.Add(30*time.Hour).Format(time.RFC3339))+","+graphtest.PointInput(36.1, 20, base.Add(40*time.Hour).Format(time.RFC3339)), "")
	wantDeparture(t, world.departureOfOnlyVisit(t), base.Add(30*time.Hour))
}

// One position far off with an accuracy no better than a cell tower, a
// position a little outside the place's circle, and a position from before
// the arrival do not end a visit.
func TestAVisitIsNotEndedByDoubtfulPositions(t *testing.T) {
	t.Parallel()
	world := newLocationWorld(t)
	base := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Second)
	at := func(minutes int) string { return base.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339) }
	world.report(t, world.ada, "", graphtest.VisitInput("stale", 10, 20, at(0), ""))
	wild := fmt.Sprintf(`{latitudeDegrees: 40, longitudeDegrees: 20, accuracyMeters: 9000, measuredAt: %q}`, at(30))
	// 75 m radius, 10 m accuracy, 25 m margin: 100 m is not clearly outside,
	// 130 m (about 0.00117 degrees of latitude) is.
	edge := graphtest.PointInput(10.0009, 20, at(40))
	before := graphtest.PointInput(40, 20, at(-10))
	world.report(t, world.ada, wild+","+edge+","+before, "")
	if departedAt := world.departureOfOnlyVisit(t); departedAt != nil {
		t.Fatalf("the visit ended at %s", departedAt)
	}
	world.report(t, world.ada, graphtest.PointInput(10.0014, 20, at(50)), "")
	wantDeparture(t, world.departureOfOnlyVisit(t), base.Add(40*time.Minute))
}

// A closed visit is never touched, and a new arrival after the far positions
// is its own visit.
func TestAClosedVisitIsLeftAlone(t *testing.T) {
	t.Parallel()
	world := newLocationWorld(t)
	base := time.Now().Add(-5 * time.Hour).UTC().Truncate(time.Second)
	closedAt := base.Add(time.Hour)
	world.report(t, world.ada, graphtest.PointInput(40, -75, base.Add(3*time.Hour).Format(time.RFC3339)), graphtest.VisitInput("done", 10, 20, base.Format(time.RFC3339), closedAt.Format(time.RFC3339)))
	wantDeparture(t, world.departureOfOnlyVisit(t), closedAt)
}

// A visit left open before this check existed is ended by the next position
// the person sends, with nothing needing a migration.
func TestAnOldOpenVisitIsEndedByTheNextPosition(t *testing.T) {
	t.Parallel()
	world := newLocationWorld(t)
	base := time.Now().Add(-4 * 24 * time.Hour).UTC().Truncate(time.Second)
	world.report(t, world.ada, graphtest.PointInput(10, 20, base.Add(time.Hour).Format(time.RFC3339)), graphtest.VisitInput("stale", 10, 20, base.Format(time.RFC3339), ""))
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		left, err := locationapi.EndOpenVisitLeftByPositions(tx, world.ada.ID)
		if err != nil || left != nil {
			t.Fatalf("nothing to end while the person is there: %v %v", left, err)
		}
	})
	world.report(t, world.ada, graphtest.PointInput(40, 20, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)), "")
	wantDeparture(t, world.departureOfOnlyVisit(t), base.Add(time.Hour))
}
