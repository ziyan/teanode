// Package errorprefix removes a leading internal package name at display boundaries.
package errorprefix

import (
	"fmt"
	"strings"
)

type markedError struct {
	text   string
	prefix string
}

func (self markedError) Error() string        { return self.text }
func (self markedError) personPrefix() string { return self.prefix }

type markedWrappedError struct {
	markedError
	cause error
}

func (self markedWrappedError) Unwrap() error { return self.cause }

type markedJoinedError struct {
	markedError
	causes []error
}

func (self markedJoinedError) Unwrap() []error { return self.causes }

func leadingPrefix(text string) string {
	index := strings.Index(text, ": ")
	if index < 1 {
		return ""
	}
	for position, character := range text[:index] {
		if character >= 'a' && character <= 'z' || position > 0 && character == '_' {
			continue
		}
		if position == 0 || character < '0' || character > '9' {
			return ""
		}
	}
	return text[:index+2]
}

// New marks the package prefix while keeping the full error text.
func New(text string) error {
	return &markedError{text: text, prefix: leadingPrefix(text)}
}

// Errorf formats an error and marks only its package prefix.
func Errorf(format string, arguments ...any) error {
	formatted := fmt.Errorf(format, arguments...)
	marked := markedError{text: formatted.Error(), prefix: leadingPrefix(formatted.Error())}
	switch wrapped := formatted.(type) {
	case interface{ Unwrap() []error }:
		return &markedJoinedError{markedError: marked, causes: wrapped.Unwrap()}
	case interface{ Unwrap() error }:
		return &markedWrappedError{markedError: marked, cause: wrapped.Unwrap()}
	default:
		return &marked
	}
}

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
	if marked, ok := err.(interface{ personPrefix() string }); ok {
		if withoutPrefix, hasPrefix := strings.CutPrefix(text, marked.personPrefix()); hasPrefix && marked.personPrefix() != "" {
			return withoutPrefix
		}
		return text
	}
	// These packages still return unmarked errors, including the computer relay reply for missing hashes.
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
