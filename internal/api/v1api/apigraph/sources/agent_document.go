package sources

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

// The file behind a document a knowledge source indexed.
//
// A picture or a file a record came with is a document like any other --
// searchable, quotable, cited as evidence on a page -- and until this
// there was no way for a browser to see the thing itself. The bytes are
// in object storage under the document's key, which is where they have
// been since the source read them; this hands them to the person whose
// documents they are and to nobody else.

// agentDocumentFileView serves one indexed document's bytes.
func (self *SourcesResolver) agentDocumentFileView(response http.ResponseWriter, request *http.Request) {
	// The same check the conversation's files go through: signed in, may
	// use an agent, and has one.
	_, found, ok := self.AgentAttachmentPerson(response, request)
	if !ok {
		return
	}
	documentId := strings.TrimSpace(mux.Vars(request)["documentId"])
	var document *models.AgentDocument
	if err := self.Database.TransactionContext(request.Context(), func(tx db.Transaction) (err error) {
		// By the caller's own agent, so that a document identifier taken
		// from somewhere else finds nothing rather than somebody else's
		// screenshot.
		document, err = tx.GetAgentDocument(found.ID, documentId)
		return err
	}); err != nil {
		log.Errorf("cannot read an indexed document: %s", err)
		self.WriteJSON(response, http.StatusInternalServerError, map[string]string{"error": "failed to read the file"})
		return
	}
	if document == nil || document.AgentID != found.ID {
		self.WriteJSON(response, http.StatusNotFound, map[string]string{"error": "no such file"})
		return
	}
	// A document whose bytes were never kept -- a file read as text, or
	// one whose source could not be reached when it was filed -- has
	// nothing to serve. Said plainly rather than as a failure: the next
	// pass of its source may fill the key in.
	if document.StorageKey == "" {
		self.WriteJSON(response, http.StatusNotFound, map[string]string{"error": "that document has no file kept for it"})
		return
	}
	content, err := agent.DocumentBytes(request.Context(), self.Storage, document)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			self.WriteJSON(response, http.StatusNotFound, map[string]string{"error": "the file is gone"})
			return
		}
		log.Errorf("cannot read the file of %s: %s", document.ID, err)
		self.WriteJSON(response, http.StatusInternalServerError, map[string]string{"error": "failed to read the file"})
		return
	}

	// A picture, a video, a sound, a PDF or text is shown in place, so the
	// person can look at it without downloading it; anything else is handed
	// over as a file, under a type that says nothing about how to run it, so
	// that a browser never runs what a person's archive happened to contain.
	view := api.ViewOfContent(documentFileName(document), document.ContentType(), content)
	response.Header().Set("Content-Type", view.ContentType)
	response.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", view.Disposition, documentFileName(document)))
	response.Header().Set("Content-Security-Policy", view.ContentSecurityPolicy)
	response.Header().Set("X-Content-Type-Options", "nosniff")
	// Private, because it is one person's archive. Held for an hour,
	// because the bytes are keyed by their own hash and cannot change
	// under a reader.
	response.Header().Set("Cache-Control", "private, max-age=3600")
	// A range for a video or a sound; the name is left out so the type set
	// above is the one sent.
	http.ServeContent(response, request, "", time.Time{}, bytes.NewReader(content))
}

// documentFileName is what the file is called when it is saved: the
// document's title, which for an attachment is the name the record gave
// it, and the identifier where a source recorded no name.
func documentFileName(document *models.AgentDocument) string {
	name := strings.TrimSpace(document.Title)
	if name == "" {
		name = document.ID
	}
	// A quotation mark or a newline in the name would break the header
	// apart, and a path would suggest a directory to save into.
	name = strings.NewReplacer(`"`, "", "\\", "", "\r", "", "\n", "", "/", "-").Replace(name)
	if name == "" {
		return document.ID
	}
	return name
}
