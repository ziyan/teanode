package chat

import (
	"context"
	"slices"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// ringChatCall rings the phones of the people a call rings, once it is
// committed. Their dashboards ring from ChatCallEvents.
func (self *ChatResolver) ringChatCall(ctx context.Context, session *contracts.ChatSession, chatCall *models.ChatCall, rungUserIds []string) {
	hub := self.ChatHub()
	if hub == nil || len(rungUserIds) == 0 {
		return
	}
	var rung []*models.ChatMember
	for _, member := range session.Chat.ActiveMembers() {
		if slices.Contains(rungUserIds, member.UserID) {
			rung = append(rung, member)
		}
	}
	recipients := recipientsOf(rung)
	callId, callerName, isGroup := chatCall.ID, session.Member.Name, session.Chat.ChatKind == models.ChatKindGroup
	// The group's own name, the same for everybody it rings; a direct chat
	// is named by the caller.
	chatTitle := db.ChatViewOf(session.Chat, session.User.ID).Title
	api.ContextTransaction(ctx).AfterCommit(func() {
		hub.RingChatCall(callId, callerName, chatTitle, isGroup, recipients)
	})
}

// unringChatCall tells the phones of the people given that the call no
// longer rings them, once the change is committed; exceptPhoneId is the
// phone that answered or declined, which knows already.
func (self *ChatResolver) unringChatCall(ctx context.Context, chatCall *models.ChatCall, userIds []string, exceptPhoneId string) {
	hub := self.ChatHub()
	if hub == nil || len(userIds) == 0 {
		return
	}
	chat, err := api.ContextTransaction(ctx).GetChat(chatCall.ChatID)
	if err != nil || chat == nil {
		return
	}
	var told []*models.ChatMember
	for _, member := range chat.Members {
		if slices.Contains(userIds, member.UserID) {
			told = append(told, member)
		}
	}
	recipients, callId := recipientsOf(told), chatCall.ID
	api.ContextTransaction(ctx).AfterCommit(func() { hub.UnringChatCall(callId, recipients, exceptPhoneId) })
}

// ringingUserIds are the people the call rings now. Only their phones are
// told when it stops: a VoIP push must show a call, so one sent to a phone
// that is not ringing flashes a call on its screen.
func ringingUserIds(chatCall *models.ChatCall) []string {
	var userIds []string
	for _, member := range chatCall.Members {
		if member.RingState == models.ChatCallRinging {
			userIds = append(userIds, member.UserID)
		}
	}
	return userIds
}
