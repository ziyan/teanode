// Package apimail serves a stored message in its original form.
//
// Not GraphQL, because this is a file: the browser has to be able to follow a
// link to it and save it, and a base64 blob inside a JSON reply is neither
// streamable nor something "Save as" understands.
package apimail

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mailbox"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/mailparse"
	"github.com/ziyan/teanode/internal/web"
)

var log = logging.MustGetLogger("apimail")

type mail struct {
	database        db.Database
	config          config.Store
	storage         storage.Storage
	runningServices config.Services
}

// New builds the raw message component.
func New(database db.Database, configuration config.Store, messages storage.Storage) (web.Component, error) {
	return &mail{database: database, config: configuration, storage: messages, runningServices: configuration.Current().Services}, nil
}

func (self *mail) AddRoutes(router *mux.Router) error {
	router.Path(api.PathMailRaw).Methods(http.MethodGet).HandlerFunc(self.withMailRouting(self.rawView))
	router.Path(api.PathMailAttachment).Methods(http.MethodGet).HandlerFunc(self.withMailRouting(self.attachmentView))
	router.Path(api.PathMailRemote).Methods(http.MethodGet).HandlerFunc(self.withMailRouting(self.remoteView))
	router.Path(api.PathSenderLogo).Methods(http.MethodGet).HandlerFunc(self.withMailRouting(self.senderLogoView))
	return nil
}

func (self *mail) withMailRouting(handler http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		if !self.config.Current().Services.IsEnabled(models.ServiceMailRouting) || !self.runningServices.IsEnabled(models.ServiceMailRouting) {
			http.Error(response, "Hosted mail routing is disabled", http.StatusServiceUnavailable)
			return
		}
		handler(response, request)
	}
}

// attachmentView serves one part of a stored message: the file behind a
// download link, and the image behind a cid: reference in the HTML.
//
// By position rather than by name, because a filename in a message is
// whatever the sender wrote — it can repeat, be empty, or be a path — and a
// stored message never changes, so its parts keep their order.
func (self *mail) attachmentView(response http.ResponseWriter, request *http.Request) {
	if err := self.requireOperator(request); err != nil {
		http.Error(response, "not logged in", http.StatusUnauthorized)
		return
	}

	variables := mux.Vars(request)
	index, err := strconv.Atoi(variables["index"])
	if err != nil || index < 0 {
		http.Error(response, "not found", http.StatusNotFound)
		return
	}

	headers, body, err := self.load(request, variables["mailId"])
	if err != nil {
		self.fail(response, variables["mailId"], err)
		return
	}

	part, err := mailparse.PartAt(headers, body, index)
	if err != nil {
		self.fail(response, variables["mailId"], err)
		return
	}

	// The sender's content type when it is one the person can look at in
	// place (a picture, a video, a sound, a PDF, text shown as its words),
	// but never one the browser runs as part of this origin: a message is
	// written by a stranger, and an attachment they called text/html would
	// be a page on the dashboard's own origin. Anything else is a download.
	// The policy keeps whatever it turns out to be on its own: nothing loaded
	// and nothing run, except that a PDF has only who may frame it, since a
	// sandbox stops the browser's PDF viewer, which runs nothing of this
	// origin's either; one that does not begin as a PDF is a download.
	view := api.ViewOfContent(part.Filename, part.ContentType, part.Content)
	response.Header().Set("Content-Type", view.ContentType)
	response.Header().Set("Content-Disposition",
		fmt.Sprintf("%s; filename=%q", view.Disposition, attachmentFilename(part.Filename, index)))
	// A stranger's file must not be sniffed into something executable.
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Header().Set("Content-Security-Policy", view.ContentSecurityPolicy)
	// A range for a video or a sound, which a player asks for before it
	// plays; the name is left out so the type set above is the one sent.
	http.ServeContent(response, request, "", time.Time{}, bytes.NewReader(part.Content))
}

// attachmentFilename keeps a sender's filename from being a path or a quote,
// falling back to the part's position when there is nothing usable left.
func attachmentFilename(filename string, index int) string {
	filename = strings.TrimSpace(filename)
	filename = strings.ReplaceAll(filename, "\\", "/")
	if slash := strings.LastIndex(filename, "/"); slash >= 0 {
		filename = filename[slash+1:]
	}
	filename = strings.Map(func(letter rune) rune {
		if letter < 0x20 || letter == '"' || letter == 0x7f {
			return -1
		}
		return letter
	}, filename)
	if filename == "" || filename == "." || filename == ".." {
		return fmt.Sprintf("attachment-%d", index)
	}
	return filename
}

// rawView writes the message as it arrived.
//
// The path is not public, so the authentication middleware has already turned
// away anyone without a session; this checks the operator again because a
// server with no accounts is open by design and the check has to say so in one
// place rather than be assumed.
func (self *mail) rawView(response http.ResponseWriter, request *http.Request) {
	if err := self.requireOperator(request); err != nil {
		http.Error(response, "not logged in", http.StatusUnauthorized)
		return
	}

	mailId := mux.Vars(request)["mailId"]
	headers, body, err := self.load(request, mailId)
	if err != nil {
		self.fail(response, mailId, err)
		return
	}

	// message/rfc822 is what an .eml file is, and naming it after the message
	// means a folder of saved ones is still sorted and identifiable.
	response.Header().Set("Content-Type", "message/rfc822")
	response.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=%q", sanitizeFilename(mailId)+".eml"))
	response.WriteHeader(http.StatusOK)

	if _, err := response.Write(rawMessage(headers, body)); err != nil {
		log.Debugf("failed to write %q: %s", mailId, err)
	}
}

// rawMessage is the stored headers and body as one message. The blank line
// between the headers and the body is what makes this a message rather than
// two pieces of one.
//
// Each header is trimmed of its line ending before the lines are joined: a
// message appended over IMAP is stored with the CRLF still on every header,
// and joining those with another made a blank line after the first header,
// which ended the headers there and made the rest of them body.
func rawMessage(headers []string, body []byte) []byte {
	var buffer bytes.Buffer
	for _, header := range headers {
		buffer.WriteString(strings.TrimRight(header, "\r\n"))
		buffer.WriteString("\r\n")
	}
	buffer.WriteString("\r\n")
	buffer.Write(body)
	return buffer.Bytes()
}

// requireOperator refuses a caller who is not one. The middleware has already
// turned away anyone without a session; this says the rule in one place
// rather than leaving it assumed, because a server with no accounts is open
// by design.
func (self *mail) requireOperator(request *http.Request) error {
	if api.UsernameFromRequest(request) != "" {
		return nil
	}
	count, err := self.database.CountUsers()
	if err != nil {
		return err
	}
	if count > 0 {
		return api.ErrNotLoggedIn
	}
	return nil
}

// load reads a stored message, or says why it could not.
func (self *mail) load(request *http.Request, mailId string) ([]string, []byte, error) {
	username := api.UsernameFromRequest(request)
	// Who may read it, and which row it is, are the transaction's business.
	// The bytes are not: they are somewhere else entirely, and fetching
	// them inside held a database transaction open for the length of a
	// network read of a whole message.
	var id string
	if err := self.database.Transaction(func(tx db.Transaction) error {
		stored, err := tx.GetMail(mailId, nil)
		if err != nil {
			return err
		}
		if stored == nil {
			return api.ErrNotFound
		}
		allowed, err := self.canRead(request, tx, username, stored)
		if err != nil {
			return err
		}
		if !allowed {
			return api.ErrNotFound
		}
		id = stored.ID
		return nil
	}); err != nil {
		return nil, nil, err
	}
	return self.storage.Get(request.Context(), id)
}

// canRead is the same answer the GraphQL resolvers give: the operator of the
// message's domain, or the owner of a mailbox holding it. The console, and a
// server with no accounts, may read anything.
func (self *mail) canRead(request *http.Request, tx db.Transaction, username string, stored *models.Mail) (bool, error) {
	if username == "" || username == config.LocalUsername {
		return true, nil
	}
	user, err := tx.GetUserByUsername(username)
	if err != nil {
		return false, err
	}
	if user == nil {
		return false, nil
	}
	permissions, err := tx.EffectivePermissions(user.ID)
	if err != nil {
		return false, err
	}
	if !self.config.Current().Services.IsEnabled(models.ServiceMailboxes) || !self.runningServices.IsEnabled(models.ServiceMailboxes) {
		return stored.DomainID != "" && permissions.HasOverDomain(models.PermissionMailAudit, stored.DomainID), nil
	}
	ctx := request.Context()
	if request.Header.Get(api.AgentCommandHeader) != "" {
		ctx = db.ContextWithAuditPrincipal(ctx, db.AuditPrincipal{ActorKind: models.AuditActorAgent, UserID: user.ID})
	}
	return mailbox.CanReadMail(ctx, tx, user, permissions, stored)
}

func (self *mail) fail(response http.ResponseWriter, mailId string, err error) {
	switch {
	case errors.Is(err, api.ErrNotFound), errors.Is(err, storage.ErrNotFound),
		errors.Is(err, mailparse.ErrNoSuchPart):
		http.Error(response, "not found", http.StatusNotFound)
	default:
		log.Errorf("failed to read %q: %s", mailId, err)
		http.Error(response, "could not read the message", http.StatusInternalServerError)
	}
}

// sanitizeFilename keeps the identifier to characters that cannot end a quoted
// filename early or climb out of a directory.
func sanitizeFilename(value string) string {
	cleaned := strings.Map(func(letter rune) rune {
		switch {
		case letter >= 'a' && letter <= 'z', letter >= 'A' && letter <= 'Z', letter >= '0' && letter <= '9':
			return letter
		case letter == '-', letter == '_':
			return letter
		default:
			return -1
		}
	}, value)
	if cleaned == "" {
		return "message"
	}
	return cleaned
}
