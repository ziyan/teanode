// Package turns resolves agent conversations, runs, attachments and voice.
package turns

import (
	"context"
	"net/http"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/chat"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/mailparse"
)

var log = logging.MustGetLogger("apigraph")

// TurnsResolver exports only API operations as methods.
type TurnsResolver struct {
	Database                  db.Database
	Config                    config.Store
	Storage                   storage.Storage
	Settings                  *api.Settings
	AgentWorker               func() *agent.Agent
	RequireAgentPerson        func(context.Context) (*api.Principal, *models.Agent, error)
	RequireConversationPerson func(context.Context) (*api.Principal, *models.Agent, error)
	RequireAccount            func(context.Context) (*models.User, error)
	RequireConversationUse    func(*api.Principal, *models.Agent, *models.AgentConversation) error
	ChatHub                   func() *chat.Hub
	NewAgentOperations        func(*models.User, *models.EffectivePermissions, *models.User) agent.Operations
	OriginOf                  func(*http.Request) string
	AnswerInteraction         func(context.Context, *models.Agent, *agent.Agent, string, string, agent.RunCommand) (bool, error)
	Writing                   func(context.Context) db.Transaction
	ImpersonatorOf            func(*http.Request, *models.User) (*models.User, error)
	AuditPrincipal            func(*http.Request, *models.User, *models.User) db.AuditPrincipal
	UsernameOfToken           func(*http.Request, string) string
	AgentOfPerson             func(string) (*models.Agent, error)
	HelloWait                 time.Duration
	WriteJSON                 func(http.ResponseWriter, int, any)
	ReadUploads               func(*http.Request, uint64) ([]*mailparse.Attachment, error)
	MultipartOverhead         int64
	ErrTooLarge               error
	AvatarURL                 func(*models.User) *string
	OperatorName              func(context.Context) string
	SayInChatSession          func(context.Context, *contracts.ChatSession, contracts.AskAgentArguments) (*contracts.AgentTurnView, error)
	PublishChatMessageEvents  func(context.Context, *models.ChatMessage, func(*models.ChatMember) agent.Event)
	KeepBrowserLocation       func(context.Context, *api.Principal, *agent.LocationAnswer)
}

// VoiceView returns the HTTP handler for voice.
func VoiceView(resolver *TurnsResolver) http.HandlerFunc { return resolver.voiceView }

// VoiceSampleView returns the HTTP handler for voice sample.
func VoiceSampleView(resolver *TurnsResolver) http.HandlerFunc { return resolver.voiceSampleView }

// VoiceReadView returns the HTTP handler for voice read.
func VoiceReadView(resolver *TurnsResolver) http.HandlerFunc { return resolver.voiceReadView }

// AgentAttachmentView returns the HTTP handler for agent attachment.
func AgentAttachmentView(resolver *TurnsResolver) http.HandlerFunc {
	return resolver.agentAttachmentView
}

// AgentAttachmentsView returns the HTTP handler for agent attachments.
func AgentAttachmentsView(resolver *TurnsResolver) http.HandlerFunc {
	return resolver.agentAttachmentsView
}

// AgentAttachmentUploadView returns the HTTP handler for agent attachment upload.
func AgentAttachmentUploadView(resolver *TurnsResolver) http.HandlerFunc {
	return resolver.agentAttachmentUploadView
}
