package cmd

import (
	"testing"
	"time"
)

func SetSurveyPollEvery(test *testing.T, pollEvery time.Duration) {
	test.Helper()
	polled := surveyPollEvery
	surveyPollEvery = pollEvery
	test.Cleanup(func() { surveyPollEvery = polled })
}

// SurveyWaitFor sets how the survey command waits, for one test.
func SurveyWaitFor(test *testing.T, pollEvery, waitLongest time.Duration) {
	test.Helper()
	polled, retried, waited := surveyPollEvery, surveyRetryLongest, surveyWaitLongest
	surveyPollEvery, surveyRetryLongest, surveyWaitLongest = pollEvery, 4*pollEvery, waitLongest
	test.Cleanup(func() { surveyPollEvery, surveyRetryLongest, surveyWaitLongest = polled, retried, waited })
}
