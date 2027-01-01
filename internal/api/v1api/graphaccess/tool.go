package graphaccess

import "strings"

// LeadSentence is the first line of a description, which for a merged tool is
// what it is rather than what each of its actions does.
func LeadSentence(description string) string {
	if index := strings.Index(description, "\n"); index > 0 {
		return strings.TrimSpace(description[:index])
	}
	return strings.TrimSpace(description)
}
