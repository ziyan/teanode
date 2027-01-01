package contracts

import "time"

// CircleMember is one person in a circle.
type CircleMember struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`

	// What they call themselves; empty when they have not said
	Name string `json:"name"`

	// Address of their picture, or null when they have none
	AvatarURL *string `json:"avatarUrl"`

	// Which of the twelve avatar colors their initial is drawn on when they
	// have no picture
	AvatarColorIndex int `json:"avatarColorIndex"`

	// admin or member; empty in the list of everybody the caller shares a
	// circle with, where it would mean nothing
	MemberRole string `json:"memberRole"`

	// When they joined the circle; in the list of everybody the caller
	// shares a circle with, the earliest they joined any of them
	JoinedAt time.Time `json:"joinedAt"`

	// What this person is to the caller, such as parent or spouse, or empty
	// when neither of them has said. Only the two of them see it.
	RelationshipKind string `json:"relationshipKind"`

	// The gender of the word to show for it: masculine, feminine or neutral.
	// It follows how this person said they are described, or the word the
	// caller chose for them.
	RelationshipTermGender string `json:"relationshipTermGender"`

	// That word in English, such as father or wife; empty when there is no
	// relationship
	RelationshipWord string `json:"relationshipWord"`

	// The caller's own contact that they linked to this person, or empty.
	// Private to the caller: the person it names is never told, and sees no
	// such field about the caller. Present only while they share a circle,
	// which every member of this type does.
	LinkedContactID string `json:"linkedContactId"`
}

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
