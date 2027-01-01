package apigraph

import (
	"context"
	"net/http"

	"github.com/ziyan/teanode/internal/api"
	previewapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/linkpreview"
	turnsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/turns"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

type (
	LinkPreviewQuery          = previewapi.LinkPreviewQuery
	LinkPreviewView           = previewapi.LinkPreviewView
	ReadLinkPreviewsArguments = previewapi.ReadLinkPreviewsArguments
)

func (self *graph) initializeLinkPreviews() {
	self.LinkPreviewResolver = &previewapi.LinkPreviewResolver{
		Database:                  self.database,
		Storage:                   self.storage,
		ReadInPhase:               self.readInPhase,
		RequireConversationPerson: self.requireConversationPerson,
		RequireConversationUse:    requireConversationUse,
		ConversationFor:           turnsapi.ConversationFor,
		RecordObservedRead: func(ctx context.Context, tx db.Transaction, principal *api.Principal, conversation *models.AgentConversation, owner *models.User) error {
			return turnsapi.RecordObservedRead(ctx, self.TurnsResolver, tx, principal, conversation, owner)
		},
	}
}

func (self *graph) linkPreviewImageView(response http.ResponseWriter, request *http.Request) {
	previewapi.ImageView(self.LinkPreviewResolver, response, request)
}
