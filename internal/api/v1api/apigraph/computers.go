package apigraph

import (
	"net/http"

	"github.com/ziyan/teanode/internal/api/v1api/apigraph/computers"
)

func (self *graph) initializeComputers() {
	self.ComputersResolver = &computers.ComputersResolver{
		HelloWait:          helloWait,
		MaximumRequestSize: maximumRequestSize,
		WriteJSON:          writeJson,
		NewSocketCredential: func(request *http.Request, token, username string) computers.SocketCredential {
			return self.newSocketCredential(request, token, username)
		},
		AgentAttachmentPersonFor:  self.agentAttachmentPersonFor,
		AgentOfPerson:             self.agentOfPerson,
		AgentWorker:               self.agentWorker,
		AnswerInteraction:         self.answerInteraction,
		Authenticator:             self.authenticator,
		Config:                    self.config,
		Database:                  self.database,
		MakeAgentUpload:           self.makeAgentUpload,
		PhoneNotifier:             self.phoneNotifier,
		RequireAgentPerson:        self.requireAgentPerson,
		RequireConversationPerson: self.requireConversationPerson,
		RequireRecallPerson:       self.requireRecallPerson,
		UsernameOfToken:           self.usernameOfToken,
		Writing:                   self.writing,
	}
}

type (
	AgentBackgroundQuery                 = computers.AgentBackgroundQuery
	AgentBackgroundMutation              = computers.AgentBackgroundMutation
	ListAgentBackgroundCommandsArguments = computers.ListAgentBackgroundCommandsArguments
	ReadAgentBackgroundCommandArguments  = computers.ReadAgentBackgroundCommandArguments
	StopAgentBackgroundCommandArguments  = computers.StopAgentBackgroundCommandArguments
	AgentBackgroundCommandView           = computers.AgentBackgroundCommandView
	AgentCodingQuery                     = computers.AgentCodingQuery
	AgentCodingMutation                  = computers.AgentCodingMutation
	ReadAgentCodingContextArguments      = computers.ReadAgentCodingContextArguments
	RecallAgentCodingMemoryArguments     = computers.RecallAgentCodingMemoryArguments
	CaptureAgentCodingSessionArguments   = computers.CaptureAgentCodingSessionArguments
	AgentCodingContext                   = computers.AgentCodingContext
	AgentCodingSession                   = computers.AgentCodingSession
	AgentComputerQuery                   = computers.AgentComputerQuery
	AgentComputersView                   = computers.AgentComputersView
	AgentComputerView                    = computers.AgentComputerView
	AgentHerdrQuery                      = computers.AgentHerdrQuery
	AgentHerdrMutation                   = computers.AgentHerdrMutation
	ListAgentHerdrSessionsArguments      = computers.ListAgentHerdrSessionsArguments
	ReadAgentHerdrSessionArguments       = computers.ReadAgentHerdrSessionArguments
	ReadAgentHerdrSubagentsArguments     = computers.ReadAgentHerdrSubagentsArguments
	ReadAgentHerdrFileArguments          = computers.ReadAgentHerdrFileArguments
	AgentHerdrFileView                   = computers.AgentHerdrFileView
	ReadAgentHerdrScreenArguments        = computers.ReadAgentHerdrScreenArguments
	SendAgentHerdrSessionArguments       = computers.SendAgentHerdrSessionArguments
	WaitAgentHerdrSessionArguments       = computers.WaitAgentHerdrSessionArguments
	AnswerAgentHerdrQuestionArguments    = computers.AnswerAgentHerdrQuestionArguments
	WatchAgentHerdrSessionArguments      = computers.WatchAgentHerdrSessionArguments
	OpenAgentHerdrSessionArguments       = computers.OpenAgentHerdrSessionArguments
	FocusAgentHerdrSessionArguments      = computers.FocusAgentHerdrSessionArguments
	InterruptAgentHerdrSessionArguments  = computers.InterruptAgentHerdrSessionArguments
	PressAgentHerdrKeysArguments         = computers.PressAgentHerdrKeysArguments
	CloseAgentHerdrSessionArguments      = computers.CloseAgentHerdrSessionArguments
	SetUpAgentHerdrHooksArguments        = computers.SetUpAgentHerdrHooksArguments
	AgentHerdrListView                   = computers.AgentHerdrListView
	AgentHerdrSessionView                = computers.AgentHerdrSessionView
	AgentHerdrQuestionView               = computers.AgentHerdrQuestionView
	AgentHerdrQuestionOptionView         = computers.AgentHerdrQuestionOptionView
	AgentHerdrTurnView                   = computers.AgentHerdrTurnView
	AgentHerdrTurnFileView               = computers.AgentHerdrTurnFileView
	AgentHerdrReadView                   = computers.AgentHerdrReadView
	AgentHerdrSubagentView               = computers.AgentHerdrSubagentView
	AgentHerdrSubagentsView              = computers.AgentHerdrSubagentsView
	AgentHerdrScreenView                 = computers.AgentHerdrScreenView
	AgentHerdrWaitView                   = computers.AgentHerdrWaitView
	AgentHerdrAnswerView                 = computers.AgentHerdrAnswerView
	AgentHerdrSetupView                  = computers.AgentHerdrSetupView
	AgentPhoneQuery                      = computers.AgentPhoneQuery
	AgentPhoneMutation                   = computers.AgentPhoneMutation
	AgentPhoneList                       = computers.AgentPhoneList
	AgentPhoneView                       = computers.AgentPhoneView
	RegisterAgentPhoneArguments          = computers.RegisterAgentPhoneArguments
	UpdateAgentPhoneArguments            = computers.UpdateAgentPhoneArguments
	AgentPhoneArguments                  = computers.AgentPhoneArguments
	AgentTabQuery                        = computers.AgentTabQuery
	AgentTabMutation                     = computers.AgentTabMutation
	HandBackAgentTabArguments            = computers.HandBackAgentTabArguments
	AgentTabView                         = computers.AgentTabView
	AgentTeamQuery                       = computers.AgentTeamQuery
	AgentTeamMutation                    = computers.AgentTeamMutation
	CodingProjectArguments               = computers.CodingProjectArguments
	GetCodingProjectArguments            = computers.GetCodingProjectArguments
	ListCodingQuestionsArguments         = computers.ListCodingQuestionsArguments
	ListCodingPromptsArguments           = computers.ListCodingPromptsArguments
	CodingPromptPage                     = computers.CodingPromptPage
	SaveCodingProjectArguments           = computers.SaveCodingProjectArguments
	OrderCodingProjectsArguments         = computers.OrderCodingProjectsArguments
	PublishCodingFactsArguments          = computers.PublishCodingFactsArguments
	ReportCodingProjectArguments         = computers.ReportCodingProjectArguments
	CodingProjectReported                = computers.CodingProjectReported
	AskCodingQuestionArguments           = computers.AskCodingQuestionArguments
	CodingQuestionArguments              = computers.CodingQuestionArguments
	AnswerCodingQuestionArguments        = computers.AnswerCodingQuestionArguments
	AssignCodingWorkArguments            = computers.AssignCodingWorkArguments
	OpenCodingSessionArguments           = computers.OpenCodingSessionArguments
	RetireCodingSessionArguments         = computers.RetireCodingSessionArguments
	CancelCodingAssignmentArguments      = computers.CancelCodingAssignmentArguments
	WatchCodingTeamArguments             = computers.WatchCodingTeamArguments
	ReportCodingProgressArguments        = computers.ReportCodingProgressArguments
	AskCodingLeadArguments               = computers.AskCodingLeadArguments
)
