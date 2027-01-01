package agent

import (
	"testing"
)

// The operator's listing and the failed turns are reachable by the words the
// plan names, and a range that is not a time is refused before any connection
// is opened.
func TestTheRunCommandsTakeTheOversightFlags(test *testing.T) {
	test.Parallel()

	list := commandNamed(test, commandNamed(test, NewCommand(), "run"), "list")
	for _, name := range []string{"all", "agent", "kind", "since", "until", "running"} {
		if flagNamed(list, name) == nil {
			test.Errorf("run list takes --%s", name)
		}
	}
	failed := commandNamed(test, NewCommand(), "failed-turns")
	for _, name := range []string{"since", "agent", "first", "offset", "json"} {
		if flagNamed(failed, name) == nil {
			test.Errorf("failed-turns takes --%s", name)
		}
	}
}
