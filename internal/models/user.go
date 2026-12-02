package models

import (
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// User is somebody with an account on this server: a person who signs in to
// the web UI, reads a mailbox, and holds whatever permissions the groups they
// are in give them.
//
// Keyed by an identifier rather than by the name they sign in with. The name
// can change, and a key that changes is not a key: sessions, API tokens,
// passkeys, mailboxes and group memberships all name an account, and every one
// of them would have had to be rewritten by a rename.
type User struct {
	// ID of the User, stable for its lifetime
	ID string `json:"id,omitempty"`

	// Timestamp when the User was created
	CreatedAt time.Time `json:"createdAt,omitempty"`

	// Timestamp when the User was last modified
	ModifiedAt time.Time `json:"modifiedAt,omitempty"`

	// Username they sign in with. Unique without regard to case.
	Username string `json:"username,omitempty"`

	// Name is what to call this person, when they have said. The username is
	// what they sign in with, which is not always something to greet somebody
	// by. Optional.
	Name string `json:"name,omitempty"`

	// PasswordHash is a bcrypt hash, and never leaves the server. Empty for
	// a user who signs in only with a passkey or through an identity
	// provider.
	PasswordHash string `json:"-"`

	// Email receives notifications, such as a domain whose DNS records have
	// stopped resolving. Optional, and not a mailbox address: a mailbox may
	// have several.
	Email string `json:"email,omitempty"`

	// ContactID names the address book entry that is this person
	// themselves -- what a contacts program calls "my card". It carries
	// their own addresses, which is how a commit or a sent message is told
	// from somebody else's, and the agent's "self" page reads it live
	// rather than copying it. Optional; empty until they choose one.
	ContactID string `json:"contactId,omitempty"`

	// AvatarFileID names the stored file holding their picture, empty when
	// they have none. It is a storage key, not an address: the picture is
	// served at /api/v1/avatar/user/<id>, and this id is never sent to a
	// client.
	AvatarFileID string `json:"avatarFileId,omitempty"`

	// AvatarUpdatedAt is when the picture last changed. It versions the
	// picture's address and its ETag.
	AvatarUpdatedAt *time.Time `json:"avatarUpdatedAt,omitempty"`

	// DisabledAt, when set, means this person cannot sign in and their
	// mailboxes take no new mail. The mail they have and their memberships
	// are kept, so enabling them again restores everything.
	DisabledAt *time.Time `json:"disabledAt,omitempty"`

	// Locale is the language the web UI greets them in, when they chose one.
	Locale string `json:"locale,omitempty"`

	// LocaleSeen is the language their browser or command line last said,
	// learned rather than chosen; what the agent writes in when Locale is
	// empty.
	LocaleSeen string `json:"localeSeen,omitempty"`

	// Timezone is where they are, as an IANA name. Learned from the browser
	// while TimezoneMode is auto; kept as set while it is fixed.
	Timezone       string     `json:"timezone,omitempty"`
	TimezoneMode   string     `json:"timezoneMode,omitempty"` // auto | fixed; empty is auto
	TimezoneSeenAt *time.Time `json:"timezoneSeenAt,omitempty"`

	// MeasurementSystem is the units they read measurements in: metric, us,
	// or empty to follow their language and region. See measurement.go.
	MeasurementSystem string `json:"measurementSystem,omitempty"`

	// AIConsentAt is when they agreed that their assistant may send what it
	// works with to the AI provider the operator configured. Nil until they
	// do, and again after they withdraw; while nil nothing of theirs goes to
	// a provider. See agent.HasAIConsent.
	AIConsentAt *time.Time `json:"aiConsentAt,omitempty"`

	// AIConsentProviders are the identities of the services they agreed to
	// when they did (config.ConsentProvider.Keys). A service the operator adds
	// later is not among them, and they are asked again.
	AIConsentProviders []string `json:"aiConsentProviders,omitempty"`

	// Pronoun is how they are described, as they said it; empty until they
	// do. See relationship.go.
	Pronoun Pronoun `json:"pronoun,omitempty"`

	// GroupIDs are the groups this person is in. Loaded with the user.
	GroupIDs []string `json:"groupIds,omitempty"`
}

// DisplayName is what to call this person: the name they gave, or the name
// they sign in with when they have not given one.
func (self *User) DisplayName() string {
	if self == nil {
		return ""
	}
	if self.Name != "" {
		return self.Name
	}
	return self.Username
}

// Disabled reports whether this person may not sign in.
func (self *User) Disabled() bool {
	return self != nil && self.DisabledAt != nil
}

// LocalUsername is the name the console — the command line run on the
// server itself, with the server secret — acts as. It is not an account:
// a request carrying it is handled as holding every permission, so no
// account may have it as a name.
const LocalUsername = "(local)"

// IsReservedUsername says whether a name may not be given to an account,
// whatever its case. A person who could rename their account to the
// console's name would be the console from then on.
func IsReservedUsername(username string) bool {
	return strings.EqualFold(strings.TrimSpace(username), LocalUsername)
}

// Validate reports everything wrong with the user.
func (self *User) Validate() error {
	var errors ValidationErrors
	if self.Username == "" {
		errors.add("username", "required")
	} else if IsReservedUsername(self.Username) {
		errors.add("username", "%q is reserved", self.Username)
	}
	if self.PasswordHash != "" {
		if _, err := bcrypt.Cost([]byte(self.PasswordHash)); err != nil {
			errors.add("passwordHash", "is not a bcrypt hash (%s)", err)
		}
	}
	if self.Email != "" && !IsEmailAddress(self.Email) {
		errors.add("email", "%q is not an email address", self.Email)
	}
	if self.Timezone != "" {
		if _, err := time.LoadLocation(self.Timezone); err != nil {
			errors.add("timezone", "%q is not a time zone name", self.Timezone)
		}
	}
	switch self.TimezoneMode {
	case "", "auto", "fixed":
	default:
		errors.add("timezoneMode", "%q is not auto or fixed", self.TimezoneMode)
	}
	if !IsMeasurementSystem(self.MeasurementSystem) {
		errors.add("measurementSystem", "%q is not metric or us", self.MeasurementSystem)
	}
	if self.Pronoun != "" && !self.Pronoun.IsValid() {
		errors.add("pronoun", "%q is not he, she or they", self.Pronoun)
	}
	return errors.ErrOrNil()
}

// RedactForAudit is the user as an audit row records it: without the hash.
func (self *User) RedactForAudit() any {
	if self == nil {
		return nil
	}
	redacted := *self
	redacted.PasswordHash = ""
	return &redacted
}

// UserIdentity is an account's identity at an identity provider: the
// provider's name in this server's settings, and the subject the provider
// calls the person. Looked up on every single sign-on; created on the first.
type UserIdentity struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"createdAt"`
	UserID     string    `json:"userId"`
	Provider   string    `json:"provider"`
	Subject    string    `json:"subject"`
	Email      string    `json:"email,omitempty"`
	LastSeenAt time.Time `json:"lastSeenAt"`
}
