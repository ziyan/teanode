package apigraph

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/codingteam"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	photopicture "github.com/ziyan/teanode/internal/picture"
)

// A program sending the person a file for their main chat uploads its bytes
// here, to the address share_file answered with: one PUT, signed for that one
// file and expiring, with no session, since a program over MCP has none and
// its token works only at the tools endpoint. The address grants nothing but
// the bytes of a file that is waiting for them.

// agentAttachmentUploadView takes the bytes of a file waiting for its upload,
// keeps them, and posts the file to the main chat, or to the feed when it was
// sent there.
func (self *graph) agentAttachmentUploadView(response http.ResponseWriter, request *http.Request) {
	attachmentId := mux.Vars(request)["attachmentId"]
	worker := self.agentWorker()
	if worker == nil || !worker.UploadAllowed(attachmentId, request.URL.Query().Get("upload")) {
		writeJson(response, http.StatusNotFound, map[string]string{"error": "the upload address is not good, or no longer"})
		return
	}
	attachment, ok := self.agentAttachmentRow(response, attachmentId)
	if !ok {
		return
	}
	if attachment == nil {
		writeJson(response, http.StatusNotFound, map[string]string{"error": "no such file"})
		return
	}
	isForFeed := attachment.MessageID == models.AttachmentMessageUploadFeed
	isForCodingProject := attachment.MessageID == models.AttachmentMessageUploadCodingProject
	if !models.IsAttachmentWaitingForUpload(attachment.MessageID) {
		writeJson(response, http.StatusConflict, map[string]string{"error": "the file was uploaded already"})
		return
	}
	limit := int64(config.MaxSentFileBytes)
	content, err := io.ReadAll(http.MaxBytesReader(response, request.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJson(response, http.StatusRequestEntityTooLarge, map[string]string{"error": fmt.Sprintf("the file is more than %d bytes", limit)})
			return
		}
		writeJson(response, http.StatusBadRequest, map[string]string{"error": "the file could not be read"})
		return
	}
	if len(content) == 0 {
		writeJson(response, http.StatusBadRequest, map[string]string{"error": "the file is empty"})
		return
	}
	// The type the program named when it asked for the address, unless it
	// named none that says anything: then the request's, the name's and the
	// bytes', as for any upload.
	declared := attachment.ContentType
	if declared == "" || declared == "application/octet-stream" {
		declared = request.Header.Get("Content-Type")
	}
	contentType := contentTypeOf(attachment.Name, declared, content)
	if isForCodingProject {
		// A report gives only a filename. Verify the bytes before replacing the previous picture.
		contentType = http.DetectContentType(content)
		if _, err := photopicture.Decode(content); err != nil || !isShownPicture(contentType) {
			writeJson(response, http.StatusUnsupportedMediaType, map[string]string{"error": "the picture of a project is a PNG, JPEG, WebP or GIF"})
			return
		}
	}
	ctx := request.Context()
	// The bytes go before the row says they are there: a row that says so
	// without them is a file nobody can open.
	if err := self.storage.PutFile(ctx, attachment.ID, content); err != nil {
		log.Errorf("storing the upload of file %q failed: %s", attachment.ID, err)
		writeJson(response, http.StatusInternalServerError, map[string]string{"error": "the file could not be stored"})
		return
	}
	var isFinished bool
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		isFinished, err = tx.FinishAgentAttachmentUpload(attachment.ID, contentType, int64(len(content)))
		if err == nil && isFinished && isForCodingProject {
			err = codingteam.FinishCodingProjectPicture(tx, attachment.AgentID, attachment.ID)
		}
		return err
	}); err != nil {
		writeJson(response, http.StatusInternalServerError, map[string]string{"error": "the file could not be stored"})
		return
	}
	if !isFinished {
		writeJson(response, http.StatusConflict, map[string]string{"error": "the file was uploaded already"})
		return
	}
	if isForCodingProject {
		writeJson(response, http.StatusOK, map[string]any{
			"attachmentId": attachment.ID, "name": attachment.Name, "contentType": contentType, "size": len(content), "sentTo": "the coding project",
		})
		return
	}
	if isForFeed {
		item, err := worker.SendFileToFeed(ctx, attachment.AgentID, attachment.ID, attachment.Caption, attachment.SentBy)
		if err != nil {
			log.Errorf("posting file %q to the feed failed: %s", attachment.ID, err)
			// Waiting again, so the same address takes the bytes once more.
			if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
				return tx.ReopenAgentAttachmentUploadForFeed(attachment.ID)
			}); err != nil {
				log.Errorf("reopening the upload of file %q failed: %s", attachment.ID, err)
			}
			writeJson(response, http.StatusInternalServerError, map[string]string{"error": "the file could not be posted to the feed; send it again"})
			return
		}
		writeJson(response, http.StatusOK, map[string]any{
			"attachmentId": attachment.ID, "name": attachment.Name, "contentType": contentType, "size": len(content),
			"sentTo": "a card of the person's feed", "feedItemId": item.ID,
		})
		return
	}
	if err := worker.SendFileToMainChat(ctx, attachment.AgentID, attachment.ID, attachment.Caption, attachment.SentBy); err != nil {
		log.Errorf("posting file %q to the main chat failed: %s", attachment.ID, err)
		writeJson(response, http.StatusInternalServerError, map[string]string{"error": "the file was kept, and could not be posted to the main chat yet"})
		return
	}
	writeJson(response, http.StatusOK, map[string]any{
		"attachmentId": attachment.ID, "name": attachment.Name, "contentType": contentType, "size": len(content),
		"sentTo": "the person's main chat",
	})
}

// SendAgentFileArguments name the file to send, and the line to send with
// it.
type SendAgentFileArguments struct {
	Name        string `json:"name"`
	ContentType string `json:"contentType" graphapi:"nullable"`
	Caption     string `json:"caption" graphapi:"nullable"`
}

// AgentFileUpload is a file waiting for its bytes, and where to send them.
type AgentFileUpload struct {
	AttachmentID string `json:"attachmentId"`
	Name         string `json:"name"`
	// UploadURL takes one PUT of the bytes, signed for this file, within an
	// hour of being made.
	UploadURL string `json:"uploadUrl"`
	// MaxBytes is the most the file may be.
	MaxBytes int64 `json:"maxBytes"`
}

// SendAgentFileToMainChatSentBy is who a file the person sends themselves
// is from, as the main chat or the card says.
const SendAgentFileToMainChatSentBy = "you"

func (self *graph) SendAgentFileToMainChat(ctx context.Context, arguments SendAgentFileArguments) (*AgentFileUpload, error) {
	_, found, err := self.requireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	return self.sendAgentFile(ctx, found, arguments, false)
}

// SendAgentFileToFeed is SendAgentFileToMainChat for a card of the feed,
// posted when the bytes arrive.
func (self *graph) SendAgentFileToFeed(ctx context.Context, arguments SendAgentFileArguments) (*AgentFileUpload, error) {
	_, found, err := self.requireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	return self.sendAgentFile(ctx, found, arguments, true)
}

// sendAgentFile makes the waiting upload for a caller each resolver has
// already authorized as the agent's person.
func (self *graph) sendAgentFile(ctx context.Context, found *models.Agent, arguments SendAgentFileArguments, isForFeed bool) (*AgentFileUpload, error) {
	waiting := &models.AgentAttachment{MessageID: models.AttachmentMessageUpload, Name: arguments.Name, ContentType: arguments.ContentType}
	if isForFeed {
		waiting.MessageID, waiting.Caption, waiting.SentBy = models.AttachmentMessageUploadFeed, strings.TrimSpace(arguments.Caption), SendAgentFileToMainChatSentBy
	}
	upload, err := self.makeAgentUpload(ctx, found, waiting)
	if err != nil {
		return nil, err
	}
	if !isForFeed {
		if err := self.agentWorker().SendFileToMainChat(ctx, found.ID, upload.AttachmentID, arguments.Caption, SendAgentFileToMainChatSentBy); err != nil {
			return nil, err
		}
	}
	return upload, nil
}

// makeAgentUpload keeps a file that waits for its bytes, and says where they
// go.
func (self *graph) makeAgentUpload(ctx context.Context, found *models.Agent, waiting *models.AgentAttachment) (*AgentFileUpload, error) {
	worker := self.agentWorker()
	if worker == nil {
		return nil, agent.ErrUnavailable
	}
	name := strings.TrimSpace(waiting.Name)
	if at := strings.LastIndexAny(name, `/\`); at >= 0 {
		name = name[at+1:]
	}
	if name == "" || name == "." || name == ".." {
		return nil, fmt.Errorf("%w: the file's name is needed", api.ErrInvalidArguments)
	}
	contentType := strings.TrimSpace(waiting.ContentType)
	if contentType == "" {
		contentType = mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	origin := ""
	if request := api.ContextRequest(ctx); request != nil {
		origin = self.originOf(request)
	}
	waiting.AgentID, waiting.Name, waiting.ContentType = found.ID, name, contentType
	var attachment *models.AgentAttachment
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		attachment, err = tx.CreateAgentAttachment(waiting)
		return err
	}); err != nil {
		return nil, err
	}
	link := worker.UploadLinkFrom(origin, attachment.ID)
	if link == "" {
		return nil, agent.ErrUnavailable
	}
	return &AgentFileUpload{
		AttachmentID: attachment.ID, Name: attachment.Name, UploadURL: link,
		MaxBytes: int64(config.MaxSentFileBytes),
	}, nil
}

// isShownPicture says whether a file is a picture every app can draw.
func isShownPicture(contentType string) bool {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	return slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "image/gif"}, mediaType)
}
