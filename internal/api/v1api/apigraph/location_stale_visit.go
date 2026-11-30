package apigraph

import (
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/place"
	"github.com/ziyan/teanode/internal/travel"
)

// stalePositionPageSize is how many positions endOpenVisitLeftByPositions reads
// at a time, so a visit open for days is not read whole.
const stalePositionPageSize = 5000

// endOpenVisitLeftByPositions ends the person's visit that has no departure
// when the positions measured since its arrival show they left the place, and
// returns the visit it ended, or nil. A phone that was on a flight, or whose
// app was killed, never sends the departure, and the visit would stay open
// for ever.
//
// A position counts only when its accuracy is one travel uses
// (travel.MaximumAccuracyMeters), so a cell tower fix a kilometer off ends
// nothing. The first position clearly outside the place (place.IsClearlyOutside)
// decides; the visit ends at the measured time of the last usable position
// inside the place before it, or at that of the outside one when there is no
// position inside after the arrival. Positions are read in the order they were
// measured, not the order they arrived, so the same positions in any order or
// batches give the same time, and a visit that already has a departure is not
// touched.
//
// The positions of one report are all stored before the check, so any order
// within a report gives the same time. A position measured earlier that
// arrives in a later report, after the visit was ended, does not move the
// departure: a stored departure is not told apart from a reported one.
//
// The latest usable position decides first whether to read at all: while the
// person is at the place, each report costs one read.
func endOpenVisitLeftByPositions(tx db.Transaction, userId string) (*models.PlaceVisit, error) {
	visit, err := tx.GetOpenPlaceVisit(userId)
	if err != nil || visit == nil || visit.ArrivedAt == nil {
		return nil, err
	}
	latest, err := tx.GetLatestLocationPoint(userId)
	if err != nil || latest == nil {
		return nil, err
	}
	if !latest.MeasuredAt.After(*visit.ArrivedAt) {
		return nil, nil
	}
	if latest.AccuracyMeters <= travel.MaximumAccuracyMeters && !place.IsClearlyOutside(visit, latest) {
		return nil, nil
	}
	var lastInsideAt *time.Time
	from, until := *visit.ArrivedAt, latest.MeasuredAt.Add(time.Second)
	for from.Before(until) {
		points, err := tx.ListLocationPoints(userId, from, until, stalePositionPageSize)
		if err != nil {
			return nil, err
		}
		for _, point := range points {
			if point.AccuracyMeters > travel.MaximumAccuracyMeters {
				continue
			}
			if !place.IsClearlyOutside(visit, point) {
				measuredAt := point.MeasuredAt
				lastInsideAt = &measuredAt
				continue
			}
			departedAt := point.MeasuredAt
			if lastInsideAt != nil {
				departedAt = *lastInsideAt
			}
			return tx.EndOpenPlaceVisit(userId, departedAt)
		}
		if len(points) < stalePositionPageSize {
			break
		}
		from = points[len(points)-1].MeasuredAt.Add(time.Microsecond)
	}
	return nil, nil
}
