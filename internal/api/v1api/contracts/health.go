package contracts

import "encoding/json"

// HealthTypeView is one kind of data a person has.
type HealthTypeView struct {
	// HealthType is HealthKit's identifier without its prefix: stepCount,
	// heartRate, sleepAnalysis, workout.
	HealthType string `json:"healthType"`

	// HealthCategory is the group of the Health app it is shown in: activity,
	// bodyMeasurements, cycleTracking, hearing, heart, mentalWellbeing,
	// mobility, nutrition, respiratory, sleep, symptoms, vitals or other.
	HealthCategory string `json:"healthCategory"`

	// TypeName is the English name, as the Health app writes it.
	TypeName string `json:"typeName"`

	// ValueKind is quantity, category, workout, electrocardiogram, audiogram,
	// stateOfMind or characteristic.
	ValueKind string `json:"valueKind"`

	QuantityUnit string `json:"quantityUnit"`

	// SummaryKind is how a day adds up: sum, average, duration or count.
	SummaryKind string `json:"summaryKind"`

	// FirstDay and LastDay are the first and last day with a summary, written
	// YYYY-MM-DD, null when there is none.
	FirstDay *string `json:"firstDay"`
	LastDay  *string `json:"lastDay"`

	// SampleCount is how many readings are kept; 0 in a list of what somebody
	// shared, whose readings are not shared.
	SampleCount int `json:"sampleCount"`

	// LatestDaySummary is the summary of LastDay, null when there is none.
	LatestDaySummary *HealthDaySummaryView `json:"latestDaySummary"`
}

type ListHealthTypesArguments struct {
	// OwnerUserID is whose kinds; empty is the caller's own.
	OwnerUserID string `json:"ownerUserId" graphapi:"nullable"`
}

// HealthDaySummaryView is one kind on one day.
type HealthDaySummaryView struct {
	// SummaryDay is the phone's calendar day, written YYYY-MM-DD.
	SummaryDay   string `json:"summaryDay"`
	QuantityUnit string `json:"quantityUnit"`

	SumValue     *float64 `json:"sumValue"`
	AverageValue *float64 `json:"averageValue"`
	MinimumValue *float64 `json:"minimumValue"`
	MaximumValue *float64 `json:"maximumValue"`

	SampleCount     int      `json:"sampleCount"`
	DurationSeconds *float64 `json:"durationSeconds"`

	// CategorySeconds is a JSON object of the seconds of each of the
	// category's values, such as the stages of a night's sleep. The phone
	// sends it as text (categorySecondsJson), because an argument cannot be
	// an object of any shape.
	CategorySeconds json.RawMessage `json:"categorySeconds"`
}
