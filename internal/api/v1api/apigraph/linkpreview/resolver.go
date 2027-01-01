// Package linkpreview resolves conversation links and serves their cached pictures.
package linkpreview

import (
	"context"
	"net/http"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

var log = logging.MustGetLogger("apigraph")

// LinkPreviewResolver exports only API operations as methods.
type LinkPreviewResolver struct {
	Database                  db.Database
	Storage                   storage.Storage
	ReadInPhase               func(context.Context, func(context.Context) error) error
	RequireConversationPerson func(context.Context) (*api.Principal, *models.Agent, error)
	RequireConversationUse    func(*api.Principal, *models.Agent, *models.AgentConversation) error
	ConversationFor           func(db.Transaction, *api.Principal, *models.Agent, string, bool) (*models.AgentConversation, *models.Agent, *models.User, error)
	RecordObservedRead        func(context.Context, db.Transaction, *api.Principal, *models.AgentConversation, *models.User) error

	LinkPreviews linkPreviewState
}

// ImageView serves a picture only while a preview names it.
func ImageView(resolver *LinkPreviewResolver, response http.ResponseWriter, request *http.Request) {
	resolver.linkPreviewImageView(response, request)
}
