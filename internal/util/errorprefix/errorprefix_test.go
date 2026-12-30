package errorprefix

import (
	"errors"
	"fmt"
	"testing"
)

type fixedError string

func (self fixedError) Error() string { return string(self) }

func TestForPersonFollowsWrappedCauses(t *testing.T) {
	wrappedFormat := "computer: open beside which pane? %w"
	fileFormat := "computer: cannot read %q: %w"
	leafFormat := "commands: cannot save: %w"
	tests := []struct {
		name       string
		sourceErr  error
		personText string
	}{
		{
			name:       "wrapped error",
			sourceErr:  fmt.Errorf(wrappedFormat, fixedError("computer: no coding agent is running in x")),
			personText: "open beside which pane? no coding agent is running in x",
		},
		{
			name:       "joined errors",
			sourceErr:  errors.Join(fixedError("computer: first"), fixedError("computer: first extra")),
			personText: "first\nfirst extra",
		},
		{
			name:       "file name repeats the cause",
			sourceErr:  fmt.Errorf(fileFormat, "computer: notes.txt", fixedError("computer: notes.txt")),
			personText: "cannot read \"computer: notes.txt\": notes.txt",
		},
		{
			name:       "new package prefix",
			sourceErr:  fmt.Errorf(leafFormat, fixedError("health: the time is missing")),
			personText: "cannot save: the time is missing",
		},
		{
			name:       "unmarked DNS response inside a marked error",
			sourceErr:  Errorf("errorprefix: lookup failed: %w", fixedError("dns: bad response")),
			personText: "lookup failed: dns: bad response",
		},
		{
			name:       "existing API prefix",
			sourceErr:  fixedError("api: not found"),
			personText: "api: not found",
		},
		{
			name:       "existing database prefix",
			sourceErr:  fixedError("db: not found"),
			personText: "db: not found",
		},
		{
			name:       "existing model provider prefix",
			sourceErr:  fixedError("llm: provider is unavailable"),
			personText: "llm: provider is unavailable",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := ForPerson(testCase.sourceErr); got != testCase.personText {
				t.Errorf("ForPerson() = %q, want %q", got, testCase.personText)
			}
		})
	}
}

func TestMarkedErrorsKeepTheirTextAndWrapping(t *testing.T) {
	old := fixedError("errorprefix: no such account")
	marked := New("errorprefix: no such account")
	if marked.Error() != old.Error() || ForPerson(marked) != "no such account" || ForPerson(old) != old.Error() {
		t.Fatalf("marked and old errors changed: %q, %q, %q", marked, ForPerson(marked), ForPerson(old))
	}
	if errors.Unwrap(marked) != nil {
		t.Fatal("New unexpectedly wraps an error")
	}
	if errors.Is(marked, New("errorprefix: no such account")) {
		t.Fatal("two separately created errors share an identity")
	}

	first := &typedError{"first"}
	second := &typedError{"second"}
	wrapper := Errorf("errorprefix: cannot read %q: %w", "errorprefix: notes.txt", first)
	if wrapper.Error() != "errorprefix: cannot read \"errorprefix: notes.txt\": first" || ForPerson(wrapper) != "cannot read \"errorprefix: notes.txt\": first" {
		t.Fatalf("marked wrapper changed: %q, %q", wrapper, ForPerson(wrapper))
	}
	if !errors.Is(wrapper, first) || errors.Unwrap(wrapper) != first {
		t.Fatal("single wrapped cause was lost")
	}
	var found *typedError
	if !errors.As(wrapper, &found) || found != first {
		t.Fatal("typed cause was lost")
	}

	joined := Errorf("errorprefix: %w and %w", first, second)
	if joined.Error() != "errorprefix: first and second" || ForPerson(joined) != "first and second" {
		t.Fatalf("multiple wrapped causes changed: %q, %q", joined, ForPerson(joined))
	}
	if !errors.Is(joined, first) || !errors.Is(joined, second) {
		t.Fatal("one of the wrapped causes was lost")
	}
	withOldCause := Errorf("errorprefix: cannot read: %w", old)
	if got := ForPerson(withOldCause); got != "cannot read: errorprefix: no such account" {
		t.Fatalf("an older prefix was lost: %q", got)
	}
	withOldWrapper := fmt.Errorf("errorprefix: cannot read: %w", marked)
	if got := ForPerson(withOldWrapper); got != "errorprefix: cannot read: no such account" {
		t.Fatalf("an older wrapper prefix was lost: %q", got)
	}
	if causes, ok := joined.(interface{ Unwrap() []error }); !ok || len(causes.Unwrap()) != 2 || causes.Unwrap()[0] != first || causes.Unwrap()[1] != second {
		t.Fatal("multiple wrapped causes do not match fmt.Errorf")
	}
}

type typedError struct{ text string }

func (self *typedError) Error() string { return self.text }
