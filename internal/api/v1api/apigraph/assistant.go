package apigraph

import (
	"context"

	assistantapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/assistant"
	sourcesapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/sources"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeAssistant() {
	self.AssistantResolver = &assistantapi.AssistantResolver{
		Database:                  self.database,
		Config:                    self.config,
		Storage:                   self.storage,
		Settings:                  self.settings,
		AgentWorker:               self.agentWorker,
		IsServiceEnabled:          self.isServiceEnabled,
		RequireItems:              self.requireItems,
		AgentAttachmentPerson:     self.agentAttachmentPerson,
		OperatorName:              operatorName,
		WriteJSON:                 writeJson,
		ModelEntrySettings:        modelEntrySettings,
		ConfigEntry:               configEntry,
		WithReportedContextWindow: self.withReportedContextWindow,
		CollectionsOf: func(tx db.Transaction, userId string) ([]*AgentCollection, error) {
			return sourcesapi.CollectionsOf(self.SourcesResolver, tx, userId)
		},
	}
}

func (self *graph) agentView(ctx context.Context, tx db.Transaction, user *models.User) (*AgentView, error) {
	return assistantapi.View(ctx, self.AssistantResolver, tx, user)
}

// withReportedContextWindows adds to each provider's models the window the
// provider last listed them with, from what the registry kept. A provider
// that has not been asked since the server started adds nothing, and a model
// reads 0.
func (self *graph) withReportedContextWindows(settings *AgentSettings) {
	if settings == nil {
		return
	}
	for _, provider := range settings.Providers {
		for _, entry := range provider.Models {
			self.withReportedContextWindow(provider.Name, entry)
		}
	}
}

func (self *graph) withReportedContextWindow(providerName string, entry *AgentModelEntry) {
	worker := self.agentWorker()
	if worker == nil || entry == nil {
		return
	}
	entry.ReportedContextWindow = worker.ReportedContextLengths(providerName)[entry.Model]
}

type (
	AgentQuery                         = assistantapi.AgentQuery
	AgentMutation                      = assistantapi.AgentMutation
	AgentAdminQuery                    = assistantapi.AgentAdminQuery
	AgentAdminMutation                 = assistantapi.AgentAdminMutation
	AgentUsageArguments                = assistantapi.AgentUsageArguments
	GrantAgentMailboxArguments         = assistantapi.GrantAgentMailboxArguments
	RevokeAgentMailboxArguments        = assistantapi.RevokeAgentMailboxArguments
	AgentSummary                       = assistantapi.AgentSummary
	SetAgentLimitArguments             = assistantapi.SetAgentLimitArguments
	SetAgentDisabledArguments          = assistantapi.SetAgentDisabledArguments
	RetryAgentJobArguments             = assistantapi.RetryAgentJobArguments
	RetryAgentJobsArguments            = assistantapi.RetryAgentJobsArguments
	DraftReplyArguments                = assistantapi.DraftReplyArguments
	AgentDraftView                     = assistantapi.AgentDraftView
	ListAgentRepliesArguments          = assistantapi.ListAgentRepliesArguments
	AgentReplyPage                     = assistantapi.AgentReplyPage
	CancelAgentReplyArguments          = assistantapi.CancelAgentReplyArguments
	AgentBillingQuery                  = assistantapi.AgentBillingQuery
	AgentBillingMutation               = assistantapi.AgentBillingMutation
	AgentModelEntryMutation            = assistantapi.AgentModelEntryMutation
	SaveAgentModelEntryArguments       = assistantapi.SaveAgentModelEntryArguments
	DeleteAgentModelEntryArguments     = assistantapi.DeleteAgentModelEntryArguments
	AgentProviderSignInMutation        = assistantapi.AgentProviderSignInMutation
	BeginAgentProviderSignInArguments  = assistantapi.BeginAgentProviderSignInArguments
	FinishAgentProviderSignInArguments = assistantapi.FinishAgentProviderSignInArguments
	AgentProviderSignInView            = assistantapi.AgentProviderSignInView
)
