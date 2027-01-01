package apigraph

import (
	"context"
	"net/http"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	chatapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/chat"
	locationapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/location"
	turnsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/turns"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeTurns() {
	self.TurnsResolver = &turnsapi.TurnsResolver{
		Database:                  self.database,
		Config:                    self.config,
		Storage:                   self.storage,
		Settings:                  self.settings,
		AgentWorker:               self.agentWorker,
		RequireAgentPerson:        self.requireAgentPerson,
		RequireConversationPerson: self.requireConversationPerson,
		RequireAccount:            self.requireAccount,
		RequireConversationUse:    requireConversationUse,
		ChatHub:                   self.chatHub,
		NewAgentOperations:        self.newAgentOperations,
		OriginOf:                  self.originOf,
		AnswerInteraction:         self.answerInteraction,
		Writing:                   self.writing,
		ImpersonatorOf:            self.impersonatorOf,
		AuditPrincipal:            self.auditPrincipal,
		UsernameOfToken:           self.usernameOfToken,
		AgentOfPerson:             self.agentOfPerson,
		HelloWait:                 helloWait,
		ReadUploads:               readUploads,
		MultipartOverhead:         multipartOverhead,
		ErrTooLarge:               errTooLarge,
		OperatorName:              operatorName,
		WriteJSON:                 writeJson,
		AvatarURL:                 avatarUrl,
		SayInChatSession: func(ctx context.Context, session *chatSession, arguments contracts.AskAgentArguments) (*contracts.AgentTurnView, error) {
			return chatapi.SayInChat(ctx, self.ChatResolver, session, arguments)
		},
		PublishChatMessageEvents: func(ctx context.Context, message *models.ChatMessage, build func(*models.ChatMember) agent.Event) {
			chatapi.PublishChatMessageEvents(ctx, self.ChatResolver, message, build)
		},
		KeepBrowserLocation: func(ctx context.Context, principal *api.Principal, answer *agent.LocationAnswer) {
			locationapi.KeepBrowserLocation(ctx, self.LocationResolver, principal, answer)
		},
	}
}

// requireAgentPerson is the caller, their agent and the operations bound to
// them, for the Ask operations.
func (self *graph) requireAgentPerson(ctx context.Context) (*api.Principal, *models.Agent, error) {
	principal, err := self.requirePermission(ctx, models.PermissionAgentUse)
	if err != nil {
		return nil, nil, err
	}
	if principal.User == nil {
		return nil, nil, api.ErrNotLoggedIn
	}
	tx := self.transaction(ctx)
	found, err := tx.GetAgentByUser(principal.User.ID)
	if err != nil {
		return nil, nil, err
	}
	if found == nil || !found.Active() {
		return nil, nil, agent.ErrUnavailable
	}
	return principal, found, nil
}

// agentWorker is the worker as the API reaches it, or nil when agents are
// off.
func (self *graph) agentWorker() *agent.Agent {
	if self.settings == nil || self.settings.Agent == nil {
		return nil
	}
	worker, ok := self.settings.Agent.(*agent.Agent)
	if !ok {
		return nil
	}
	return worker
}

func (self *graph) agentAttachmentPersonFor(response http.ResponseWriter, request *http.Request, isChatEnough bool) (*models.User, *models.Agent, bool) {
	return turnsapi.AgentAttachmentPersonFor(self.TurnsResolver, response, request, isChatEnough)
}

func (self *graph) makeAgentUpload(ctx context.Context, found *models.Agent, waiting *models.AgentAttachment) (*AgentFileUpload, error) {
	return turnsapi.MakeAgentUpload(ctx, self.TurnsResolver, found, waiting)
}

func (self *graph) agentAttachmentPerson(response http.ResponseWriter, request *http.Request) (*models.User, *models.Agent, bool) {
	return self.agentAttachmentPersonFor(response, request, false)
}

type (
	AgentAskQuery                        = turnsapi.AgentAskQuery
	AgentAskMutation                     = turnsapi.AgentAskMutation
	AgentSubscription                    = turnsapi.AgentSubscription
	ReadAgentConversationEventsArguments = turnsapi.ReadAgentConversationEventsArguments
	ListAgentConversationsArguments      = turnsapi.ListAgentConversationsArguments
	SetAgentMainConversationArguments    = turnsapi.SetAgentMainConversationArguments
	DeleteAgentConversationArguments     = turnsapi.DeleteAgentConversationArguments
	ReadAgentConversationArguments       = turnsapi.ReadAgentConversationArguments
	ReactToAgentMessageArguments         = turnsapi.ReactToAgentMessageArguments
	AgentConversationView                = turnsapi.AgentConversationView
	ReadAgentRunArguments                = turnsapi.ReadAgentRunArguments
	AgentRunView                         = turnsapi.AgentRunView
	ResolveAgentConfirmationArguments    = turnsapi.ResolveAgentConfirmationArguments
	AnswerAgentLocationArguments         = turnsapi.AnswerAgentLocationArguments
	StopAgentRunArguments                = turnsapi.StopAgentRunArguments
	RegisterAgentLiveActivityArguments   = turnsapi.RegisterAgentLiveActivityArguments
	StartAgentConversationArguments      = turnsapi.StartAgentConversationArguments
	UpdateAgentConversationArguments     = turnsapi.UpdateAgentConversationArguments
	ListAgentRunsArguments               = turnsapi.ListAgentRunsArguments
	ListAllAgentRunsArguments            = turnsapi.ListAllAgentRunsArguments
	ListFailedAgentTurnsArguments        = turnsapi.ListFailedAgentTurnsArguments
	AgentFailedTurn                      = turnsapi.AgentFailedTurn
	AgentFailedTurnPage                  = turnsapi.AgentFailedTurnPage
	AgentRunPage                         = turnsapi.AgentRunPage
	AgentRunSummary                      = turnsapi.AgentRunSummary
	AgentAttachmentUploadResult          = turnsapi.AgentAttachmentUploadResult
	AgentVoiceQuery                      = turnsapi.AgentVoiceQuery
	AgentVoiceTimingsView                = turnsapi.AgentVoiceTimingsView
	AgentVoiceView                       = turnsapi.AgentVoiceView
	ReadSpeechPiecesArguments            = turnsapi.ReadSpeechPiecesArguments
	AgentSpeakFirstMutation              = turnsapi.AgentSpeakFirstMutation
	ReportAgentPresenceArguments         = turnsapi.ReportAgentPresenceArguments
	SpeakFirstNowArguments               = turnsapi.SpeakFirstNowArguments
)
