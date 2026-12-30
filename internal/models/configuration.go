package models

// ConfigurationRows is the settings as stored.
type ConfigurationRows struct {
	// Version is what the configuration was when it was read. Passing it
	// back to SaveConfiguration is how a write refuses to overwrite somebody
	// else's.
	Version int64

	// Settings holds each section as a YAML document, keyed by section name.
	//
	// YAML rather than JSON, and not because of taste: a secret is raw
	// bytes, and encoding/json replaces a byte that is not valid UTF-8 with
	// the replacement character. A server secret that came back changed
	// would invalidate every SMTP password on the server, silently. YAML
	// writes such a string as !!binary.
	Settings map[string]string
}
