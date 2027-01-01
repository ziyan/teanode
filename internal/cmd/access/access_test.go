package access

import (
	"strings"
	"testing"
)

// Adding to a group's list does not repeat what is already there, and
// removing leaves the rest in order.
func TestChangeListAddsWithoutRepeatingAndRemoves(test *testing.T) {
	test.Parallel()

	current := []string{"a", "b", "c"}
	if got := strings.Join(changeList(current, []string{"b", "d"}, true), ","); got != "a,b,c,d" {
		test.Errorf("adding = %q, want a,b,c,d", got)
	}
	if got := strings.Join(changeList(current, []string{"b"}, false), ","); got != "a,c" {
		test.Errorf("removing = %q, want a,c", got)
	}
}
