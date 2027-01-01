package photos

import "testing"

func TestNoGroupIsTheCallerWhenTheyHaveNoOwnContact(test *testing.T) {
	test.Parallel()
	if isOwnContact("", "") || isOwnContact("", "contact-one") || isOwnContact("contact-one", "") || isOwnContact("contact-one", "contact-two") || !isOwnContact("contact-one", "contact-one") {
		test.Fatal("a group is the caller only when both name the same contact")
	}
}
