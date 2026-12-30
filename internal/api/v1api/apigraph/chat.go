package apigraph

import (
	"context"
	"errors"
	"fmt"
	"github.com/ziyan/teanode/internal/config"
	"slices"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/avatar"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/util/ratelimit"
)

// Chats: conversations with people in them. A chat is shown and used as a
// conversation, through the operations a conversation with the agent has
// (ListAgentConversations, ReadAgentConversation, AgentConversationEvents,
// AskAgent and ReactToAgentMessage in agent_ask.go), and these are the
// operations only a chat needs. What the people and their agents say is stored
// once, in the chat, and each member has their own conversation of the kind
// chat that points at it; every operation here names that conversation, or a
// message, and the caller's place in the chat is found from it.
//
// Every operation needs circle:use and none needs the agent to be on. A chat
// the caller is not in, or is not theirs, is not found. A person who left
// reads the chat up to the time they left and writes nothing more.
// docs/decisions/20261016-a-chat-is-a-conversation-with-people-in-it.md says
// why, and docs/subsystems/conversations.md how a chat is stored and read.

// ChatMutation changes chats, and what is said in them.
type ChatMutation interface {
	// The caller's direct chat with somebody they share a circle with, made
	// when there is none and the same one every time, as the caller's
	// conversation. Needs circle:use.
	OpenDirectChat(ctx context.Context, arguments OpenDirectChatArguments) (*models.AgentConversation, error)

	// Make a group chat with the caller as its first admin, and people who
	// each share a circle with the caller as members. Needs circle:use.
	CreateGroupChat(ctx context.Context, arguments CreateGroupChatArguments) (*models.AgentConversation, error)

	// Change a group chat's title. Needs the caller to be an admin of a group
	// chat that is not a circle's.
	RenameChat(ctx context.Context, arguments RenameChatArguments) (*models.AgentConversation, error)

	// Put people in a group chat, each sharing a circle with the caller. They
	// read it from now on. Needs the caller to be an admin of a group chat
	// that is not a circle's.
	AddChatMembers(ctx context.Context, arguments AddChatMembersArguments) (*models.AgentConversation, error)

	// Take a person out of a group chat. Needs the caller to be an admin of a
	// group chat that is not a circle's.
	RemoveChatMember(ctx context.Context, arguments RemoveChatMemberArguments) (*models.AgentConversation, error)

	// Leave a group chat that is not a circle's. The chat stays readable up to
	// the time of leaving.
	LeaveChat(ctx context.Context, arguments LeaveChatArguments) (bool, error)

	// Change what a message of the caller's says. The others are told it was
	// edited.
	EditChatMessage(ctx context.Context, arguments EditChatMessageArguments) (*models.AgentMessage, error)

	// Delete a message: the caller's own, or any in a group chat the caller
	// is an admin of. The others are told, and see that it was deleted.
	DeleteChatMessage(ctx context.Context, arguments DeleteChatMessageArguments) (bool, error)

	// Write the words of a voice message that has none (its sender's agent
	// could not pay for them, or they failed), paid by the caller's agent.
	// The words are the message's, shown to every member, who are told.
	TranscribeChatVoiceMessage(ctx context.Context, arguments TranscribeChatVoiceMessageArguments) (*models.AgentMessage, error)

	// Say the caller has read a chat through a message. The mark moves
	// forward and never back; it answers whether it moved. The others are
	// told.
	MarkChatRead(ctx context.Context, arguments MarkChatReadArguments) (bool, error)

	// Choose what the caller's phone is told of in a chat: every message
	// (all), only one that mentions them by name or mentions everybody
	// (mentions), or nothing (off). It stays until they change it.
	SetChatNotificationLevel(ctx context.Context, arguments SetChatNotificationLevelArguments) (*models.AgentConversation, error)

	// Tell the others the caller is writing. Nothing is stored.
	SetChatTyping(ctx context.Context, arguments SetChatTypingArguments) (bool, error)

	// Say something in a chat as the caller, under their own name, for a
	// program or the agent's tool writing for them: the words alone, an @
	// before a member's name in them mentioning that member. It asks no
	// agent; AskAgent does that.
	SayInChat(ctx context.Context, arguments SayInChatArguments) (*models.AgentMessage, error)

	// Say something in a chat as the caller's agent, under its name, for the
	// agent's own tool. Needs the agent to be on.
	SayInChatAsAgent(ctx context.Context, arguments SayInChatAsAgentArguments) (*models.AgentMessage, error)

	// Put the caller's agent's emoji on a message of a chat the caller is in,
	// replacing its own, or with an empty emoji take it away, for the agent's
	// own tool. The others are told. Needs the agent to be on.
	ReactInChatAsAgent(ctx context.Context, arguments ReactInChatAsAgentArguments) (bool, error)

	// Make the caller's agent remember a chat from now on, as a knowledge
	// source, or stop. Needs circle:use.
	SetChatAgentReading(ctx context.Context, arguments SetChatAgentReadingArguments) (*models.AgentConversation, error)

	// Let the others in a chat address the caller's agent there, or stop
	// them. Needs circle:use.
	SetChatAgentAskableByOthers(ctx context.Context, arguments SetChatAgentAskableByOthersArguments) (*models.AgentConversation, error)
}

// OpenDirectChatArguments name the person.
type OpenDirectChatArguments struct {
	UserID string `json:"userId"`
}

// CreateGroupChatArguments name the group and its people.
type CreateGroupChatArguments struct {
	// What to call it, at most 100 characters; may be empty
	Title   string   `json:"title" graphapi:"nullable"`
	UserIDs []string `json:"userIds"`
}

// RenameChatArguments name the chat by the caller's conversation.
type RenameChatArguments struct {
	ConversationID string `json:"conversationId"`
	Title          string `json:"title"`
}

// AddChatMembersArguments name the people to put in.
type AddChatMembersArguments struct {
	ConversationID string   `json:"conversationId"`
	UserIDs        []string `json:"userIds"`
}

// RemoveChatMemberArguments name the person to take out.
type RemoveChatMemberArguments struct {
	ConversationID string `json:"conversationId"`
	UserID         string `json:"userId"`
}

// LeaveChatArguments name the chat by the caller's conversation.
type LeaveChatArguments struct {
	ConversationID string `json:"conversationId"`
}

// TranscribeChatVoiceMessageArguments name the voice message.
type TranscribeChatVoiceMessageArguments struct {
	MessageID string `json:"messageId"`
}

// EditChatMessageArguments name the message and what it should say.
type EditChatMessageArguments struct {
	MessageID string `json:"messageId"`
	Message   string `json:"message"`
}

// DeleteChatMessageArguments name the message.
type DeleteChatMessageArguments struct {
	MessageID string `json:"messageId"`
}

// MarkChatReadArguments name the newest message the caller has read.
type MarkChatReadArguments struct {
	ConversationID   string `json:"conversationId"`
	ThroughMessageID string `json:"throughMessageId"`
}

// SetChatNotificationLevelArguments name the chat by the caller's
// conversation, and the level: all, mentions or off.
type SetChatNotificationLevelArguments struct {
	ConversationID    string `json:"conversationId"`
	NotificationLevel string `json:"notificationLevel"`
}

// SetChatTypingArguments name the chat by the caller's conversation.
type SetChatTypingArguments struct {
	ConversationID string `json:"conversationId"`
}

// ReactInChatAsAgentArguments name the message and the emoji.
type ReactInChatAsAgentArguments struct {
	MessageID string `json:"messageId"`

	// One emoji; empty takes the agent's reaction away
	Emoji string `json:"emoji"`
}

// SayInChatArguments name the chat, the words and, when they answer one, the
// message replied to.
type SayInChatArguments struct {
	ConversationID   string `json:"conversationId"`
	Message          string `json:"message"`
	ReplyToMessageID string `json:"replyToMessageId" graphapi:"nullable"`
}

// SayInChatAsAgentArguments name the chat and the words.
type SayInChatAsAgentArguments struct {
	ConversationID string `json:"conversationId"`
	Message        string `json:"message"`
}

// chatRateLimits are the limits on what one person does in chats on this
// instance, kept in memory: a runaway script is stopped, nobody typing is.
type chatRateLimits struct {
	messages *ratelimit.Registry
	typing   *ratelimit.Registry
}

// newChatRateLimits makes them; messagesPerSecond is how fast a spent allowance
// comes back.
func newChatRateLimits(messagesPerSecond float64) *chatRateLimits {
	return &chatRateLimits{
		// Bursts of up to a minute's worth.
		messages: ratelimit.NewRegistry(messagesPerSecond, models.ChatMessagesPerMinute, 10000, 5*time.Minute),
		// A notice that someone is typing at most every two seconds.
		typing: ratelimit.NewRegistry(0.5, 1, 10000, time.Minute),
	}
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
			member.AvatarURL = avatarUrl(member.User)
		}
		key := member.UserID
		if key == "" {
			key = member.Name
		}
		member.AvatarColorIndex = avatar.InitialColorIndex(key)
	}
}

// describeChatConversations sets the chat each of these conversations is
// for, as the person sees it. Conversations that are not a chat's are left
// as they are.
func describeChatConversations(tx db.Transaction, userId string, conversations []*models.AgentConversation) error {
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

// chatConversationOf is the caller's conversation for the chat as the
// operations return it.
func (self *graph) chatConversationOf(ctx context.Context, userId string, conversation *models.AgentConversation) (*models.AgentConversation, error) {
	tx := self.transaction(ctx)
	refreshed, err := tx.GetAgentConversation(conversation.ID)
	if err != nil || refreshed == nil {
		return nil, err
	}
	if err := describeChatConversations(tx, userId, []*models.AgentConversation{refreshed}); err != nil {
		return nil, err
	}
	return refreshed, nil
}

// chatContact is a person the caller wants in a chat with them: an account
// that can use circles and that the caller shares a circle with. Anyone else
// is not found, as a person the caller has no way to know is.
func (self *graph) chatContact(tx db.Transaction, caller *models.User, userId string) (*models.User, error) {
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

func (self *graph) OpenDirectChat(ctx context.Context, arguments OpenDirectChatArguments) (*models.AgentConversation, error) {
	user, found, err := self.requireChatPerson(ctx)
	if err != nil {
		return nil, err
	}
	tx := self.transaction(ctx)
	otherId := strings.TrimSpace(arguments.UserID)
	if otherId == user.ID {
		return nil, fmt.Errorf("%w: a chat is with somebody else", api.ErrInvalidArguments)
	}
	// A chat that exists can be opened by either of its people even once they
	// share no circle: it is theirs to read.
	existing, err := tx.GetDirectChat(user.ID, otherId)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		if _, err := self.chatContact(tx, user, otherId); err != nil {
			return nil, err
		}
	}
	chat, err := tx.OpenDirectChat(user.ID, otherId)
	if err != nil {
		return nil, translateError(err)
	}
	conversation, err := tx.EnsureChatConversation(found.ID, chat.ID)
	if err != nil {
		return nil, translateError(err)
	}
	// The other person has a new chat in their list.
	if existing == nil {
		if err := self.publishChatMembersChanged(ctx, chat.ID); err != nil {
			return nil, err
		}
	}
	return self.chatConversationOf(ctx, user.ID, conversation)
}

func (self *graph) CreateGroupChat(ctx context.Context, arguments CreateGroupChatArguments) (*models.AgentConversation, error) {
	user, found, err := self.requireChatPerson(ctx)
	if err != nil {
		return nil, err
	}
	tx := self.transaction(ctx)
	userIds := []string{}
	for _, userId := range arguments.UserIDs {
		other, err := self.chatContact(tx, user, userId)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(userIds, other.ID) {
			userIds = append(userIds, other.ID)
		}
	}
	if len(userIds) == 0 {
		return nil, fmt.Errorf("%w: a group chat needs somebody besides you", api.ErrInvalidArguments)
	}
	chat, err := tx.CreateGroupChat(user.ID, arguments.Title, userIds)
	if err != nil {
		return nil, translateError(err)
	}
	conversation, err := tx.EnsureChatConversation(found.ID, chat.ID)
	if err != nil {
		return nil, translateError(err)
	}
	log.Noticef("%s made a group chat with %d others", user.Username, len(userIds))
	if err := self.publishChatMembersChanged(ctx, chat.ID); err != nil {
		return nil, err
	}
	return self.chatConversationOf(ctx, user.ID, conversation)
}

// requireGroupAdmin is a session in which the caller may change who is in a
// group chat and what it is called: an admin of a group chat that is not a
// circle's, still in it.
func requireGroupAdmin(session *chatSession) error {
	switch {
	case session.Chat.IsCircleChat():
		return fmt.Errorf("%w: a circle's chat follows the circle; change the circle instead", api.ErrInvalidArguments)
	case session.Chat.ChatKind != models.ChatKindGroup:
		return fmt.Errorf("%w: a direct chat is between two people and has nothing to change", api.ErrInvalidArguments)
	case session.Member.IsRemoved:
		return fmt.Errorf("%w: you are no longer in this chat", api.ErrInvalidArguments)
	case session.Member.MemberRole != models.MemberRoleAdmin:
		return fmt.Errorf("%w: only an admin of this chat can do that", api.ErrPermissionDenied)
	}
	return nil
}

func (self *graph) RenameChat(ctx context.Context, arguments RenameChatArguments) (*models.AgentConversation, error) {
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return nil, err
	}
	if err := requireGroupAdmin(session); err != nil {
		return nil, err
	}
	if _, err := self.transaction(ctx).RenameChat(session.Chat.ID, arguments.Title); err != nil {
		return nil, translateError(err)
	}
	self.publishChatEvents(ctx, session.Chat.ID, func(member *models.ChatMember) agent.Event {
		return agent.Event{Kind: agent.EventTitled, Text: strings.TrimSpace(arguments.Title)}
	})
	return self.chatConversationOf(ctx, session.User.ID, session.Conversation)
}

func (self *graph) AddChatMembers(ctx context.Context, arguments AddChatMembersArguments) (*models.AgentConversation, error) {
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return nil, err
	}
	if err := requireGroupAdmin(session); err != nil {
		return nil, err
	}
	tx := self.transaction(ctx)
	userIds := []string{}
	for _, userId := range arguments.UserIDs {
		other, err := self.chatContact(tx, session.User, userId)
		if err != nil {
			return nil, err
		}
		userIds = append(userIds, other.ID)
	}
	if len(userIds) == 0 {
		return nil, fmt.Errorf("%w: say whom to add", api.ErrInvalidArguments)
	}
	if _, err := tx.AddChatMembers(session.Chat.ID, userIds); err != nil {
		return nil, translateError(err)
	}
	if err := self.publishChatMembersChanged(ctx, session.Chat.ID); err != nil {
		return nil, err
	}
	return self.chatConversationOf(ctx, session.User.ID, session.Conversation)
}

func (self *graph) RemoveChatMember(ctx context.Context, arguments RemoveChatMemberArguments) (*models.AgentConversation, error) {
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return nil, err
	}
	if err := requireGroupAdmin(session); err != nil {
		return nil, err
	}
	userId := strings.TrimSpace(arguments.UserID)
	if member := session.Chat.Member(userId); member == nil || member.IsRemoved {
		return nil, api.ErrNotFound
	}
	remaining, err := self.transaction(ctx).RemoveChatMember(session.Chat.ID, userId)
	if err != nil {
		return nil, translateError(err)
	}
	if remaining == nil {
		return nil, api.ErrNotFound
	}
	if err := self.publishChatMembersChanged(ctx, session.Chat.ID, userId); err != nil {
		return nil, err
	}
	return self.chatConversationOf(ctx, session.User.ID, session.Conversation)
}

func (self *graph) LeaveChat(ctx context.Context, arguments LeaveChatArguments) (bool, error) {
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return false, err
	}
	switch {
	case session.Chat.IsCircleChat():
		return false, fmt.Errorf("%w: a circle's chat follows the circle; leave the circle instead", api.ErrInvalidArguments)
	case session.Chat.ChatKind != models.ChatKindGroup:
		return false, fmt.Errorf("%w: you cannot leave a direct chat", api.ErrInvalidArguments)
	case session.Member.IsRemoved:
		return false, fmt.Errorf("%w: you are no longer in this chat", api.ErrInvalidArguments)
	}
	if _, err := self.transaction(ctx).RemoveChatMember(session.Chat.ID, session.User.ID); err != nil {
		return false, translateError(err)
	}
	if err := self.publishChatMembersChanged(ctx, session.Chat.ID, session.User.ID); err != nil {
		return false, err
	}
	return true, nil
}

// requireChatWritable says why the caller cannot say anything in the chat
// now, or nil: they left it, or it is a direct chat and the two of them no
// longer share a circle.
func (self *graph) requireChatWritable(tx db.Transaction, session *chatSession) error {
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

// chatMessageFor is a chat message as the caller reads it: the author drawn,
// and whether it is the caller's. conversationId is the caller's.
func (self *graph) chatMessageFor(tx db.Transaction, message *models.ChatMessage, quoted map[string]*models.ChatMessage, conversationId, callerUserId string) (*models.AgentMessage, error) {
	converted := db.ChatMessageAsAgentMessage(message, conversationId, quoted)
	users, err := tx.GetUsersByID([]string{message.AuthorUserID})
	if err != nil {
		return nil, err
	}
	describeChatAuthors([]*models.AgentMessage{converted}, users, callerUserId)
	return converted, nil
}

// describeChatAuthors draws the authors of messages that came from a chat:
// the picture of a person, the color of the initial of both, and whether the
// message is the reader's. An agent has no picture, only its owner's color.
func describeChatAuthors(messages []*models.AgentMessage, users map[string]*models.User, callerUserId string) {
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
			message.AuthorAvatarURL = avatarUrl(users[message.AuthorUserID])
		}
		message.IsMine = message.AuthorUserID != "" && message.AuthorUserID == callerUserId
	}
}

// withoutQuoteBeforeJoining is the member's copy of a reply without the words
// of the message it is to, when that was said before they joined: the reply
// still says which message it is to. The copy is shallow, so the references
// are copied before they are changed.
func withoutQuoteBeforeJoining(copied *models.AgentMessage, member *models.ChatMember, repliedAt time.Time) *models.AgentMessage {
	if repliedAt.IsZero() || !repliedAt.Before(member.JoinedAt) || len(copied.References) == 0 {
		return copied
	}
	references := slices.Clone(copied.References)
	for index := range references {
		references[index].QuotedText = ""
	}
	copied.References = references
	return copied
}

// copyForMember is the message as another member's conversation shows it: in
// that member's conversation, and theirs only when they wrote it.
func copyForMember(message *models.AgentMessage, member *models.ChatMember) *models.AgentMessage {
	copied := *message
	copied.ConversationID = member.ConversationID
	copied.IsMine = message.AuthorUserID != "" && message.AuthorUserID == member.UserID
	return &copied
}

// publishChatEvents tells everybody in the chat now, once the change is
// committed, with an event of each one's own: the event is addressed to the
// member's conversation, and the function given builds its contents. A person
// who is not in the chat is not told.
func (self *graph) publishChatEvents(ctx context.Context, chatId string, build func(member *models.ChatMember) agent.Event) {
	hub := self.chatHub()
	if hub == nil {
		return
	}
	tx := self.transaction(ctx)
	chat, err := tx.GetChat(chatId)
	if err != nil || chat == nil {
		return
	}
	events := eventsForMembers(chat.Members, build)
	tx.AfterCommit(func() { hub.PublishChatEvents(events) })
}

// publishChatMessageEvents is publishChatEvents for a change to one message
// (edited, deleted, reacted): told only to the members the message is readable
// by, because a person who joined after it was said was never shown it, and an
// edit would hand them its new words, a reaction its context.
func (self *graph) publishChatMessageEvents(ctx context.Context, message *models.ChatMessage, build func(member *models.ChatMember) agent.Event) {
	self.publishChatEvents(ctx, message.ChatID, func(member *models.ChatMember) agent.Event {
		if !isReadableByMember(message, member) {
			return agent.Event{}
		}
		return build(member)
	})
}

// requireChatAttachmentRoom refuses files that would take the person past what
// one person keeps of the files they send in chats. A message with files stays
// until somebody deletes it and the others in the chat read them, so they are
// not swept like a file handed to the agent, and without a bound one account
// fills the server's storage a message at a time.
func (self *graph) requireChatAttachmentRoom(tx db.Transaction, agentId string, newBytes int64) error {
	if newBytes <= 0 {
		return nil
	}
	most := int64(config.MaxChatAttachmentAccountBytes)
	kept, err := tx.ChatAttachmentBytes(agentId)
	if err != nil {
		return err
	}
	if kept+newBytes <= most {
		return nil
	}
	return fmt.Errorf("%w: you keep %s of files you sent in chats, and these %s would take you past the %s each person may keep; delete old messages with files, in the chats they were sent in, to make room",
		api.ErrInvalidArguments, sizeInWords(kept), sizeInWords(newBytes), sizeInWords(most))
}

// sizeInWords is a size as a person reads it: 1.5 GB, 12.0 MB, 300 kB.
func sizeInWords(size int64) string {
	switch {
	case size >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(size)/float64(1<<30))
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/float64(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.0f kB", float64(size)/float64(1<<10))
	}
	return fmt.Sprintf("%d bytes", size)
}

// chatSaying is what the caller says in a chat: the words, the files and the
// message it replies to, whom it mentions, and whether the caller's agent says
// it under its own name.
type chatSaying struct {
	body             string
	attachmentIds    []string
	replyToMessageId string
	isByAgent        bool
	mentionedUserIds []string
	isAllMentioned   bool

	// isVoiceMessage says the one file in attachmentIds is the recording of a
	// voice message, with nothing else in it.
	isVoiceMessage bool
}

// postChatMessage stores what the caller said in a chat, tells the members,
// and notifies their phones. As the agent, the message is the agent's under
// its name and the caller is its owner. Only members in the chat now are
// mentioned; anybody else named is left out.
func (self *graph) postChatMessage(ctx context.Context, session *chatSession, saying chatSaying) (*models.AgentMessage, error) {
	body, attachmentIds, replyToMessageId, isByAgent := saying.body, saying.attachmentIds, saying.replyToMessageId, saying.isByAgent
	tx := self.transaction(ctx)
	if err := self.requireChatWritable(tx, session); err != nil {
		return nil, err
	}
	if !self.chatLimits().messages.Allow(session.User.ID) {
		return nil, api.ErrTooManyRequests
	}
	attachmentIds = slices.DeleteFunc(slices.Clone(attachmentIds), func(id string) bool { return strings.TrimSpace(id) == "" })
	if err := models.ValidateChatMessageBody(body, len(attachmentIds) > 0); err != nil {
		return nil, translateError(err)
	}
	if saying.isVoiceMessage {
		if strings.TrimSpace(body) != "" || len(attachmentIds) != 1 || isByAgent || len(saying.mentionedUserIds) > 0 || saying.isAllMentioned {
			return nil, fmt.Errorf("%w: a voice message is one recording, with no words and no mention", api.ErrInvalidArguments)
		}
	}
	// The files are the caller's own uploads, not sent with any message yet.
	attachments, err := tx.GetAgentAttachments(attachmentIds)
	if err != nil {
		return nil, err
	}
	if len(attachments) != len(attachmentIds) {
		return nil, fmt.Errorf("%w: an attachment is missing", api.ErrInvalidArguments)
	}
	var attachedBytes int64
	for _, attachment := range attachments {
		if attachment.AgentID != session.Agent.ID || attachment.MessageID != "" {
			return nil, api.ErrNotFound
		}
		attachedBytes += attachment.Size
		if saying.isVoiceMessage && attachment.AudioDurationMS <= 0 {
			return nil, fmt.Errorf("%w: that file was not uploaded as a voice message", api.ErrInvalidArguments)
		}
	}
	if err := self.requireChatAttachmentRoom(tx, session.Agent.ID, attachedBytes); err != nil {
		return nil, err
	}
	// A reply is to a message the caller could read: what was said before they
	// joined is not theirs to quote.
	if replyToMessageId = strings.TrimSpace(replyToMessageId); replyToMessageId != "" {
		if replied, err := tx.GetChatMessage(replyToMessageId); err != nil {
			return nil, err
		} else if replied != nil && replied.ChatID == session.Chat.ID && !isReadableByMember(replied, session.Member) {
			return nil, api.ErrNotFound
		}
	}
	message := &models.ChatMessage{
		ChatID:           session.Chat.ID,
		AuthorUserID:     session.User.ID,
		AuthorName:       session.User.DisplayName(),
		Body:             strings.TrimRight(body, " \t\r\n"),
		ReplyToMessageID: strings.TrimSpace(replyToMessageId),
		MentionedUserIDs: mentionedMembersOf(session.Chat, saying.mentionedUserIds),
		IsAllMentioned:   saying.isAllMentioned,
	}
	if saying.isVoiceMessage {
		message.IsVoiceMessage = true
		// Every voice message gets its words, for the people and the agents
		// who read the chat, paid by the sender's agent or else another
		// member's. Whether anyone can is settled now, so that a client draws
		// "transcribing" only for a message that will get them.
		message.TranscriptState = models.VoiceTranscriptOff
		if worker := self.agentWorker(); worker != nil {
			payer, err := worker.VoiceMessagePayer(tx, session.Chat, session.User.ID)
			if err != nil {
				return nil, err
			}
			if payer != nil {
				message.TranscriptState = models.VoiceTranscriptWaiting
			}
		}
	}
	for _, attachment := range attachments {
		message.Attachments = append(message.Attachments, *attachment)
	}
	if isByAgent {
		message.AuthorAgentID = session.Agent.ID
		message.AuthorName = session.Agent.DisplayName()
	}
	stored, err := tx.AppendChatMessage(message)
	if err != nil {
		return nil, translateError(err)
	}
	if err := tx.ClaimAgentAttachments(attachmentIds, session.Conversation.ID, stored.ID); err != nil {
		return nil, err
	}
	// Re-read with the claim in place so what is shown carries the message.
	stored.Attachments = message.Attachments
	for index := range stored.Attachments {
		stored.Attachments[index].MessageID = stored.ID
		stored.Attachments[index].AgentID = ""
	}
	quoted := map[string]*models.ChatMessage{}
	var repliedAt time.Time
	if stored.ReplyToMessageID != "" {
		if replied, err := tx.GetChatMessage(stored.ReplyToMessageID); err == nil && replied != nil {
			quoted[replied.ID] = replied
			repliedAt = replied.CreatedAt
		}
	}
	shown, err := self.chatMessageFor(tx, stored, quoted, session.Conversation.ID, session.User.ID)
	if err != nil {
		return nil, err
	}
	self.publishSaid(ctx, session, shown, repliedAt)
	return shown, nil
}

// mentionedMembersOf are the people a message mentions among those asked
// for: members in the chat now, each once, in the order given.
func mentionedMembersOf(chat *models.Chat, userIds []string) []string {
	var mentioned []string
	for _, userId := range userIds {
		userId = strings.TrimSpace(userId)
		if member := chat.Member(userId); member == nil || member.IsRemoved || slices.Contains(mentioned, userId) {
			continue
		}
		mentioned = append(mentioned, userId)
	}
	return mentioned
}

// publishSaid tells the members what was said, and their phones, once it is
// committed. repliedAt is when the message it replies to was said, zero for
// none: a member who joined after that is not shown what it said.
func (self *graph) publishSaid(ctx context.Context, session *chatSession, shown *models.AgentMessage, repliedAt time.Time) {
	tx := self.transaction(ctx)
	// The words of a voice message are written once it is committed, whether
	// or not anyone is listening for events.
	if shown.IsVoiceMessage && shown.TranscriptState == models.VoiceTranscriptWaiting {
		if worker := self.agentWorker(); worker != nil {
			messageId := shown.ID
			tx.AfterCommit(func() { worker.TranscribeVoiceMessageSoon(messageId) })
		}
	}
	hub := self.chatHub()
	if hub == nil {
		return
	}
	events := []agent.Event{}
	for _, member := range session.Chat.ActiveMembers() {
		if member.ConversationID == "" {
			continue
		}
		events = append(events, agent.Event{Kind: agent.EventSaid, ConversationID: member.ConversationID, MessageID: shown.ID, Message: withoutQuoteBeforeJoining(copyForMember(shown, member), member, repliedAt)})
		// What a person writes they have read; what their agent writes, they
		// have yet to.
		if shown.AuthorKind == models.ChatAuthorPerson {
			events = append(events, agent.Event{Kind: agent.EventRead, ConversationID: member.ConversationID, MessageID: shown.ID, UserID: session.User.ID})
		}
	}
	recipients := recipientsOf(session.Chat.Members)
	title, isGroup := db.ChatViewOf(session.Chat, session.User.ID).Title, session.Chat.ChatKind == models.ChatKindGroup
	notified := *shown
	tx.AfterCommit(func() {
		hub.PublishChatEvents(events)
		notifyChatMessage(hub, &notified, title, isGroup, recipients)
	})
}

// sayInChat is AskAgent in a chat: the words are stored as the caller's
// message and published. They start a turn only of an agent they address, as
// internal/chat decides; the run of the caller's own agent is answered, for
// the caller to follow.
func (self *graph) sayInChat(ctx context.Context, session *chatSession, arguments AskAgentArguments) (*AgentTurnView, error) {
	// A read-only client asks the agent with its changing tools left out; it
	// has nothing to leave out here, and what it writes goes to other people.
	if arguments.ReadOnly {
		return nil, fmt.Errorf("%w: a read-only client does not write to other people", api.ErrInvalidArguments)
	}
	replyTo := ""
	for _, reference := range arguments.References {
		if id := strings.TrimSpace(reference.AgentMessageID); id != "" {
			replyTo = id
			break
		}
	}
	// Before the words are stored: a message that is said and then fails to
	// start the turn it asked for is said all the same.
	if err := checkEffort(arguments.Effort); err != nil {
		return nil, err
	}
	voiceMessageAttachmentId := strings.TrimSpace(arguments.VoiceMessageAttachmentID)
	isVoiceMessage := voiceMessageAttachmentId != ""
	attachmentIds := arguments.AttachmentIDs
	var addressed []string
	if isVoiceMessage {
		// The recording named among the files too is still the one file.
		attachmentIds = slices.DeleteFunc(slices.Clone(attachmentIds), func(id string) bool {
			id = strings.TrimSpace(id)
			return id == "" || id == voiceMessageAttachmentId
		})
		// A recording is said to the people in the chat. It is not read by an
		// agent until it has words, so it addresses none, and a reply to an
		// agent's message is not an address either.
		if strings.TrimSpace(arguments.Message) != "" || len(attachmentIds) > 0 || len(arguments.AddressedAgentIDs) > 0 || arguments.ShouldAddressOwnAgent ||
			len(arguments.MentionedUserIDs) > 0 || arguments.IsAllMentioned {
			return nil, fmt.Errorf("%w: a voice message is one recording, with no words, no other file, no mention and no agent addressed", api.ErrInvalidArguments)
		}
		attachmentIds = []string{voiceMessageAttachmentId}
	} else {
		addressed = addressedAgentsOf(session, arguments)
		// Replying to an agent's message is addressing that agent, whichever
		// client sent it: the dashboard and the app say so themselves, and a
		// client that only names the message (the command line, an integration)
		// means the same.
		if repliedAgentId, err := self.repliedAgentOf(ctx, session, replyTo); err != nil {
			return nil, err
		} else if repliedAgentId != "" && !slices.Contains(addressed, repliedAgentId) {
			addressed = append(addressed, repliedAgentId)
		}
	}
	worker := self.agentWorker()
	if len(addressed) > 0 && worker == nil {
		return nil, agent.ErrUnavailable
	}
	shown, err := self.postChatMessage(ctx, session, chatSaying{
		body: arguments.Message, attachmentIds: attachmentIds, replyToMessageId: replyTo,
		mentionedUserIds: arguments.MentionedUserIDs, isAllMentioned: arguments.IsAllMentioned,
		isVoiceMessage: isVoiceMessage,
	})
	if err != nil {
		return nil, err
	}
	view := &AgentTurnView{RunID: "", ConversationID: session.Conversation.ID}
	if len(addressed) == 0 {
		return view, nil
	}
	if view.RunID, err = self.startChatTurns(ctx, worker, session, shown, arguments, addressed); err != nil {
		return nil, err
	}
	return view, nil
}

// repliedAgentOf is the agent whose message a reply is to, or "" when it
// replies to a person, to nothing, to a message the caller could not read, or
// to an agent that has since been deleted. The reply itself refuses a message
// that is not the caller's to quote; this only leaves such a message out.
func (self *graph) repliedAgentOf(ctx context.Context, session *chatSession, replyToMessageId string) (string, error) {
	if replyToMessageId == "" {
		return "", nil
	}
	replied, err := self.transaction(ctx).GetChatMessage(replyToMessageId)
	if err != nil {
		return "", err
	}
	if replied == nil || replied.ChatID != session.Chat.ID || !isReadableByMember(replied, session.Member) || replied.DeletedAt != nil || !replied.IsByAgent() {
		return "", nil
	}
	return replied.AuthorAgentID, nil
}

func (self *graph) SayInChat(ctx context.Context, arguments SayInChatArguments) (*models.AgentMessage, error) {
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return nil, err
	}
	// What is said by hand names whom it mentions in the composer; words
	// written by a program name them with an @.
	mentionedUserIds, isAllMentioned := models.ChatMentionsIn(arguments.Message, session.Chat.ActiveMembers())
	return self.postChatMessage(ctx, session, chatSaying{
		body: arguments.Message, replyToMessageId: strings.TrimSpace(arguments.ReplyToMessageID),
		mentionedUserIds: mentionedUserIds, isAllMentioned: isAllMentioned,
	})
}

func (self *graph) SayInChatAsAgent(ctx context.Context, arguments SayInChatAsAgentArguments) (*models.AgentMessage, error) {
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return nil, err
	}
	// An agent speaks for its owner only while the owner may use it and it is on.
	if principal := api.ContextPrincipal(ctx); principal == nil || !principal.Permissions.Has(models.PermissionAgentUse) {
		return nil, api.ErrNotFound
	}
	if !session.Agent.Active() {
		return nil, agent.ErrUnavailable
	}
	// The agent's tool has no composer to choose whom it mentions: an @
	// before a member's name in its words is the mention.
	mentionedUserIds, isAllMentioned := models.ChatMentionsIn(arguments.Message, session.Chat.ActiveMembers())
	return self.postChatMessage(ctx, session, chatSaying{
		body: arguments.Message, isByAgent: true, mentionedUserIds: mentionedUserIds, isAllMentioned: isAllMentioned,
	})
}

// ReactInChatAsAgent is the agent's reaction on a message of a chat its owner
// is in: one for the agent, apart from its owner's own, on anything said while
// the owner was there except what the agent itself said. It is held to the
// rules of saying something in the chat: the agent is on, its owner may use
// it, and the chat can still be written to.
func (self *graph) ReactInChatAsAgent(ctx context.Context, arguments ReactInChatAsAgentArguments) (bool, error) {
	session, message, err := self.requireChatMessage(ctx, arguments.MessageID)
	if err != nil {
		return false, err
	}
	if principal := api.ContextPrincipal(ctx); principal == nil || !principal.Permissions.Has(models.PermissionAgentUse) {
		return false, api.ErrNotFound
	}
	if !session.Agent.Active() {
		return false, agent.ErrUnavailable
	}
	reactionEmoji := strings.TrimSpace(arguments.Emoji)
	if reactionEmoji != "" {
		if err := models.ValidateReactionEmoji(reactionEmoji); err != nil {
			return false, fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(err))
		}
		if message.AuthorAgentID == session.Agent.ID {
			return false, fmt.Errorf("%w: an agent does not react to its own messages", api.ErrInvalidArguments)
		}
	}
	tx := self.transaction(ctx)
	if err := self.requireChatWritable(tx, session); err != nil {
		return false, err
	}
	reactorName := models.AgentSpeakerLabel(session.Agent.DisplayName(), session.User.DisplayName())
	isChanged, err := tx.SetChatMessageReaction(message.ID, models.ReactorAgent, session.Agent.ID, reactorName, reactionEmoji)
	if err != nil {
		return false, translateError(err)
	}
	if isChanged {
		self.publishChatMessageEvents(ctx, message, func(*models.ChatMember) agent.Event {
			return agent.Event{
				Kind: agent.EventReacted, MessageID: message.ID, Emoji: reactionEmoji, ReactorKind: string(models.ReactorAgent),
				ReactorUserID: session.Agent.ID, ReactorName: reactorName,
			}
		})
	}
	return true, nil
}

func (self *graph) EditChatMessage(ctx context.Context, arguments EditChatMessageArguments) (*models.AgentMessage, error) {
	session, message, err := self.requireChatMessage(ctx, arguments.MessageID)
	if err != nil {
		return nil, err
	}
	tx := self.transaction(ctx)
	if err := self.requireChatWritable(tx, session); err != nil {
		return nil, err
	}
	if message.AuthorUserID != session.User.ID || message.IsByAgent() {
		return nil, fmt.Errorf("%w: only the person who wrote a message can change it", api.ErrPermissionDenied)
	}
	if message.DeletedAt != nil {
		return nil, api.ErrNotFound
	}
	// Its words are the server's, written from the recording: to say
	// something else is to send another.
	if message.IsVoiceMessage {
		return nil, fmt.Errorf("%w: a voice message cannot be changed; delete it and send another", api.ErrInvalidArguments)
	}
	if err := models.ValidateChatMessageBody(arguments.Message, len(message.Attachments) > 0); err != nil {
		return nil, translateError(err)
	}
	edited, err := tx.EditChatMessage(message.ID, strings.TrimRight(arguments.Message, " \t\r\n"))
	if err != nil {
		return nil, translateError(err)
	}
	shown, err := self.chatMessageFor(tx, edited, nil, session.Conversation.ID, session.User.ID)
	if err != nil {
		return nil, err
	}
	self.publishChatMessageEvents(ctx, message, func(member *models.ChatMember) agent.Event {
		return agent.Event{Kind: agent.EventEdited, MessageID: shown.ID, Message: copyForMember(shown, member)}
	})
	return shown, nil
}

func (self *graph) TranscribeChatVoiceMessage(ctx context.Context, arguments TranscribeChatVoiceMessageArguments) (*models.AgentMessage, error) {
	session, message, err := self.requireChatMessage(ctx, arguments.MessageID)
	if err != nil {
		return nil, err
	}
	tx := self.transaction(ctx)
	if session.Member.IsRemoved {
		return nil, fmt.Errorf("%w: you are no longer in this chat", api.ErrInvalidArguments)
	}
	if message.DeletedAt != nil || !message.IsVoiceMessage {
		return nil, fmt.Errorf("%w: that is not a voice message", api.ErrInvalidArguments)
	}
	switch message.TranscriptState {
	case models.VoiceTranscriptDone:
		return self.chatMessageFor(tx, message, nil, session.Conversation.ID, session.User.ID)
	case models.VoiceTranscriptWaiting:
		return nil, fmt.Errorf("%w: its words are being written already", api.ErrInvalidArguments)
	}
	worker := self.agentWorker()
	if worker == nil {
		return nil, fmt.Errorf("%w: voice messages cannot be transcribed on this server: its agent is off", api.ErrInvalidArguments)
	}
	// Heard outside this transaction: it waits on the provider, and what it
	// writes is the worker's own to commit.
	written, err := worker.TranscribeVoiceMessageFor(ctx, message.ID, session.User)
	if errors.Is(err, agent.ErrVoiceMessageNotPayable) {
		return nil, fmt.Errorf("%w: %s", api.ErrInvalidArguments, strings.TrimPrefix(errorprefix.ForPerson(err), "agent: "))
	}
	if err != nil {
		return nil, translateError(err)
	}
	return self.chatMessageFor(tx, written, nil, session.Conversation.ID, session.User.ID)
}

func (self *graph) DeleteChatMessage(ctx context.Context, arguments DeleteChatMessageArguments) (bool, error) {
	session, message, err := self.requireChatMessage(ctx, arguments.MessageID)
	if err != nil {
		return false, err
	}
	tx := self.transaction(ctx)
	if session.Member.IsRemoved {
		return false, fmt.Errorf("%w: you are no longer in this chat", api.ErrInvalidArguments)
	}
	isAuthor := message.AuthorUserID == session.User.ID
	isAdmin := session.Chat.ChatKind == models.ChatKindGroup && session.Member.MemberRole == models.MemberRoleAdmin
	if !isAuthor && !isAdmin {
		return false, fmt.Errorf("%w: only the person who wrote a message, or an admin of a group chat, can take it back", api.ErrPermissionDenied)
	}
	if message.DeletedAt != nil {
		return false, api.ErrNotFound
	}
	// The files go with the message: they were handed over for it.
	for _, attachment := range message.Attachments {
		if err := tx.DeleteAgentAttachment(attachment.ID); err != nil {
			return false, err
		}
		if err := self.storage.DeleteFile(ctx, attachment.ID); err != nil {
			log.Warningf("cannot remove the bytes of attachment %q: %s", attachment.ID, err)
		}
	}
	if _, err := tx.DeleteChatMessage(message.ID); err != nil {
		return false, translateError(err)
	}
	self.publishChatMessageEvents(ctx, message, func(*models.ChatMember) agent.Event {
		return agent.Event{Kind: agent.EventDeleted, MessageID: message.ID}
	})
	return true, nil
}

func (self *graph) MarkChatRead(ctx context.Context, arguments MarkChatReadArguments) (bool, error) {
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return false, err
	}
	// An operator looking at the chat has not read it for the person: the
	// others would see it read, and the person's count would clear.
	if api.ContextPrincipal(ctx).IsImpersonation() {
		return false, nil
	}
	tx := self.transaction(ctx)
	through, err := tx.GetChatMessage(strings.TrimSpace(arguments.ThroughMessageID))
	if err != nil {
		return false, err
	}
	if through == nil || through.ChatID != session.Chat.ID || !isReadableByMember(through, session.Member) {
		return false, api.ErrNotFound
	}
	isMoved, err := tx.MarkChatRead(session.Chat.ID, session.User.ID, through.ID)
	if err != nil {
		return false, translateError(err)
	}
	if isMoved {
		self.publishChatEvents(ctx, session.Chat.ID, func(*models.ChatMember) agent.Event {
			return agent.Event{Kind: agent.EventRead, MessageID: through.ID, UserID: session.User.ID}
		})
	}
	return isMoved, nil
}

func (self *graph) SetChatNotificationLevel(ctx context.Context, arguments SetChatNotificationLevelArguments) (*models.AgentConversation, error) {
	notificationLevel := models.ChatNotificationLevel(strings.TrimSpace(arguments.NotificationLevel))
	if !notificationLevel.IsValid() {
		return nil, fmt.Errorf("%w: the notification level is all, mentions or off", api.ErrInvalidArguments)
	}
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return nil, err
	}
	if err := self.transaction(ctx).SetChatNotificationLevel(session.Chat.ID, session.User.ID, notificationLevel); err != nil {
		return nil, translateError(err)
	}
	return self.chatConversationOf(ctx, session.User.ID, session.Conversation)
}

func (self *graph) SetChatTyping(ctx context.Context, arguments SetChatTypingArguments) (bool, error) {
	session, err := self.requireChatMember(ctx, arguments.ConversationID)
	if err != nil {
		return false, err
	}
	// The others would see the person typing.
	if api.ContextPrincipal(ctx).IsImpersonation() {
		return true, nil
	}
	if session.Member.IsRemoved || !self.chatLimits().typing.Allow(session.User.ID+"/"+session.Chat.ID) {
		return true, nil
	}
	hub := self.chatHub()
	if hub == nil {
		return true, nil
	}
	events := eventsForMembers(session.Chat.Members, func(member *models.ChatMember) agent.Event {
		if member.UserID == session.User.ID {
			return agent.Event{}
		}
		return agent.Event{Kind: agent.EventTyping, UserID: session.User.ID, Name: session.User.DisplayName()}
	})
	// Nothing was stored, so there is nothing to wait for a commit of.
	hub.PublishChatEvents(events)
	return true, nil
}

// chatLimits are the per-person limits, made the first time they are wanted.
func (self *graph) chatLimits() *chatRateLimits {
	self.chatLimitsOnce.Do(func() { self.chatLimitsValue = newChatRateLimits(float64(models.ChatMessagesPerMinute) / 60) })
	return self.chatLimitsValue
}
