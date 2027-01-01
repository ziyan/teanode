package graphaccess

import (
	"context"
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/avatar"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

// ChatSessionOf is the caller's place in the chat their conversation is for,
// or not found when they have none.
func ChatSessionOf(tx db.Transaction, user *models.User, found *models.Agent, conversation *models.AgentConversation) (*contracts.ChatSession, error) {
	chat, err := tx.GetChat(conversation.ChatID)
	if err != nil {
		return nil, err
	}
	if chat == nil {
		return nil, api.ErrNotFound
	}
	member := chat.Member(user.ID)
	if member == nil {
		return nil, api.ErrNotFound
	}
	return &contracts.ChatSession{User: user, Agent: found, Conversation: conversation, Chat: chat, Member: member}, nil
}

// IsReadableByMember says whether a message was written while the member
// was in the chat: after they joined, and before they left if they did.
func IsReadableByMember(message *models.ChatMessage, member *models.ChatMember) bool {
	if message.CreatedAt.Before(member.JoinedAt) {
		return false
	}
	return member.RemovedAt == nil || !message.CreatedAt.After(*member.RemovedAt)
}

// describeChatMembers fills in what draws a member: the address of the
// picture and the color of the initial. Whose agent is whose is told only for
// the viewer's own and for agents their owners let the others ask: an @
// addresses those, and the rest of the room need not learn that a member has
// an agent at all.
func describeChatMembers(members []*models.ChatMember, viewerUserId string) {
	for _, member := range members {
		if member.UserID != viewerUserId && !member.IsAgentAskableByOthers {
			member.AgentID, member.AgentName, member.IsAgentActive = "", "", false
		}
		if member.User != nil {
			member.AvatarURL = api.UserAvatarURL(member.User)
		}
		key := member.UserID
		if key == "" {
			key = member.Name
		}
		member.AvatarColorIndex = avatar.InitialColorIndex(key)
	}
}

// DescribeChatConversations sets the chat each of these conversations is
// for, as the person sees it. Conversations that are not a chat's are left
// as they are.
func DescribeChatConversations(tx db.Transaction, userId string, conversations []*models.AgentConversation) error {
	if err := tx.ChatViewsFor(userId, conversations); err != nil {
		return err
	}
	for _, conversation := range conversations {
		if conversation.Chat != nil {
			describeChatMembers(conversation.Chat.Members, userId)
		}
	}
	return nil
}

// ChatConversationOf is the caller's conversation for the chat as the
// operations return it.
func ChatConversationOf(ctx context.Context, userId string, conversation *models.AgentConversation) (*models.AgentConversation, error) {
	tx := api.ContextTransaction(ctx)
	refreshed, err := tx.GetAgentConversation(conversation.ID)
	if err != nil || refreshed == nil {
		return nil, err
	}
	if err := DescribeChatConversations(tx, userId, []*models.AgentConversation{refreshed}); err != nil {
		return nil, err
	}
	return refreshed, nil
}

// ChatContact is a person the caller wants in a chat with them: an account
// that can use circles and that the caller shares a circle with. Anyone else
// is not found, as a person the caller has no way to know is.
func ChatContact(tx db.Transaction, caller *models.User, userId string) (*models.User, error) {
	userId = strings.TrimSpace(userId)
	if userId == "" || userId == caller.ID {
		return nil, api.ErrNotFound
	}
	other, err := tx.GetUser(userId)
	if err != nil {
		return nil, err
	}
	if other == nil || other.Disabled() {
		return nil, api.ErrNotFound
	}
	permissions, err := tx.EffectivePermissions(other.ID)
	if err != nil {
		return nil, err
	}
	if !permissions.Has(models.PermissionCircleUse) {
		return nil, api.ErrNotFound
	}
	if shares, err := tx.SharesCircle(caller.ID, other.ID); err != nil {
		return nil, err
	} else if !shares {
		return nil, api.ErrNotFound
	}
	return other, nil
}

// RequireChatWritable says why the caller cannot say anything in the chat
// now, or nil: they left it, or it is a direct chat and the two of them no
// longer share a circle.
func RequireChatWritable(tx db.Transaction, session *contracts.ChatSession) error {
	if session.Member.IsRemoved {
		return fmt.Errorf("%w: you are no longer in this chat", api.ErrInvalidArguments)
	}
	if session.Chat.ChatKind != models.ChatKindDirect {
		return nil
	}
	for _, member := range session.Chat.Members {
		if member.UserID == session.User.ID {
			continue
		}
		if member.UserID == "" || member.IsRemoved {
			return fmt.Errorf("%w: the other person's account is gone", api.ErrInvalidArguments)
		}
		shares, err := tx.SharesCircle(session.User.ID, member.UserID)
		if err != nil {
			return err
		}
		if !shares {
			return fmt.Errorf("%w: you no longer share a circle", api.ErrInvalidArguments)
		}
	}
	return nil
}

// DescribeChatAuthors draws the authors of messages that came from a chat:
// the picture of a person, the color of the initial of both, and whether the
// message is the reader's. An agent has no picture, only its owner's color.
func DescribeChatAuthors(messages []*models.AgentMessage, users map[string]*models.User, callerUserId string) {
	for _, message := range messages {
		if message.AuthorKind == "" {
			continue
		}
		key := message.AuthorUserID
		if key == "" {
			key = message.AuthorName
		}
		message.AuthorAvatarColorIndex = avatar.InitialColorIndex(key)
		if message.AuthorKind == models.ChatAuthorPerson {
			message.AuthorAvatarURL = api.UserAvatarURL(users[message.AuthorUserID])
		}
		message.IsMine = message.AuthorUserID != "" && message.AuthorUserID == callerUserId
	}
}

// CheckEffort refuses an effort that is not low, medium, high or empty.
func CheckEffort(effort string) error {
	switch effort {
	case "", llm.EffortLow, llm.EffortMedium, llm.EffortHigh:
		return nil
	}
	return fmt.Errorf("%w: effort is low, medium or high", api.ErrInvalidArguments)
}
