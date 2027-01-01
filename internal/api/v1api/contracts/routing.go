package contracts

// Credential is an SMTP identity that may send mail through this server. The
// key is never returned; the password derived from it is shown once, when the
// credential is created.
type Credential struct {
	// ID of the Credential, which is also the SMTP username
	ID string `json:"id"`

	// Note naming the device or service holding it
	Comment string `json:"comment,omitempty"`

	// When set, restricts this Credential to sending as that local part
	Alias string `json:"alias,omitempty"`

	// Whether this Credential is refused without being deleted
	Disabled bool `json:"disabled"`
}
