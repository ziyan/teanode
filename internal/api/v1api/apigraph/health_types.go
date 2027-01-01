package apigraph

import healthapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/health"

// Keep the existing type names for callers of the assembled endpoint.
type (
	HealthQuery                   = healthapi.HealthQuery
	HealthMutation                = healthapi.HealthMutation
	HealthTypeView                = healthapi.HealthTypeView
	HealthDaySummaryView          = healthapi.HealthDaySummaryView
	HealthPeriodView              = healthapi.HealthPeriodView
	HealthSummaryView             = healthapi.HealthSummaryView
	HealthSampleView              = healthapi.HealthSampleView
	HealthSamplePageView          = healthapi.HealthSamplePageView
	HealthRouteView               = healthapi.HealthRouteView
	HealthCharacteristicView      = healthapi.HealthCharacteristicView
	HealthSettingsView            = healthapi.HealthSettingsView
	DeletedHealthSampleView       = healthapi.DeletedHealthSampleView
	ReportHealthView              = healthapi.ReportHealthView
	EraseHealthDataView           = healthapi.EraseHealthDataView
	HealthShareView               = healthapi.HealthShareView
	ListHealthTypesArguments      = healthapi.ListHealthTypesArguments
	ReadHealthSummaryArguments    = healthapi.ReadHealthSummaryArguments
	ListHealthSamplesArguments    = healthapi.ListHealthSamplesArguments
	ReadHealthRouteArguments      = healthapi.ReadHealthRouteArguments
	UpdateHealthSettingsArguments = healthapi.UpdateHealthSettingsArguments
	EraseHealthDataArguments      = healthapi.EraseHealthDataArguments
	SetHealthShareArguments       = healthapi.SetHealthShareArguments
	ReportHealthArguments         = healthapi.ReportHealthArguments
	HealthSample                  = healthapi.HealthSample
	HealthDaySummary              = healthapi.HealthDaySummary
	HealthRoute                   = healthapi.HealthRoute
	HealthCharacteristic          = healthapi.HealthCharacteristic
)
