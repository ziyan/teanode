// Package version reports the build version of the binary.
package version

import "github.com/ziyan/teanode/internal/util/buildinfo"

// Version returns the major.minor.patch version string.
func Version() string {
	return buildinfo.Version()
}

// Commit returns the git commit the binary was built from.
func Commit() string {
	return buildinfo.Commit()
}

// String returns a human readable version, for example "0.3.0 (a1b2c3d)".
func String() string {
	return buildinfo.String()
}
