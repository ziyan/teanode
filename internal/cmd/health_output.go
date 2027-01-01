package cmd

import (
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/health"
)

// HealthValueCell is a nullable reading with its unit, empty when missing.
func HealthValueCell(healthType string, quantityValue *float64, quantityUnit string) string {
	if quantityValue == nil {
		return ""
	}
	return client.HealthValueWords(healthType, *quantityValue, quantityUnit)
}

// HealthLatestWords is the latest day of a type as one cell: what the day
// came to, in the way the type adds up.
func HealthLatestWords(healthType *client.HealthTypeView) string {
	latest := healthType.LatestDaySummary
	if latest == nil {
		return ""
	}
	var latestWords string
	switch {
	case latest.SumValue != nil:
		latestWords = HealthValueCell(healthType.HealthType, latest.SumValue, healthType.QuantityUnit)
	case latest.AverageValue != nil:
		latestWords = "average " + HealthValueCell(healthType.HealthType, latest.AverageValue, healthType.QuantityUnit)
	case latest.DurationSeconds != nil:
		latestWords = HealthDurationCell(healthType.HealthType, latest.DurationSeconds, latest.CategorySeconds)
	default:
		latestWords = CountWords(latest.SampleCount, "reading")
	}
	return latest.SummaryDay + ": " + latestWords
}

// HealthDurationCell is a time covered: for sleep the time asleep, the
// night's total when the phone sent one, otherwise the time.
func HealthDurationCell(healthType string, durationSeconds *float64, categorySeconds client.HealthCategorySeconds) string {
	if durationSeconds == nil {
		return ""
	}
	seconds := *durationSeconds
	if asleep, isPresent := categorySeconds.AsleepSeconds(); isPresent && healthType == health.SleepAnalysisType {
		seconds = asleep
	}
	return client.HealthDurationWords(seconds)
}
