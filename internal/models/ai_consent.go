package models

import "slices"

// AIConsentRequiredToken begins the error a refused turn carries, so that a
// client that has no screen for it yet, and the command line, can recognize
// the refusal without parsing the sentence after it.
const AIConsentRequiredToken = "ai_consent_required"

// HasAgreedTo says whether the person agreed that their assistant may send
// what it works with to every one of the services named by providerKeys, the
// identities the server's configuration gives them. A server with none sends
// nothing to an AI service, so nothing is asked and nothing is refused.
// Removing a service never asks again; adding one does.
func (self *User) HasAgreedTo(providerKeys []string) bool {
	if len(providerKeys) == 0 {
		return true
	}
	if self == nil || self.AIConsentAt == nil {
		return false
	}
	for _, key := range providerKeys {
		if !slices.Contains(self.AIConsentProviders, key) {
			return false
		}
	}
	return true
}
