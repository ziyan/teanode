package apigraph

import (
	systemapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/system"
	"github.com/ziyan/teanode/internal/config"
)

func (self *graph) initializeSystem() {
	self.SystemResolver = &systemapi.SystemResolver{
		Database:                   self.database,
		Config:                     self.config,
		Upgrade:                    self.upgrade,
		Started:                    self.started,
		Settings:                   self.settings,
		AgentWorker:                self.agentWorker,
		RequireAccount:             self.requireAccount,
		UpdateOwnAgent:             self.UpdateAgent,
		ServiceCapabilities:        self.serviceCapabilities,
		WithReportedContextWindows: self.withReportedContextWindows,
	}
}

func nonNil(values []string) []string { return systemapi.NonNil(values) }

func configEntry(entry *AgentModelEntry) config.AgentModelEntry { return systemapi.ConfigEntry(entry) }

func modelEntrySettings(agent *config.Agent, provider *config.AgentProvider) []*AgentModelEntry {
	return systemapi.ModelEntrySettings(agent, provider)
}

type (
	AgentBrowserParameters     = systemapi.AgentBrowserParameters
	AgentBrowserSettings       = systemapi.AgentBrowserSettings
	AgentFeaturesParameters    = systemapi.AgentFeaturesParameters
	AgentFeaturesSettings      = systemapi.AgentFeaturesSettings
	AgentFinanceParameters     = systemapi.AgentFinanceParameters
	AgentFinanceSettings       = systemapi.AgentFinanceSettings
	AgentLimitsParameters      = systemapi.AgentLimitsParameters
	AgentLimitsSettings        = systemapi.AgentLimitsSettings
	AgentMCPServerParameters   = systemapi.AgentMCPServerParameters
	AgentMCPServerSettings     = systemapi.AgentMCPServerSettings
	AgentModel                 = systemapi.AgentModel
	AgentModelPricingSettings  = systemapi.AgentModelPricingSettings
	AgentModelsParameters      = systemapi.AgentModelsParameters
	AgentModelsSettings        = systemapi.AgentModelsSettings
	AgentParameters            = systemapi.AgentParameters
	AgentPlaidParameters       = systemapi.AgentPlaidParameters
	AgentPlaidSettings         = systemapi.AgentPlaidSettings
	AgentPlanUsageSettings     = systemapi.AgentPlanUsageSettings
	AgentPlanWindowSettings    = systemapi.AgentPlanWindowSettings
	AgentProviderParameters    = systemapi.AgentProviderParameters
	AgentProviderSettings      = systemapi.AgentProviderSettings
	AgentPushParameters        = systemapi.AgentPushParameters
	AgentPushRelayParameters   = systemapi.AgentPushRelayParameters
	AgentPushRelaySettings     = systemapi.AgentPushRelaySettings
	AgentPushSettings          = systemapi.AgentPushSettings
	AgentRecordingParameters   = systemapi.AgentRecordingParameters
	AgentRecordingSettings     = systemapi.AgentRecordingSettings
	AgentRetentionParameters   = systemapi.AgentRetentionParameters
	AgentRetentionSettings     = systemapi.AgentRetentionSettings
	AgentSearchParameters      = systemapi.AgentSearchParameters
	AgentSearchSettings        = systemapi.AgentSearchSettings
	AgentSettings              = systemapi.AgentSettings
	AgentSettingsQuery         = systemapi.AgentSettingsQuery
	AgentSkillSecretParameters = systemapi.AgentSkillSecretParameters
	AgentSkillSecretSettings   = systemapi.AgentSkillSecretSettings
	AgentToolsParameters       = systemapi.AgentToolsParameters
	AgentToolsSettings         = systemapi.AgentToolsSettings
	AgentVoiceParameters       = systemapi.AgentVoiceParameters
	AgentVoiceSettings         = systemapi.AgentVoiceSettings
	AntispamParameters         = systemapi.AntispamParameters
	AntispamSettings           = systemapi.AntispamSettings
	AppUpdateQuery             = systemapi.AppUpdateQuery
	ApplyUpgradeArguments      = systemapi.ApplyUpgradeArguments
	AssistantSetup             = systemapi.AssistantSetup
	AssistantSetupMutation     = systemapi.AssistantSetupMutation
	CertificateParameters      = systemapi.CertificateParameters
	CertificateSettings        = systemapi.CertificateSettings
	GeoIPParameters            = systemapi.GeoIPParameters
	GeoIPSettings              = systemapi.GeoIPSettings
	GetAppUpdateArguments      = systemapi.GetAppUpdateArguments
	GetUpgradeArguments        = systemapi.GetUpgradeArguments
	IMAPParameters             = systemapi.IMAPParameters
	IMAPSettings               = systemapi.IMAPSettings
	IdentityParameters         = systemapi.IdentityParameters
	IdentitySettings           = systemapi.IdentitySettings
	ListenParameters           = systemapi.ListenParameters
	ListenSettings             = systemapi.ListenSettings
	PasskeyParameters          = systemapi.PasskeyParameters
	PasskeySettings            = systemapi.PasskeySettings
	PhotosParameters           = systemapi.PhotosParameters
	PhotosSettings             = systemapi.PhotosSettings
	PlacesParameters           = systemapi.PlacesParameters
	PlacesSettings             = systemapi.PlacesSettings
	ProxyParameters            = systemapi.ProxyParameters
	ProxySettings              = systemapi.ProxySettings
	RelayParameters            = systemapi.RelayParameters
	RelaySettings              = systemapi.RelaySettings
	ResolverParameters         = systemapi.ResolverParameters
	ResolverSettings           = systemapi.ResolverSettings
	RestartServerResult        = systemapi.RestartServerResult
	Route53Parameters          = systemapi.Route53Parameters
	Route53Settings            = systemapi.Route53Settings
	S3Parameters               = systemapi.S3Parameters
	S3Settings                 = systemapi.S3Settings
	SMTPParameters             = systemapi.SMTPParameters
	SMTPSettings               = systemapi.SMTPSettings
	SSOParameters              = systemapi.SSOParameters
	SSOProviderParameters      = systemapi.SSOProviderParameters
	SSOProviderSettings        = systemapi.SSOProviderSettings
	SSOSettings                = systemapi.SSOSettings
	ServerMutation             = systemapi.ServerMutation
	ServerQuery                = systemapi.ServerQuery
	ServerStatus               = systemapi.ServerStatus
	ServiceMutation            = systemapi.ServiceMutation
	ServiceParameters          = systemapi.ServiceParameters
	ServiceQuery               = systemapi.ServiceQuery
	ServiceSettings            = systemapi.ServiceSettings
	ServiceSetup               = systemapi.ServiceSetup
	ServiceSetupQuery          = systemapi.ServiceSetupQuery
	SessionParameters          = systemapi.SessionParameters
	SessionSettings            = systemapi.SessionSettings
	SetUpAssistantArguments    = systemapi.SetUpAssistantArguments
	Settings                   = systemapi.Settings
	SettingsMutation           = systemapi.SettingsMutation
	SettingsQuery              = systemapi.SettingsQuery
	StorageDiskView            = systemapi.StorageDiskView
	StorageGrowthView          = systemapi.StorageGrowthView
	StorageHistoryDay          = systemapi.StorageHistoryDay
	StorageKeySize             = systemapi.StorageKeySize
	StorageParameters          = systemapi.StorageParameters
	StorageQuery               = systemapi.StorageQuery
	StorageSettings            = systemapi.StorageSettings
	StorageUsageArguments      = systemapi.StorageUsageArguments
	StorageUsageRow            = systemapi.StorageUsageRow
	StorageUsageView           = systemapi.StorageUsageView
	SubmissionParameters       = systemapi.SubmissionParameters
	SubmissionSettings         = systemapi.SubmissionSettings
	TestAgentProviderArguments = systemapi.TestAgentProviderArguments
	UpdateServicesArguments    = systemapi.UpdateServicesArguments
	UpdateSettingsArguments    = systemapi.UpdateSettingsArguments
	Upgrade                    = systemapi.Upgrade
	UpgradeMutation            = systemapi.UpgradeMutation
	UpgradeParameters          = systemapi.UpgradeParameters
	UpgradeQuery               = systemapi.UpgradeQuery
)

const (
	AssistantKeyRefused    = systemapi.AssistantKeyRefused
	StorageBreakdownArea   = systemapi.StorageBreakdownArea
	StorageBreakdownKind   = systemapi.StorageBreakdownKind
	StorageBreakdownPerson = systemapi.StorageBreakdownPerson
)
