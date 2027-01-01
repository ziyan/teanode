package apigraph

import (
	"context"

	"github.com/ziyan/teanode/internal/agent"
	feedapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/feed"
	turnsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/turns"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeFeed() {
	self.FeedResolver = &feedapi.FeedResolver{
		Database:           self.database,
		Storage:            self.storage,
		AgentWorker:        self.agentWorker,
		RequireAgentPerson: self.requireAgentPerson,
		Writing:            self.writing,
		OperatorName:       operatorName,
		MainConversation:   turnsapi.MainConversation,
		OwnConversation:    turnsapi.OwnConversation,
		CommandAgentRun:    turnsapi.CommandAgentRun,
		NewAgentOperations: self.newAgentOperations,
		NonNil:             nonNil,
	}
}

func (self *graph) answerInteraction(ctx context.Context, found *models.Agent, worker *agent.Agent, callId, answer string, command agent.RunCommand) (bool, error) {
	return feedapi.AnswerInteraction(ctx, self.FeedResolver, found, worker, callId, answer, command)
}

type (
	AgentAlertQuery                  = feedapi.AgentAlertQuery
	AgentAlertMutation               = feedapi.AgentAlertMutation
	ListAgentFollowUpsArguments      = feedapi.ListAgentFollowUpsArguments
	StopAgentFollowUpArguments       = feedapi.StopAgentFollowUpArguments
	AddAgentFollowUpArguments        = feedapi.AddAgentFollowUpArguments
	ListAgentAlertsArguments         = feedapi.ListAgentAlertsArguments
	MuteAgentAlertArguments          = feedapi.MuteAgentAlertArguments
	UnmuteAgentAlertArguments        = feedapi.UnmuteAgentAlertArguments
	AgentBackgroundWorkQuery         = feedapi.AgentBackgroundWorkQuery
	AgentBackgroundWorkMutation      = feedapi.AgentBackgroundWorkMutation
	ListAgentBackgroundWorkArguments = feedapi.ListAgentBackgroundWorkArguments
	GetAgentBackgroundWorkArguments  = feedapi.GetAgentBackgroundWorkArguments
	StartAgentSurveyArguments        = feedapi.StartAgentSurveyArguments
	AgentBackgroundWorkView          = feedapi.AgentBackgroundWorkView
	AgentFeedQuery                   = feedapi.AgentFeedQuery
	AgentFeedMutation                = feedapi.AgentFeedMutation
	AgentFeedSubscription            = feedapi.AgentFeedSubscription
	ListAgentFeedArguments           = feedapi.ListAgentFeedArguments
	ListAgentFeedStackArguments      = feedapi.ListAgentFeedStackArguments
	AgentFeedItemArguments           = feedapi.AgentFeedItemArguments
	ChooseAgentFeedItemArguments     = feedapi.ChooseAgentFeedItemArguments
	LikeAgentFeedItemArguments       = feedapi.LikeAgentFeedItemArguments
	DismissAgentFeedItemsArguments   = feedapi.DismissAgentFeedItemsArguments
	RestoreAgentFeedItemsArguments   = feedapi.RestoreAgentFeedItemsArguments
	WithdrawAgentFeedItemArguments   = feedapi.WithdrawAgentFeedItemArguments
	ResolveAgentFeedItemArguments    = feedapi.ResolveAgentFeedItemArguments
	UnresolveAgentFeedItemArguments  = feedapi.UnresolveAgentFeedItemArguments
	MarkAgentFeedReadArguments       = feedapi.MarkAgentFeedReadArguments
	PostAgentFeedItemArguments       = feedapi.PostAgentFeedItemArguments
	AgentFeedMedia                   = feedapi.AgentFeedMedia
	AgentFeedCameraStill             = feedapi.AgentFeedCameraStill
	AgentFeedMediaView               = feedapi.AgentFeedMediaView
	AgentFeedPageView                = feedapi.AgentFeedPageView
	AgentFeedChangeView              = feedapi.AgentFeedChangeView
	AgentFeedItemView                = feedapi.AgentFeedItemView
	AgentGoalQuery                   = feedapi.AgentGoalQuery
	AgentGoalMutation                = feedapi.AgentGoalMutation
	ListAgentGoalsArguments          = feedapi.ListAgentGoalsArguments
	GetAgentGoalArguments            = feedapi.GetAgentGoalArguments
	StartAgentGoalArguments          = feedapi.StartAgentGoalArguments
	UpdateAgentGoalArguments         = feedapi.UpdateAgentGoalArguments
	RunAgentGoalArguments            = feedapi.RunAgentGoalArguments
	TellAgentGoalArguments           = feedapi.TellAgentGoalArguments
	SetAgentGoalStateArguments       = feedapi.SetAgentGoalStateArguments
	AgentGoalView                    = feedapi.AgentGoalView
	AgentIdeaQuery                   = feedapi.AgentIdeaQuery
	AgentIdeaMutation                = feedapi.AgentIdeaMutation
	ListAgentIdeasArguments          = feedapi.ListAgentIdeasArguments
	AgentIdeaList                    = feedapi.AgentIdeaList
	ProposeAgentIdeaArguments        = feedapi.ProposeAgentIdeaArguments
	StartAgentIdeaArguments          = feedapi.StartAgentIdeaArguments
	StartedAgentIdea                 = feedapi.StartedAgentIdea
	SetAgentIdeaStatusArguments      = feedapi.SetAgentIdeaStatusArguments
	MarkAgentIdeasShownArguments     = feedapi.MarkAgentIdeasShownArguments
	AgentInteractionQuery            = feedapi.AgentInteractionQuery
	ReadAgentWaitingArguments        = feedapi.ReadAgentWaitingArguments
	AgentWaitingView                 = feedapi.AgentWaitingView
	ListAgentInteractionsArguments   = feedapi.ListAgentInteractionsArguments
)
