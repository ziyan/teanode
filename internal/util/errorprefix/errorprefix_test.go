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
