package apigraph

import (
	"net/http"

	"github.com/ziyan/teanode/internal/api"
	connectionsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/connections"
	turnsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/turns"
	"github.com/ziyan/teanode/internal/mcpserve"
)

func (self *graph) initializeConnections() {
	self.ConnectionsResolver = &connectionsapi.ConnectionsResolver{
		Database:            self.database,
		Config:              self.config,
		Authenticator:       self.authenticator,
		AgentWorker:         self.agentWorker,
		RequireAgentPerson:  self.requireAgentPerson,
		RequireCirclePerson: self.requireCirclePerson,
		TellAboutShare:      self.tellAboutShare,
		OwnConversation:     turnsapi.OwnConversation,
		NewAgentOperations:  self.newAgentOperations,
		OriginOf:            self.originOf,
		ImpersonatorOf:      self.impersonatorOf,
		OperatorName:        operatorName,
		AvatarURL:           avatarUrl,
		WriteJSON:           writeJson,
		MCPResults:          mcpserve.NewResultStore(self.database),
	}
}

// originOf is the address a request reached this server by: https behind a
// proxy that terminates it, as the discovery documents write it.
func (self *graph) originOf(request *http.Request) string {
	scheme := "http"
	if api.IsSecure(request, self.config.Current().Server.TrustedProxies) {
		scheme = "https"
	}
	return scheme + "://" + request.Host
}

type (
	AgentConnectionQuery            = connectionsapi.AgentConnectionQuery
	AgentConnectionMutation         = connectionsapi.AgentConnectionMutation
	AgentServerView                 = connectionsapi.AgentServerView
	ConnectAgentServerArguments     = connectionsapi.ConnectAgentServerArguments
	DisconnectAgentServerArguments  = connectionsapi.DisconnectAgentServerArguments
	BeginAgentServerOAuthArguments  = connectionsapi.BeginAgentServerOAuthArguments
	FinishAgentServerOAuthArguments = connectionsapi.FinishAgentServerOAuthArguments
	AgentReachQuery                 = connectionsapi.AgentReachQuery
	AgentReachMutation              = connectionsapi.AgentReachMutation
	AgentReachView                  = connectionsapi.AgentReachView
	SetAgentReachArguments          = connectionsapi.SetAgentReachArguments
	AgentSkillQuery                 = connectionsapi.AgentSkillQuery
	AgentSkillMutation              = connectionsapi.AgentSkillMutation
	AgentSkillView                  = connectionsapi.AgentSkillView
	AgentSkillToolView              = connectionsapi.AgentSkillToolView
	AgentSkillOffer                 = connectionsapi.AgentSkillOffer
	SearchAgentSkillsArguments      = connectionsapi.SearchAgentSkillsArguments
	InstallAgentSkillArguments      = connectionsapi.InstallAgentSkillArguments
	AgentSkillArguments             = connectionsapi.AgentSkillArguments
	SetAgentSkillEnabledArguments   = connectionsapi.SetAgentSkillEnabledArguments
	SetAgentSkillScopeArguments     = connectionsapi.SetAgentSkillScopeArguments
	AgentSkillSecretView            = connectionsapi.AgentSkillSecretView
	SetAgentSkillSecretArguments    = connectionsapi.SetAgentSkillSecretArguments
	ClearAgentSkillSecretArguments  = connectionsapi.ClearAgentSkillSecretArguments
	AgentSkillShareQuery            = connectionsapi.AgentSkillShareQuery
	AgentSkillShareMutation         = connectionsapi.AgentSkillShareMutation
	SkillShareView                  = connectionsapi.SkillShareView
	SkillShareCallView              = connectionsapi.SkillShareCallView
	ListSkillShareCallsArguments    = connectionsapi.ListSkillShareCallsArguments
	ShareSkillArguments             = connectionsapi.ShareSkillArguments
	UnshareSkillArguments           = connectionsapi.UnshareSkillArguments
	AnswerSkillShareCallArguments   = connectionsapi.AnswerSkillShareCallArguments
)
