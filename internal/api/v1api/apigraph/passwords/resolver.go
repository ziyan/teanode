// Package passwords resolves password items and their sharing.
package passwords

import (
	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/config"
)

var log = logging.MustGetLogger("apigraph")

// PasswordsResolver exposes only API operations as methods.
type PasswordsResolver struct {
	Config config.Store

	// passwordsLimits bound the wrong proofs one person gives to unlock
	// Passwords and how fast they change it (passwords.go).
	passwordsLimits passwordsLimiters
}
