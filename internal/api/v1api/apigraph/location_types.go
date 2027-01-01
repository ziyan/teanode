package apigraph

import (
	"context"
	"fmt"
	"time"

	locationapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/location"
	"github.com/ziyan/teanode/internal/place"
	"github.com/ziyan/teanode/internal/web"
)

func (self *graph) initializeLocation() {
	self.LocationResolver = &locationapi.LocationResolver{
		Database: self.database, Config: self.config, PhoneNotifier: self.phoneNotifier,
		TellAboutShare: self.tellAboutShare, ReadInPhase: self.readInPhase,
		IsServiceEnabled: self.isServiceEnabled, WithFilesAndPreviews: self.withFilesAndPreviews,
		OriginOf: self.originOf, NewPlaceProvider: self.newPlaceProvider,
	}
}

func (self *graph) newPlaceProvider() (place.Provider, error) {
	configuration := self.config.Current()
	if self.placeProviderFor != nil {
		return self.placeProviderFor(configuration)
	}
	return place.ProviderFor(configuration)
}

// TellDueVisitNotices tells the arrivals and departures that waited out
// db.PassByDurationMost and are due at now, on the graph component New made.
// A function rather than a method of the graph, whose exported methods are
// the operations anybody may call.
func TellDueVisitNotices(ctx context.Context, component web.Component, now time.Time) error {
	built, isGraph := component.(*graph)
	if !isGraph {
		return fmt.Errorf("apigraph: not the graph")
	}
	return locationapi.TellDueVisitNotices(ctx, built.LocationResolver, now)
}

const TimezoneHeader = locationapi.TimezoneHeader
const LanguageHeader = locationapi.LanguageHeader

type (
	LocationQuery                        = locationapi.LocationQuery
	LocationMutation                     = locationapi.LocationMutation
	LocationSubscription                 = locationapi.LocationSubscription
	LocationView                         = locationapi.LocationView
	LocationPointView                    = locationapi.LocationPointView
	PlaceView                            = locationapi.PlaceView
	PlaceVisitView                       = locationapi.PlaceVisitView
	PlaceVisitPageView                   = locationapi.PlaceVisitPageView
	PlacePageView                        = locationapi.PlacePageView
	FoundPlaceView                       = locationapi.FoundPlaceView
	FoundPlacePageView                   = locationapi.FoundPlacePageView
	ReportLocationView                   = locationapi.ReportLocationView
	EraseLocationHistoryView             = locationapi.EraseLocationHistoryView
	GetLocationArguments                 = locationapi.GetLocationArguments
	ListLocationVisitsArguments          = locationapi.ListLocationVisitsArguments
	ListPlacesArguments                  = locationapi.ListPlacesArguments
	ReadPlaceArguments                   = locationapi.ReadPlaceArguments
	ListNearbyPlacesArguments            = locationapi.ListNearbyPlacesArguments
	SearchPlacesArguments                = locationapi.SearchPlacesArguments
	SearchAddressesArguments             = locationapi.SearchAddressesArguments
	ListLocationPointsArguments          = locationapi.ListLocationPointsArguments
	ReportLocationArguments              = locationapi.ReportLocationArguments
	ReportedActivity                     = locationapi.ReportedActivity
	ReportedPoint                        = locationapi.ReportedPoint
	ReportedVisit                        = locationapi.ReportedVisit
	SavePlaceArguments                   = locationapi.SavePlaceArguments
	ForgetPlaceArguments                 = locationapi.ForgetPlaceArguments
	ForgetPlaceVisitArguments            = locationapi.ForgetPlaceVisitArguments
	CheckInArguments                     = locationapi.CheckInArguments
	EraseLocationHistoryArguments        = locationapi.EraseLocationHistoryArguments
	LocationNotificationMuteView         = locationapi.LocationNotificationMuteView
	MuteLocationNotificationsArguments   = locationapi.MuteLocationNotificationsArguments
	UnmuteLocationNotificationsArguments = locationapi.UnmuteLocationNotificationsArguments
	LocationPauseView                    = locationapi.LocationPauseView
	PauseLocationArguments               = locationapi.PauseLocationArguments
	ListLocationPausesArguments          = locationapi.ListLocationPausesArguments
	LocationSharingLimitView             = locationapi.LocationSharingLimitView
	ReportLocationPermissionArguments    = locationapi.ReportLocationPermissionArguments
	LocationShareView                    = locationapi.LocationShareView
	LocationEventView                    = locationapi.LocationEventView
	ShareLocationArguments               = locationapi.ShareLocationArguments
	UnshareLocationArguments             = locationapi.UnshareLocationArguments
	TripView                             = locationapi.TripView
	TripLegView                          = locationapi.TripLegView
	TripPageView                         = locationapi.TripPageView
	TravelTotalView                      = locationapi.TravelTotalView
	ListTripsArguments                   = locationapi.ListTripsArguments
	SetTripLegTravelModeArguments        = locationapi.SetTripLegTravelModeArguments
	ListTravelTotalsArguments            = locationapi.ListTravelTotalsArguments
)
