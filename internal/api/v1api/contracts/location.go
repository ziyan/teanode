package contracts

import (
	"time"

	"github.com/ziyan/teanode/internal/models"
)

// PlaceView is a place with a name and a radius, belonging to one person.
type PlaceView struct {
	ID     string `json:"id"`
	UserID string `json:"userId"`

	// PlaceName is the caller's own name for it if they gave one, otherwise
	// OpenStreetMap's, otherwise the street address, otherwise the city.
	PlaceName       string `json:"placeName"`
	IsNamedByPerson bool   `json:"isNamedByPerson"`

	// PlaceLabel is empty, or home, work, school, family or gym.
	PlaceLabel string `json:"placeLabel"`

	LatitudeDegrees  float64 `json:"latitudeDegrees"`
	LongitudeDegrees float64 `json:"longitudeDegrees"`
	RadiusMeters     float64 `json:"radiusMeters"`

	// What OpenStreetMap knows about the place. OSMType is empty and OSMID
	// null when it knows no object there.
	OSMType     string `json:"osmType"`
	OSMID       *int64 `json:"osmId"`
	OSMName     string `json:"osmName"`
	OSMCategory string `json:"osmCategory"`
	AddressText string `json:"addressText"`

	// IsAddressTyped says AddressText is one the person typed: moving the
	// place keeps it and OpenStreetMap does not replace it.
	IsAddressTyped bool `json:"isAddressTyped"`

	// VisitCount and LastVisitAt are filled in where a place is listed or
	// saved, and are zero and null where it is shown as part of a visit.
	VisitCount  int        `json:"visitCount"`
	LastVisitAt *time.Time `json:"lastVisitAt"`

	// NamingErrorMessage says why OpenStreetMap could not be asked about the
	// place the last time it was tried, empty when it has not failed.
	NamingErrorMessage string `json:"namingErrorMessage"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// LocationView is where a person is.
type LocationView struct {
	// The person.
	UserID           string  `json:"userId"`
	Username         string  `json:"username"`
	Name             string  `json:"name"`
	AvatarURL        *string `json:"avatarUrl"`
	AvatarColorIndex int     `json:"avatarColorIndex"`

	// ShareLevel is owner for the caller's own location, otherwise how much
	// of it the caller sees: current or history, or empty for nothing, when
	// the caller shares nothing back. Never more than GrantedShareLevel.
	ShareLevel string `json:"shareLevel"`

	// GrantedShareLevel is owner for the caller's own location, otherwise the
	// highest level the person's shares give the caller, before what the
	// caller shares back is counted.
	GrantedShareLevel string `json:"grantedShareLevel"`

	// LatestPoint is the newest position reported, null when there is none.
	LatestPoint *LocationPointView `json:"latestPoint"`

	// OpenVisit is the visit in progress, null when there is none.
	OpenVisit *PlaceVisitView `json:"openVisit"`

	// Pause is the pause in effect, null when the person is not paused. For
	// anybody but the person themselves a pause hides LatestPoint and
	// OpenVisit: they are null while it lasts.
	Pause *LocationPauseView `json:"pause"`

	// NotificationMute is the caller's mute of this person's arrivals and
	// departures, null when the caller is told of them. Always null on the
	// caller's own location.
	NotificationMute *LocationNotificationMuteView `json:"notificationMute"`
}

// PlaceVisitView is one visit at a place.
type PlaceVisitView struct {
	ID    string     `json:"id"`
	Place *PlaceView `json:"place"`

	// ArrivedAt is null for a visit whose arrival the phone did not see.
	// DepartedAt is null while the person is still there.
	ArrivedAt  *time.Time `json:"arrivedAt"`
	DepartedAt *time.Time `json:"departedAt"`

	// DurationSeconds is how long the visit lasted, null until it has both an
	// arrival and a departure.
	DurationSeconds *int `json:"durationSeconds"`

	LatitudeDegrees  float64 `json:"latitudeDegrees"`
	LongitudeDegrees float64 `json:"longitudeDegrees"`
	AccuracyMeters   float64 `json:"accuracyMeters"`

	// VisitSource is visit, region, check_in or browser.
	VisitSource string `json:"visitSource"`

	// PhotoCount is how many of the caller's own library photos were taken
	// during the visit, and Photos the first visitPhotoPreviewCount of them,
	// earliest first. Both are null unless the visits are the caller's own
	// and the caller may use Photos, and for a visit with no arrival.
	PhotoCount *int             `json:"photoCount"`
	Photos     *[]*models.Photo `json:"photos"`

	// PhotosTakenBefore is when the photos counted end: the departure, the
	// person's latest position for a visit they left without a departure
	// being seen, or the time of the answer for a visit still going. A
	// window opened on Photos ends there, so it holds the photos counted.
	// Null when PhotoCount is.
	PhotosTakenBefore *time.Time `json:"photosTakenBefore"`
}

type ListLocationVisitsArguments struct {
	// UserID is whose visits; empty is the caller's own.
	UserID string `json:"userId" graphapi:"nullable"`

	// From and Until keep the visits that overlap the range.
	From  *time.Time `json:"from" graphapi:"nullable"`
	Until *time.Time `json:"until" graphapi:"nullable"`

	// PlaceID keeps the visits at one place, PlaceLabel the visits at places
	// with a label.
	PlaceID    string `json:"placeId" graphapi:"nullable"`
	PlaceLabel string `json:"placeLabel" graphapi:"nullable"`

	Offset     *int `json:"offset" graphapi:"nullable"`
	LimitCount *int `json:"limitCount" graphapi:"nullable"`
}

// PlaceVisitPageView is a page of visits.
type PlaceVisitPageView struct {
	PlaceVisits []*PlaceVisitView `json:"placeVisits"`

	// NextOffset is the offset that reads on, null when this is the last page.
	NextOffset *int `json:"nextOffset"`
}

// LocationPointView is one position a phone or browser reported.
type LocationPointView struct {
	LatitudeDegrees      float64   `json:"latitudeDegrees"`
	LongitudeDegrees     float64   `json:"longitudeDegrees"`
	AccuracyMeters       float64   `json:"accuracyMeters"`
	AltitudeMeters       *float64  `json:"altitudeMeters"`
	SpeedMetersPerSecond *float64  `json:"speedMetersPerSecond"`
	CourseDegrees        *float64  `json:"courseDegrees"`
	MeasuredAt           time.Time `json:"measuredAt"`

	// LocationSource is phone or browser.
	LocationSource string `json:"locationSource"`
}

// LocationPauseView is a time during which a person's location is not
// recorded.
type LocationPauseView struct {
	ID string `json:"id"`

	// StartedAt is when it began. EndedAt is when it ends by itself, null for
	// a pause that lasts until the person resumes.
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt"`
}

// LocationNotificationMuteView is the caller's mute of one person's arrivals
// and departures.
type LocationNotificationMuteView struct {
	// MutedUntil is when the mute ends by itself, null for one that lasts
	// until the caller unmutes.
	MutedUntil *time.Time `json:"mutedUntil"`
}

// LocationReach is whose location a call is about, and what the caller may do
// with it.
type LocationReach struct {
	User *models.User

	// ShareLevel is owner for the caller's own location, otherwise the
	// highest level any share gives the caller.
	ShareLevel models.LocationShareLevel
}
