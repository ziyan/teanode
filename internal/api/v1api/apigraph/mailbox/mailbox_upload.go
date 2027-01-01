package mailbox

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Attaching files to a draft: one request carries a whole selection as
// multipart/form-data, and the draft is rewritten once with the previous
// parts and the new ones. The reply is the draft as it now stands, so the
// page can keep parts by the indexes the server gave them rather than by
// indexes it guessed.

// DraftUploadResult is what an upload answers with.
type DraftUploadResult struct {
	ItemID      string                  `json:"itemId"`
	Attachments []*contracts.Attachment `json:"attachments"`
}

func (self *MailboxResolver) draftAttachmentsView(response http.ResponseWriter, request *http.Request) {
	username := api.UsernameFromRequest(request)
	var user *models.User
	if username != "" && username != config.LocalUsername {
		found, err := self.Database.GetUserByUsername(username)
		if err != nil {
			http.Error(response, "failed to read the account", http.StatusInternalServerError)
			return
		}
		if found == nil || found.Disabled() {
			username = ""
		}
		user = found
	}
	if username == "" {
		http.Error(response, "not signed in", http.StatusUnauthorized)
		return
	}

	variables := mux.Vars(request)
	ctx := request.Context()
	ctx = api.ContextWithRequest(ctx, request)
	ctx = api.ContextWithAuthenticatedUsername(ctx, username)
	impersonator, err := self.ImpersonatorOf(request, user)
	if err != nil {
		http.Error(response, "failed to read who is signed in", http.StatusInternalServerError)
		return
	}
	ctx = db.ContextWithAuditPrincipal(ctx, self.AuditPrincipal(request, user, impersonator))

	// Whose draft this is, settled in a transaction of its own before a
	// byte of the body is read: a stranger's upload costs nothing to
	// buffer. The check is made again when the draft is written, since
	// the draft may go away in between.
	err = self.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		ctx := api.ContextWithTransaction(ctx, tx)
		principal, err := self.ResolvePrincipal(tx, username, user)
		if err != nil {
			return err
		}
		ctx = api.ContextWithPrincipal(ctx, principal)
		if itemId := variables["itemId"]; itemId != "" {
			_, err = self.requireDraftOwner(ctx, models.PermissionMailWrite, itemId)
		} else {
			_, err = self.RequireMailbox(ctx, models.PermissionMailWrite, variables["mailboxId"])
		}
		return err
	})
	if err != nil {
		self.WriteUploadError(response, username, err)
		return
	}

	// The files, read outside any transaction so that a slow upload holds
	// no database connection. Bounded by the message-size limit, on the
	// whole body and again file by file: a file that could not be sent
	// cannot be attached either. The files are held in memory from here
	// until the draft is written, encoded once more on the way, which is
	// a few times the limit per request; the limit is what bounds it.
	limit := self.Config.Current().SMTP.MaxMessageSize.Bytes()
	if limit > 0 {
		request.Body = http.MaxBytesReader(response, request.Body, int64(limit)+self.MultipartOverhead)
	}
	uploads, err := self.ReadUploads(request, limit)
	if err != nil {
		status := http.StatusBadRequest
		var tooLarge *http.MaxBytesError
		if errors.Is(err, self.ErrTooLarge) || errors.As(err, &tooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		self.WriteJSON(response, status, map[string]string{"error": errorprefix.ForPerson(err)})
		return
	}

	var result *DraftUploadResult
	err = self.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		ctx := api.ContextWithTransaction(ctx, tx)
		principal, err := self.ResolvePrincipal(tx, username, user)
		if err != nil {
			return err
		}
		ctx = api.ContextWithPrincipal(ctx, principal)

		var mailbox *models.Mailbox
		parameters := &MailboxMessageParameters{}
		if itemId := variables["itemId"]; itemId != "" {
			// Continuing a draft: its fields and every part it holds, then
			// the new files after them.
			mailbox, err = self.requireDraftOwner(ctx, models.PermissionMailWrite, itemId)
			if err != nil {
				return err
			}
			previous, err := self.readDraft(ctx, mailbox, itemId)
			if err != nil {
				return err
			}
			parameters = &MailboxMessageParameters{
				From:          previous.From,
				FromName:      previous.FromName,
				To:            previous.To,
				Cc:            previous.Cc,
				Bcc:           previous.Bcc,
				Subject:       previous.Subject,
				HTMLContent:   previous.HTML,
				TextContent:   previous.Text,
				ReplyToItemID: previous.ReplyToItemID,
				ForwardItemID: previous.ForwardItemID,
				DraftItemID:   itemId,
			}
			for _, part := range previous.Parts {
				if !part.Inline {
					parameters.KeepAttachments = append(parameters.KeepAttachments, part.Index)
				}
			}
		} else {
			// The first draft of a message, made around the files; the
			// words come with the next save.
			mailbox, err = self.RequireMailbox(ctx, models.PermissionMailWrite, variables["mailboxId"])
			if err != nil {
				return err
			}
		}
		if parameters.From == "" {
			if len(mailbox.Addresses) == 0 {
				return fmt.Errorf("%w: the mailbox has no address to send from", api.ErrInvalidArguments)
			}
			parameters.From = mailbox.Addresses[0].Address
		}
		item, err := self.saveDraft(ctx, tx, mailbox, parameters, uploads)
		if err != nil {
			return err
		}
		saved, err := self.readDraft(ctx, mailbox, item.ID)
		if err != nil {
			return err
		}
		result = &DraftUploadResult{ItemID: item.ID, Attachments: saved.Parts}
		if result.Attachments == nil {
			result.Attachments = []*contracts.Attachment{}
		}
		return nil
	})
	if err != nil {
		self.WriteUploadError(response, username, err)
		return
	}
	self.WriteJSON(response, http.StatusOK, result)
}
