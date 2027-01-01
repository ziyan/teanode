package apigraph

import (
	connectionsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/connections"
	memoryapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/memory"
	sourcesapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/sources"
)

type AgentGraphQuery interface {
	memoryapi.AgentGraphQuery
	sourcesapi.AgentGraphQuery
}

type AgentGraphMutation interface {
	memoryapi.AgentGraphMutation
	sourcesapi.AgentGraphMutation
}

func (self *graph) initializeSources() {
	self.SourcesResolver = &sourcesapi.SourcesResolver{
		Database:              self.database,
		Storage:               self.storage,
		AgentWorker:           self.agentWorker,
		AgentAttachmentPerson: self.agentAttachmentPerson,
		AgentView:             self.agentView,
		RequireAgentPerson:    self.requireAgentPerson,
		RequireMailbox:        self.requireMailbox,
		RequireService:        self.requireService,
		IsServiceEnabled:      self.isServiceEnabled,
		Writing:               self.writing,
		PersonYesterday:       personYesterday,
		OperatorName:          operatorName,
		SkillMatches:          connectionsapi.SkillMatches,
		WriteJSON:             writeJson,
	}
}

type (
	RereadAgentDocumentsArguments         = sourcesapi.RereadAgentDocumentsArguments
	SaveAgentKnowledgeSourceArguments     = sourcesapi.SaveAgentKnowledgeSourceArguments
	DeleteAgentKnowledgeSourceArguments   = sourcesapi.DeleteAgentKnowledgeSourceArguments
	SearchAgentDocumentsArguments         = sourcesapi.SearchAgentDocumentsArguments
	ReadAgentDocumentArguments            = sourcesapi.ReadAgentDocumentArguments
	ListAgentDeclinedAttachmentsArguments = sourcesapi.ListAgentDeclinedAttachmentsArguments
	AgentSourceAttachments                = sourcesapi.AgentSourceAttachments
	AgentSourceTypeQuery                  = sourcesapi.AgentSourceTypeQuery
	AgentSourceTypeMutation               = sourcesapi.AgentSourceTypeMutation
	AgentSourceTypeView                   = sourcesapi.AgentSourceTypeView
	AgentSourceTypeSettingView            = sourcesapi.AgentSourceTypeSettingView
	AgentSourceTypeSecretView             = sourcesapi.AgentSourceTypeSecretView
	AgentSourceTypeOffer                  = sourcesapi.AgentSourceTypeOffer
	SearchAgentSourceTypesArguments       = sourcesapi.SearchAgentSourceTypesArguments
	AgentSourceTypeArguments              = sourcesapi.AgentSourceTypeArguments
	AddLocalAgentSourceTypeArguments      = sourcesapi.AddLocalAgentSourceTypeArguments
	AgentSourceSecretQuery                = sourcesapi.AgentSourceSecretQuery
	AgentSourceSecretMutation             = sourcesapi.AgentSourceSecretMutation
	AgentSourceSecretView                 = sourcesapi.AgentSourceSecretView
	AgentSourceSecretsArguments           = sourcesapi.AgentSourceSecretsArguments
	SetAgentSourceSecretArguments         = sourcesapi.SetAgentSourceSecretArguments
	ClearAgentSourceSecretArguments       = sourcesapi.ClearAgentSourceSecretArguments
)
