// Package errorprefix removes a leading internal package name at display boundaries.
package errorprefix

import "strings"

// ForPerson removes our package prefixes before an error leaves the program.
func ForPerson(err error) string {
	text := err.Error()
	replaceCause := func(cause error) {
		if cause == nil {
			return
		}
		causeText := cause.Error()
		if causeText == "" {
			return
		}
		// The person's words may repeat a cause, so replace its last appearance.
		if index := strings.LastIndex(text, causeText); index >= 0 {
			text = text[:index] + ForPerson(cause) + text[index+len(causeText):]
		}
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		causes := wrapped.Unwrap()
		// A later cause may contain an earlier cause's text.
		for index := len(causes) - 1; index >= 0; index-- {
			replaceCause(causes[index])
		}
	case interface{ Unwrap() error }:
		replaceCause(wrapped.Unwrap())
	}
	for _, prefix := range [...]string{
		"agentprofile: ", "askuser: ", "circle: ", "coding: ", "commands: ", "computer: ",
		"connected: ", "datetime: ", "domain: ", "emoji: ", "folder: ", "health: ",
		"indexed: ", "location: ", "mailact: ", "mailaudit: ", "mailboxsettings: ", "mailcomposehelp: ",
		"maildraft: ", "mailread: ", "mailsearch: ", "mailsend: ", "memorycheck: ", "openpage: ",
		"operator: ", "phone: ", "replyqueue: ", "rule: ", "scheduling: ", "searcheverything: ",
		"server: ", "shopping: ", "spamfilter: ", "webfetch: ", "websearch: ",
	} {
		if withoutPrefix, hasPrefix := strings.CutPrefix(text, prefix); hasPrefix {
			return withoutPrefix
		}
	}
	return text
}
