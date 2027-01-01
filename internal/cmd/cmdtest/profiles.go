package cmdtest

import (
	"path/filepath"
	"testing"
)

// UseTemporaryProfiles points the profiles file at a directory that belongs to
// this test, so nothing here reads or writes the developer's own.
func UseTemporaryProfiles(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)
	return filepath.Join(directory, "teanode", "profiles.json")
}
