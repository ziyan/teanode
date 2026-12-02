package models

// AIConsentRequiredToken begins the error a refused turn carries, so that a
// client that has no screen for it yet, and the command line, can recognize
// the refusal without parsing the sentence after it.
const AIConsentRequiredToken = "ai_consent_required"

// HasAIConsent says whether the person has agreed that their assistant may
// send what it works with to the AI provider the operator configured.
func (self *User) HasAIConsent() bool {
	return self != nil && self.AIConsentAt != nil
}
