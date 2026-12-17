package agentprofile

import "testing"

func TestATitleIsNamedByItsOwnWords(t *testing.T) {
	for _, each := range []struct {
		title, words string
		isNamed      bool
	}{
		{"Library fine payment deadline", "library fine", true},
		{"Library fine payment deadline", "the library-fine deadline", true},
		{"Storage unit rent account withdrawal", "Town recycling bill", false},
		{"Electric company bill", "Town recycling bill", false},
		{"Electric company bill", "electric bill", true},
	} {
		if isTitleNamed(each.title, each.words) != each.isNamed {
			t.Errorf("%q named by %q: want %v", each.title, each.words, each.isNamed)
		}
	}
}
