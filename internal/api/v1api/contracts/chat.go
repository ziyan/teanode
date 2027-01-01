package contracts

import (
	"github.com/ziyan/teanode/internal/models"
)

// ChatSession is a chat as one of its members reaches it: who they are, their
// own conversation for it, and the chat with their place in it.
type ChatSession struct {
	User         *models.User
	Agent        *models.Agent
	Conversation *models.AgentConversation
	Chat         *models.Chat
	Member       *models.ChatMember
}
