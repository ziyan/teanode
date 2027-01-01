package apigraph

import (
	"context"
	"fmt"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	chatapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/chat"
	"github.com/ziyan/teanode/internal/chat"
	"github.com/ziyan/teanode/internal/web"
)

func (self *graph) initializeChat() {
	self.ChatResolver = &chatapi.ChatResolver{
		Database: self.database, Config: self.config, Storage: self.storage, Settings: self.settings,
		AgentWorker: self.agentWorker, ChatHub: self.chatHub, RequireCirclePerson: self.requireCirclePerson,
		NewAgentOperations: self.newAgentOperations,
	}
}

// chatHub is what carries a chat to its members, whatever the agent
// configuration is, or nil in a test that has no chats. The hub is the one
// the server made at start and handed to the settings.
func (self *graph) chatHub() *chat.Hub {
	if self.settings == nil || self.settings.Chat == nil {
		return nil
	}
	hub, ok := self.settings.Chat.(*chat.Hub)
	if !ok {
		return nil
	}
	return hub
}

// phoneNotifier is what sends a notification to a phone, or nil when the graph
// has neither a hub nor a worker. Both hold the same one in a running server.
func (self *graph) phoneNotifier() *agent.PhoneNotifier {
	if hub := self.chatHub(); hub != nil {
		return hub.Phones()
	}
	if worker := self.agentWorker(); worker != nil {
		return worker.Phones()
	}
	return nil
}

// TickChatCalls stops the ringing of the calls on this instance that have
// rung too long (chat.TickChatCalls). The server calls it every few seconds.
func TickChatCalls(ctx context.Context, component web.Component, now time.Time) error {
	built, isGraph := component.(*graph)
	if !isGraph {
		return fmt.Errorf("apigraph: not the graph")
	}
	return chatapi.TickChatCalls(ctx, built.ChatResolver, now)
}

// FailChatCallsLeftGoing ends the calls this instance held when it stopped
// (chat.FailChatCallsLeftGoing). The server calls it when it starts.
func FailChatCallsLeftGoing(ctx context.Context, component web.Component) error {
	built, isGraph := component.(*graph)
	if !isGraph {
		return fmt.Errorf("apigraph: not the graph")
	}
	return chatapi.FailChatCallsLeftGoing(ctx, built.ChatResolver)
}

type AddChatMembersArguments = chatapi.AddChatMembersArguments
type AnswerChatCallArguments = chatapi.AnswerChatCallArguments
type AnswerChatCallMediaArguments = chatapi.AnswerChatCallMediaArguments
type ChatCallArguments = chatapi.ChatCallArguments
type ChatCallDetailView = chatapi.ChatCallDetailView
type ChatCallMediaView = chatapi.ChatCallMediaView
type ChatCallMemberView = chatapi.ChatCallMemberView
type ChatCallMutation = chatapi.ChatCallMutation
type ChatCallQuery = chatapi.ChatCallQuery
type ChatCallSignalView = chatapi.ChatCallSignalView
type ChatCallSubscription = chatapi.ChatCallSubscription
type ChatCallTranscriptLine = chatapi.ChatCallTranscriptLine
type ChatCallView = chatapi.ChatCallView
type ChatMutation = chatapi.ChatMutation
type CreateGroupChatArguments = chatapi.CreateGroupChatArguments
type DeleteChatMessageArguments = chatapi.DeleteChatMessageArguments
type EditChatMessageArguments = chatapi.EditChatMessageArguments
type JoinChatCallMediaArguments = chatapi.JoinChatCallMediaArguments
type LeaveChatArguments = chatapi.LeaveChatArguments
type ListChatCallsArguments = chatapi.ListChatCallsArguments
type MarkChatReadArguments = chatapi.MarkChatReadArguments
type OpenDirectChatArguments = chatapi.OpenDirectChatArguments
type ReactInChatAsAgentArguments = chatapi.ReactInChatAsAgentArguments
type ReadGoingChatCallArguments = chatapi.ReadGoingChatCallArguments
type RemoveChatMemberArguments = chatapi.RemoveChatMemberArguments
type RenameChatArguments = chatapi.RenameChatArguments
type SayInChatArguments = chatapi.SayInChatArguments
type SayInChatAsAgentArguments = chatapi.SayInChatAsAgentArguments
type SetChatAgentAskableByOthersArguments = chatapi.SetChatAgentAskableByOthersArguments
type SetChatAgentReadingArguments = chatapi.SetChatAgentReadingArguments
type SetChatCallFeaturedArguments = chatapi.SetChatCallFeaturedArguments
type SetChatCallMutedArguments = chatapi.SetChatCallMutedArguments
type SetChatCallVideoArguments = chatapi.SetChatCallVideoArguments
type SetChatNotificationLevelArguments = chatapi.SetChatNotificationLevelArguments
type SetChatTypingArguments = chatapi.SetChatTypingArguments
type StartChatCallArguments = chatapi.StartChatCallArguments
type TranscribeChatVoiceMessageArguments = chatapi.TranscribeChatVoiceMessageArguments
