package db

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestDatabaseErrorsKeepVisibleText(test *testing.T) {
	_, categoryError := decodeCategorySeconds([]byte("[]"))
	_, journalError := decodeJournalCorrections([]byte("{}"))
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"submission", (&transaction{}).CreateSubmission(nil), "submission is required"},
		{"health", categoryError, "the seconds by category of a day are not a JSON object of numbers: json: cannot unmarshal array into Go value of type map[string]float64"},
		{"journal", journalError, "the corrections of a narrative are not a JSON list: json: cannot unmarshal object into Go value of type []models.JournalCorrection"},
		{"old prefix", ErrInvalidArguments, "db: invalid arguments"},
	}
	for _, scenario := range cases {
		test.Run(scenario.name, func(test *testing.T) {
			if scenario.err == nil {
				test.Fatal("expected an error")
			}
			if got := errorprefix.ForPerson(scenario.err); got != scenario.want {
				test.Fatalf("visible error = %q, want %q", got, scenario.want)
			}
		})
	}
	var decodingError *json.UnmarshalTypeError
	if !errors.As(categoryError, &decodingError) || !errors.As(journalError, &decodingError) {
		test.Fatal("decoding errors are not wrapped")
	}
}
