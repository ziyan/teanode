package agentprofile

import "testing"

func TestATitleIsNamedByItsOwnWords(t *testing.T) {
	for _, each := range []struct {
		title, words string
		isNamed      bool
	}{
		{"City property tax payment deadline", "property tax", true},
		{"City property tax payment deadline", "the city property-tax deadline", true},
		{"Building management fee account withdrawal", "Town sanitation bill", false},
		{"Electric company bill", "Town sanitation bill", false},
		{"Electric company bill", "electric bill", true},
	} {
		if isTitleNamed(each.title, each.words) != each.isNamed {
			t.Errorf("%q named by %q: want %v", each.title, each.words, each.isNamed)
		}
	}
}
