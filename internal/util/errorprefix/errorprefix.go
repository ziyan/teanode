// Package errorprefix removes a leading internal package name at display boundaries.
package errorprefix

import "strings"

// ForPerson removes one of our package prefixes before an error leaves the program.
func ForPerson(err error) string {
	return strings.TrimPrefix(err.Error(), "computer: ")
}
