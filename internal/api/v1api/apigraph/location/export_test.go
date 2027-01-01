package location

import (
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/util/ratelimit"
)

func (self *LocationResolver) TestLocationResolver() *LocationResolver { return self }

func (self *LocationResolver) Subscribe(database db.Database, viewerUserId string) (<-chan db.LocationEvent, func(), error) {
	return self.locationEvents.subscribe(database, viewerUserId)
}

func (self *LocationResolver) HasListeners() bool {
	hub := &self.locationEvents
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	return hub.cancel != nil || len(hub.subscribers) != 0
}

func (self *LocationResolver) ResetLimits() {
	self.locationLimits()
	self.locationLimitsValue = newLocationRateLimits()
}

func (self *LocationResolver) AvailablePlaces(userId string) int64 {
	return self.locationLimits().newPlaces.For(userId).Available()
}

func (self *LocationResolver) SetMapRate(rate float64) {
	self.mapLimitsOnce.Do(func() { self.mapLimitsValue = newMapLimits(rate) })
}

func (self *LocationResolver) MapLimits() *ratelimit.Registry { return self.mapLimits() }

type VisitNotice = visitNotice
type StoredVisit = storedVisit
type LocationPauseSet = locationPauseSet

const NewPlacesPerMinute = newPlacesPerMinute
const MapRequestsPerMinute = mapRequestsPerMinute
const MapResponseMostBytes = mapResponseMostBytes
const LocationEventSubscriptionsMost = locationEventSubscriptionsMost

var VisitNoticeDueAt = visitNoticeDueAt
var TellDeparturesWhenTheyEnded = tellDeparturesWhenTheyEnded
var ReadUnseenDepartures = readUnseenDepartures
var EndOpenVisitLeftByPositions = endOpenVisitLeftByPositions
var PutReportedVisit = (*LocationResolver).putReportedVisit
var ClipVisit = locationPauseSet.clipVisit
var Filter = (*unseenDepartures).filter
