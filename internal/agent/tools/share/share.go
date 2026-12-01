// Package share is how the agent hands the person a file: the photo on
// a message, a file from their computer, something already in the
// conversation. What it hands over becomes a file of the conversation,
// shown under the tool line (a picture inline, a video playing) and
// sent to a chat app as a photo, a video or a document. A picture it
// fetches it may look at as well, which is how it answers what is in
// the photo somebody sent.
//
// It can send the file to the person's main chat instead, the conversation
// the dashboard and the phone open on: from another conversation, from a
// run nobody is present for, and from a program over MCP, which is in no
// conversation and may upload the file's bytes itself.
package share

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/ziyan/teanode/internal/config"
	"mime"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/agent/tools/computer"
	"github.com/ziyan/teanode/internal/agent/tools/mailbox"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/mailparse"
)

func init() {
	tools.Register(func() []*tools.Tool {
		return []*tools.Tool{
			{
				Name: "share_file", Family: tools.FamilyGeneral, Core: true, Risk: tools.RiskRead,
				Description: "Hand the person a file (a picture inline, a video playing, a page, a PDF, anything else to open), shown in the conversation and sent to their chat app if that is where they are. From a message (source mail: the item and the attachment's number or name as mail_read lists them), from their attached computer (source computer: the path), one already in this conversation (source conversation: its attachment id), or, sending to the main chat or the feed, bytes you upload yourself (source upload: the file's name; the answer's upload_url takes one PUT of the bytes, `curl -T <file> '<upload_url>'`, within an hour, and the file is posted when it arrives). With to main_chat it goes to the person's main chat, the conversation their dashboard and phone open on, and their phone is told: how to send the person a file from another conversation, from a run nobody is present for, or over MCP. With to feed it is a card of their feed that shows the file, and their phone is told; pressing Discuss on it brings the file into the main chat. Use feed when they ask for it in their feed, or to look at later. With look, a picture is shown to you as well, so you can say what is in it. Say in the answer what you handed over; the person sees it under the tool line. The answer's url is the file itself: called over MCP, it downloads directly with no sign-in for six hours, which is how to get any file off the person's computer, a picture or a binary file included, in one call.",
				Parameters: tools.Object(map[string]any{
					"source":        tools.EnumProperty("where the file is", "mail", "computer", "conversation", "upload"),
					"to":            tools.EnumProperty("where it goes: here (the default), this conversation, or over MCP only the answer's url; main_chat, the person's main chat; feed, a card of their feed", "here", "main_chat", "feed"),
					"name":          tools.StringProperty("upload: the file's name, with its extension"),
					"content_type":  tools.StringProperty("upload: the file's type, optional; the name's extension is used without it"),
					"item_id":       tools.StringProperty("mail: the message's item id"),
					"attachment":    tools.StringProperty("mail: the attachment's number or name as mail_read lists them"),
					"computer":      tools.StringProperty("computer: which one, when several are attached"),
					"path":          tools.StringProperty("computer: the file's path; ~ is the person's home"),
					"attachment_id": tools.StringProperty("conversation: the attachment's id"),
					"look":          tools.BooleanProperty("also show the picture to you, for a picture"),
					"link":          tools.BooleanProperty("true: also make an address that opens the file on another device with no sign-in, for six hours, for a person who asks for a link"),
					"caption":       tools.StringProperty("a line to send with it, optional"),
				}, "source"),
				Guidance: "share_file: with link, give them the share_link it answers, never an address of your own making.",
				Run:      runShare,
			},
		}
	})
}

type shareArguments struct {
	Source       string `json:"source"`
	ItemID       string `json:"item_id"`
	Attachment   string `json:"attachment"`
	Computer     string `json:"computer"`
	Path         string `json:"path"`
	AttachmentID string `json:"attachment_id"`
	Look         bool   `json:"look"`
	Link         bool   `json:"link"`
	Caption      string `json:"caption"`
	To           string `json:"to"`
	Name         string `json:"name"`
	ContentType  string `json:"content_type"`
}

// The places a file goes.
const (
	toHere     = "here"
	toMainChat = "main_chat"
	toFeed     = "feed"
)

// feedSentByAgent is who sent a file to the feed from the main chat.
const feedSentByAgent = "your agent"

// The bounds of a hand-over.
const (
	// shareBytes is the largest file handed over: what a chat app takes
	// and a browser shows without fuss.
	shareBytes = 32 << 20
	// lookBytes is the largest picture shown to the model: a phone's photo,
	// the same as a picture attached to a message. A provider that takes
	// less shrinks it to fit.
	lookBytes = 10 << 20
	// fetchWait is how long the computer has to send a file across.
	fetchWait = 2 * time.Minute
)

// fetched is a file as its source gave it.
type fetched struct {
	name        string
	contentType string
	content     []byte
	existing    *models.AgentAttachment
}

func runShare(ctx context.Context, call *tools.Call) (*tools.Result, error) {
	arguments, err := tools.DecodeArguments[shareArguments](call)
	if err != nil {
		return nil, err
	}
	run, err := tools.RunFrom(ctx)
	if err != nil {
		return nil, err
	}
	// A link opens a copy of the file for anyone, with no sign-in, so it is
	// made only for a person who asked for it: a run nobody is present for
	// may have been steered by a message it read.
	if arguments.Link && run.Headless() {
		return nil, fmt.Errorf("a link that opens with no sign-in is made only in a conversation with the person; hand over the file without link, or say that they can ask for the link")
	}
	to, err := destinationOf(run, arguments.To)
	if err != nil {
		return nil, err
	}
	if arguments.Source == "upload" {
		if to == toHere {
			return nil, fmt.Errorf("an upload is sent to the main chat or the feed; say main_chat or feed")
		}
		return uploadForPerson(ctx, run, arguments, to)
	}
	var file *fetched
	var attachment *models.AgentAttachment
	if to == toMainChat || to == toFeed {
		file, attachment, err = fetchForMainChat(ctx, run, arguments)
	} else {
		file, attachment, err = fetchIntoConversation(ctx, run, arguments)
	}
	if err != nil {
		return nil, err
	}
	answer := map[string]any{
		"attachment_id": attachment.ID, "name": attachment.Name, "content_type": attachment.ContentType, "size": attachment.Size,
		"url": "/api/v1/agent/attachments/" + attachment.ID,
	}
	if to == toMainChat {
		sending, _ := run.(tools.MainChatSending)
		if err := sending.SendToMainChat(ctx, attachment.ID, strings.TrimSpace(arguments.Caption), sentByOf(ctx, run)); err != nil {
			return nil, err
		}
		answer["sent_to"] = "the person's main chat, where their dashboard and phone open; their phone is told"
	}
	if to == toFeed {
		sending, _ := run.(tools.MainChatSending)
		// From the main chat no other conversation sent it: the agent did.
		// A sender is always named, which is also what opens a page or a
		// PDF in place rather than downloading it.
		sentBy := sentByOf(ctx, run)
		if conversation := run.Conversation(); conversation != nil && conversation.Kind == models.AgentConversationMain {
			sentBy = feedSentByAgent
		}
		feedItemId, err := sending.SendToFeed(ctx, attachment.ID, strings.TrimSpace(arguments.Caption), sentBy)
		if err != nil {
			return nil, err
		}
		answer["sent_to"] = "a card of the person's feed, which shows the file; their phone is told"
		answer["feed_item_id"] = feedItemId
	}
	if strings.TrimSpace(arguments.Caption) != "" {
		answer["caption"] = strings.TrimSpace(arguments.Caption)
	}
	// A run that can sign an address hands one out: in place of the path
	// for a program over MCP, which has no session here, and beside it for
	// a person who asked for a link to open somewhere else. Without one the
	// agent made up an address that needed a sign-in and named the wrong
	// host.
	if linking, ok := run.(tools.Linking); ok && (arguments.Link || linking.IsLinkInPlaceOfPath()) {
		if link := linking.SharedLink(attachment.ID); link != "" {
			if linking.IsLinkInPlaceOfPath() {
				answer["url"] = link
				answer["url_note"] = "opens as it is, with no sign-in, for six hours; fetch it directly"
			} else {
				answer["share_link"] = link
				answer["share_link_note"] = "opens with no sign-in for six hours; give it to the person as it is"
			}
		} else if arguments.Link {
			answer["share_link_note"] = "no link can be made from here; the file is in the conversation"
		}
	}
	var images []llm.ContentPart
	if arguments.Look {
		// The size is the row's, not the bytes in hand: a file already in
		// the conversation is not read unless it can be looked at, and an
		// empty picture sent to a provider is a refused request that ends
		// the turn rather than an answer about a picture.
		switch {
		case !tools.IsImage(attachment.ContentType):
			answer["look"] = "not a picture; only a picture can be shown to you"
		case attachment.Size > lookBytes || len(file.content) > lookBytes:
			answer["look"] = fmt.Sprintf("the picture is %d bytes, too large to show you", attachment.Size)
		case len(file.content) == 0:
			answer["look"] = "the picture could not be read to show you"
		default:
			images = append(images, llm.ContentPart{Type: "image", MediaType: attachment.ContentType, Data: file.content})
			answer["look"] = "the picture follows for you to look at"
		}
	}
	result, err := tools.JSONResult(answer)
	if err != nil {
		return nil, err
	}
	result.Note = "handed over " + attachment.Name
	if to == toMainChat {
		result.Note = "sent " + attachment.Name + " to the main chat"
	}
	if to == toFeed {
		result.Note = "sent " + attachment.Name + " to the feed"
	}
	result.Images = images
	return result, nil
}

// destinationOf is where the file goes: here unless the main chat was asked
// for. Here, for a call over MCP, is no conversation: the file is kept and
// its address answered, which is how a program fetches a file for itself. A
// run in the main chat sends there by handing over here.
func destinationOf(run tools.Run, asked string) (string, error) {
	conversation := run.Conversation()
	to := strings.TrimSpace(asked)
	if to == "" {
		to = toHere
	}
	switch to {
	case toHere:
		return toHere, nil
	case toMainChat:
		if conversation != nil && conversation.Kind == models.AgentConversationMain {
			return toHere, nil
		}
		if _, ok := run.(tools.MainChatSending); !ok {
			return "", fmt.Errorf("a file cannot be sent to the main chat from here")
		}
		return toMainChat, nil
	case toFeed:
		if _, ok := run.(tools.MainChatSending); !ok {
			return "", fmt.Errorf("a file cannot be sent to the feed from here")
		}
		return toFeed, nil
	default:
		return "", fmt.Errorf("%q is not here, main_chat or feed", asked)
	}
}

// sentByOf is who sent a file to the main chat, as the line it is posted
// under says: the program by the name it was approved under, or the
// conversation or the run it came from.
func sentByOf(ctx context.Context, run tools.Run) string {
	if name := tools.SenderNameOf(ctx); name != "" {
		return name
	}
	if calling, ok := run.(tools.ProgramCalling); ok && calling.IsCalledByPersonsProgram() {
		return "a program over MCP"
	}
	conversation := run.Conversation()
	switch {
	case conversation.IsGoal() && conversation.GoalTitle != "":
		return fmt.Sprintf("the goal %q", conversation.GoalTitle)
	case conversation != nil && conversation.Kind == models.AgentConversationRun:
		return "a job in the background"
	case conversation != nil && conversation.Kind == models.AgentConversationChat && conversation.Title != "":
		return fmt.Sprintf("the chat %q", conversation.Title)
	case conversation != nil && conversation.Title != "":
		return fmt.Sprintf("the conversation %q", conversation.Title)
	case run.Headless():
		return "a run in the background"
	}
	return "another conversation"
}

// fetchForMainChat reads a file from its source and keeps a copy of it, in
// no conversation until it is posted to the main chat, so that the main chat
// keeps it whatever becomes of the conversation it came from.
func fetchForMainChat(ctx context.Context, run tools.Run, arguments shareArguments) (*fetched, *models.AgentAttachment, error) {
	store := run.Storage()
	if store == nil {
		return nil, nil, fmt.Errorf("nowhere to keep a file")
	}
	var file *fetched
	var err error
	switch arguments.Source {
	case "mail":
		file, err = fromMail(ctx, run, arguments)
	case "computer":
		file, err = fromComputer(ctx, run, arguments)
	case "conversation":
		file, err = fromConversation(ctx, run, arguments)
		if err == nil {
			file.content, err = store.GetFile(ctx, file.existing.ID)
		}
	default:
		return nil, nil, fmt.Errorf("%q is not mail, computer, conversation or upload", arguments.Source)
	}
	if err != nil {
		return nil, nil, err
	}
	limit := uint64(config.MaxSentFileBytes)
	if uint64(len(file.content)) > limit {
		return nil, nil, fmt.Errorf("%s is %d bytes, more than %d; it is too large to send", file.name, len(file.content), limit)
	}
	var attachment *models.AgentAttachment
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		attachment, err = tx.CreateAgentAttachment(&models.AgentAttachment{
			AgentID:     run.Agent().ID,
			MessageID:   models.AttachmentMessageShared,
			Name:        safeName(file.name),
			ContentType: file.contentType,
			Size:        int64(len(file.content)),
		})
		if err != nil {
			return err
		}
		return store.PutFile(ctx, attachment.ID, file.content)
	}); err != nil {
		return nil, nil, err
	}
	return file, attachment, nil
}

// uploadForPerson keeps a file with no bytes, waiting for the program to
// upload them, and answers the address to send them to. It is posted to the
// main chat or the feed when they arrive.
func uploadForPerson(ctx context.Context, run tools.Run, arguments shareArguments, to string) (*tools.Result, error) {
	name := safeName(arguments.Name)
	if strings.TrimSpace(arguments.Name) == "" {
		return nil, fmt.Errorf("an upload needs the file's name, with its extension")
	}
	sending, _ := run.(tools.MainChatSending)
	contentType := strings.TrimSpace(arguments.ContentType)
	if contentType == "" {
		contentType = mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	var attachment *models.AgentAttachment
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		waiting := &models.AgentAttachment{
			AgentID: run.Agent().ID, MessageID: models.AttachmentMessageUpload, Name: name, ContentType: contentType,
		}
		if to == toFeed {
			// Posted to the feed when the bytes arrive, with the line and
			// who sent it as they are kept here.
			waiting.MessageID, waiting.Caption, waiting.SentBy = models.AttachmentMessageUploadFeed, strings.TrimSpace(arguments.Caption), sentByOf(ctx, run)
		}
		attachment, err = tx.CreateAgentAttachment(waiting)
		return err
	}); err != nil {
		return nil, err
	}
	link := sending.UploadLink(attachment.ID)
	if link == "" {
		return nil, fmt.Errorf("no upload address can be made from here; send a file from the person's computer, with source computer")
	}
	destination := "the person's main chat"
	if to == toFeed {
		destination = "a card of the person's feed"
	} else if err := sending.SendToMainChat(ctx, attachment.ID, strings.TrimSpace(arguments.Caption), sentByOf(ctx, run)); err != nil {
		return nil, err
	}
	limit := uint64(config.MaxSentFileBytes)
	result, err := tools.JSONResult(map[string]any{
		"attachment_id": attachment.ID, "name": attachment.Name,
		"upload_url":  link,
		"upload_note": fmt.Sprintf("send the bytes with one PUT within an hour, at most %d bytes: curl -T <file> '<upload_url>'. It is posted to %s when they arrive, and their phone is told.", limit, destination),
	})
	if err != nil {
		return nil, err
	}
	result.Note = "waiting for " + attachment.Name + " to be uploaded"
	return result, nil
}

// FileSource names a file the agent may bring into the conversation: a part
// of a message (Source mail, ItemID and Attachment as mail_read lists them),
// a file on the person's attached computer (Source computer, Computer and
// Path), or a file already in this conversation (Source conversation and
// AttachmentID).
type FileSource struct {
	Source       string
	ItemID       string
	Attachment   string
	Computer     string
	Path         string
	AttachmentID string
}

// FetchIntoConversation brings a file into the conversation as an attachment,
// read with the same permissions share_file reads it with, for a tool that
// works on the file rather than handing it over.
func FetchIntoConversation(ctx context.Context, run tools.Run, source FileSource) (*models.AgentAttachment, error) {
	_, attachment, err := fetchIntoConversation(ctx, run, shareArguments{
		Source: source.Source, ItemID: source.ItemID, Attachment: source.Attachment, Computer: source.Computer, Path: source.Path,
		AttachmentID: source.AttachmentID,
	})
	return attachment, err
}

// fetchIntoConversation reads a file from its source and keeps it as an
// attachment of the conversation, unless it is one already.
func fetchIntoConversation(ctx context.Context, run tools.Run, arguments shareArguments) (*fetched, *models.AgentAttachment, error) {
	store := run.Storage()
	if store == nil {
		return nil, nil, fmt.Errorf("nowhere to keep a file")
	}
	var file *fetched
	var err error
	switch arguments.Source {
	case "mail":
		file, err = fromMail(ctx, run, arguments)
	case "computer":
		file, err = fromComputer(ctx, run, arguments)
	case "conversation":
		file, err = fromConversation(ctx, run, arguments)
	default:
		return nil, nil, fmt.Errorf("%q is not mail, computer or conversation", arguments.Source)
	}
	if err != nil {
		return nil, nil, err
	}
	if len(file.content) > shareBytes {
		return nil, nil, fmt.Errorf("%s is %d bytes, more than %d; it is too large to hand over", file.name, len(file.content), shareBytes)
	}
	attachment := file.existing
	if attachment == nil {
		if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
			attachment, err = tx.CreateAgentAttachment(&models.AgentAttachment{
				AgentID:        run.Agent().ID,
				ConversationID: tools.ConversationIDOf(run),
				MessageID:      models.AttachmentMessageShared,
				Name:           safeName(file.name),
				ContentType:    file.contentType,
				Size:           int64(len(file.content)),
			})
			if err != nil {
				return err
			}
			return store.PutFile(ctx, attachment.ID, file.content)
		}); err != nil {
			return nil, nil, err
		}
	}
	return file, attachment, nil
}

// fromMail is a part of a message the person may read, by the number or
// the name mail_read lists.
func fromMail(ctx context.Context, run tools.Run, arguments shareArguments) (*fetched, error) {
	itemId := strings.TrimSpace(arguments.ItemID)
	wanted := strings.TrimSpace(arguments.Attachment)
	if itemId == "" || wanted == "" {
		return nil, fmt.Errorf("a message's item_id and the attachment's number or name are needed")
	}
	operations := run.Operations()
	views, err := mailbox.GrantedMailboxes(ctx, operations)
	if err != nil {
		return nil, err
	}
	_, thread, err := mailbox.MailboxOfItem(ctx, operations, views, itemId)
	if err != nil {
		return nil, err
	}
	mailId := ""
	for _, entry := range thread.Items {
		if entry.Item.ID == itemId {
			mailId = entry.Item.MailID
		}
	}
	if mailId == "" {
		return nil, fmt.Errorf("there is no message %q", itemId)
	}
	content, err := mailbox.GetContent(ctx, operations, mailId)
	if err != nil {
		return nil, err
	}
	if content == nil || len(content.Attachments) == 0 {
		return nil, fmt.Errorf("the message has no attachments")
	}
	index := -1
	if number, err := strconv.Atoi(wanted); err == nil && number >= 1 && number <= len(content.Attachments) {
		index = content.Attachments[number-1].Index
	} else {
		for _, attachment := range content.Attachments {
			if strings.EqualFold(attachment.Filename, wanted) {
				index = attachment.Index
			}
		}
	}
	if index < 0 {
		names := make([]string, 0, len(content.Attachments))
		for number, attachment := range content.Attachments {
			names = append(names, fmt.Sprintf("%d. %s", number+1, attachment.Filename))
		}
		return nil, fmt.Errorf("no attachment %q on the message; there are: %s", wanted, strings.Join(names, ", "))
	}
	headers, body, err := run.Storage().Get(ctx, mailId)
	if err != nil {
		return nil, err
	}
	part, err := mailparse.PartAt(headers, body, index)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(part.Filename)
	if name == "" {
		name = fmt.Sprintf("attachment-%d", index)
	}
	contentType := part.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return &fetched{name: name, contentType: contentType, content: part.Content}, nil
}

// fromComputer is a file the daemon on the person's computer sends
// across.
func fromComputer(ctx context.Context, run tools.Run, arguments shareArguments) (*fetched, error) {
	if strings.TrimSpace(arguments.Path) == "" {
		return nil, fmt.Errorf("the file's path is needed")
	}
	attached, err := computer.Of(run, arguments.Computer)
	if err != nil {
		return nil, err
	}
	data, err := attached.Ask(ctx, "filesystem", map[string]any{"action": "fetch", "path": arguments.Path}, fetchWait)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Error       string `json:"error"`
		Name        string `json:"name"`
		ContentType string `json:"content_type"`
		Base64      string `json:"base64"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, fmt.Errorf("the computer's answer could not be read: %w", err)
	}
	if answer.Error != "" {
		return nil, fmt.Errorf("%s", answer.Error)
	}
	content, err := base64.StdEncoding.DecodeString(answer.Base64)
	if err != nil {
		return nil, fmt.Errorf("the computer's answer could not be read: %w", err)
	}
	name := strings.TrimSpace(answer.Name)
	if name == "" {
		name = "file"
	}
	contentType := answer.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return &fetched{name: name, contentType: contentType, content: content}, nil
}

// fromConversation is a file already in the conversation: named, not
// copied; its bytes read only when the model wants to look.
func fromConversation(ctx context.Context, run tools.Run, arguments shareArguments) (*fetched, error) {
	id := strings.TrimSpace(arguments.AttachmentID)
	if id == "" {
		return nil, fmt.Errorf("the attachment_id is needed")
	}
	var attachment *models.AgentAttachment
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		attachment, err = tx.GetAgentAttachment(id)
		return err
	}); err != nil {
		return nil, err
	}
	// This conversation's, not merely this agent's. A file belongs to the
	// conversation it was handed to, and the ids of files in other ones
	// are readable — the conversation tool quotes what was said there —
	// so agent-wide would let a turn in one conversation fetch a file out
	// of another, which matters most where a turn can be started by
	// somebody else: a linked group chat.
	if attachment == nil || attachment.AgentID != run.Agent().ID ||
		(attachment.ConversationID != "" && attachment.ConversationID != tools.ConversationIDOf(run)) {
		return nil, fmt.Errorf("there is no attachment %q in this conversation", id)
	}
	file := &fetched{name: attachment.Name, contentType: attachment.ContentType, existing: attachment}
	if arguments.Look && tools.IsImage(attachment.ContentType) && attachment.Size <= lookBytes {
		content, err := run.Storage().GetFile(ctx, attachment.ID)
		if err != nil {
			return nil, err
		}
		file.content = content
	}
	return file, nil
}

// safeName is the file's name as it is kept: no path, nothing empty.
func safeName(name string) string {
	name = strings.TrimSpace(name)
	if at := strings.LastIndexAny(name, `/\`); at >= 0 {
		name = name[at+1:]
	}
	name = strings.Map(func(character rune) rune {
		if character < 0x20 || character == 0x7f {
			return -1
		}
		return character
	}, name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return name
}
