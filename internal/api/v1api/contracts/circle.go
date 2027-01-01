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
