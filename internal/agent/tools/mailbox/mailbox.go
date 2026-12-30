// Package mailbox is what the mailbox tools share: the person's mailboxes
// and folders as the API lists them, a conversation and a message's
// content as the tools read them. No tool of its own.
package mailbox

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// MailboxView is a mailbox as ListMailboxes returns it.
type MailboxView struct {
	Mailbox *models.Mailbox         `json:"mailbox"`
	Folders []*models.MailboxFolder `json:"folders"`
}

const DocumentListMailboxes = `query { ListMailboxes {
	mailbox { id name userId addresses { address } rules { name enabled stop conditions { field header operator value } actions { kind folderId address } }
		agent { granted draftReplies search research triage { enabled } summaries { enabled } autoReply { enabled } } }
	folders { id mailboxId parentId name kind unread total }
} }`

// ListMailboxes is the person's mailboxes with their folders.
func ListMailboxes(ctx context.Context, operations tools.Operations) ([]*MailboxView, error) {
	var result struct {
		ListMailboxes []*MailboxView `json:"ListMailboxes"`
	}
	if err := operations.Execute(ctx, DocumentListMailboxes, nil, &result); err != nil {
		return nil, err
	}
	return result.ListMailboxes, nil
}

// GrantedMailboxes is the mailboxes the agent may reach.
func GrantedMailboxes(ctx context.Context, operations tools.Operations) ([]*MailboxView, error) {
	views, err := ListMailboxes(ctx, operations)
	if err != nil {
		return nil, err
	}
	granted := views[:0:0]
	for _, view := range views {
		if view.Mailbox != nil && view.Mailbox.Agent != nil && view.Mailbox.Agent.Granted {
			granted = append(granted, view)
		}
	}
	return granted, nil
}

// FindMailbox resolves a mailbox by id or name among the granted ones; an
// empty name with exactly one granted mailbox is that one.
func FindMailbox(views []*MailboxView, nameOrId string) (*MailboxView, error) {
	nameOrId = strings.TrimSpace(nameOrId)
	if nameOrId == "" {
		if len(views) == 1 {
			return views[0], nil
		}
		if len(views) == 0 {
			return nil, errorprefix.Errorf("mailbox: the person has not given you any mailbox")
		}
		return nil, errorprefix.Errorf("mailbox: which mailbox? the person has %d: %s", len(views), MailboxNames(views))
	}
	for _, view := range views {
		if view.Mailbox.ID == nameOrId || strings.EqualFold(view.Mailbox.Name, nameOrId) {
			return view, nil
		}
	}
	return nil, errorprefix.Errorf("mailbox: no granted mailbox is called %q; the person has %s", nameOrId, MailboxNames(views))
}

func MailboxNames(views []*MailboxView) string {
	names := make([]string, 0, len(views))
	for _, view := range views {
		names = append(names, fmt.Sprintf("%q", view.Mailbox.Name))
	}
	return strings.Join(names, ", ")
}

// FindFolder resolves a folder by id, path, name or kind within a mailbox. A
// path wins over a name, so "Receipts" is the folder at the top even when
// "Inbox/Receipts" exists too; a name that only fits several nested folders
// is refused with their paths, rather than taken for whichever came first.
func FindFolder(view *MailboxView, nameOrId string) (*models.MailboxFolder, error) {
	nameOrId = strings.TrimSpace(nameOrId)
	if nameOrId == "" {
		return nil, errorprefix.Errorf("mailbox: which folder?")
	}
	for _, folder := range view.Folders {
		if folder.ID == nameOrId {
			return folder, nil
		}
	}
	for _, folder := range view.Folders {
		if strings.EqualFold(FolderPath(view, folder), nameOrId) {
			return folder, nil
		}
	}
	for _, folder := range view.Folders {
		if folder.Kind != models.MailboxFolderKindCustom && strings.EqualFold(string(folder.Kind), nameOrId) {
			return folder, nil
		}
	}
	var named []*models.MailboxFolder
	var paths []string
	for _, folder := range view.Folders {
		if strings.EqualFold(folder.Name, nameOrId) {
			named = append(named, folder)
			paths = append(paths, fmt.Sprintf("%q", FolderPath(view, folder)))
		}
	}
	if len(named) == 1 {
		return named[0], nil
	}
	if len(named) > 1 {
		return nil, errorprefix.Errorf("mailbox: mailbox %q has %d folders called %q: %s; say which by its path", view.Mailbox.Name, len(named), nameOrId, strings.Join(paths, ", "))
	}
	return nil, errorprefix.Errorf("mailbox: mailbox %q has no folder %q; it has %s", view.Mailbox.Name, nameOrId, FolderNames(view))
}

func FolderOfKind(view *MailboxView, kind models.MailboxFolderKind) *models.MailboxFolder {
	for _, folder := range view.Folders {
		if folder.Kind == kind {
			return folder
		}
	}
	return nil
}

func FolderByID(views []*MailboxView, folderId string) (*MailboxView, *models.MailboxFolder) {
	for _, view := range views {
		for _, folder := range view.Folders {
			if folder.ID == folderId {
				return view, folder
			}
		}
	}
	return nil, nil
}

func FolderPath(view *MailboxView, folder *models.MailboxFolder) string {
	byId := map[string]*models.MailboxFolder{}
	for _, candidate := range view.Folders {
		byId[candidate.ID] = candidate
	}
	path := folder.Name
	for parent := byId[folder.ParentID]; parent != nil; parent = byId[parent.ParentID] {
		path = parent.Name + "/" + path
	}
	return path
}

func FolderNames(view *MailboxView) string {
	names := make([]string, 0, len(view.Folders))
	for _, folder := range view.Folders {
		names = append(names, fmt.Sprintf("%q", FolderPath(view, folder)))
	}
	return strings.Join(names, ", ")
}

func MergeProperties(base, extra map[string]any) map[string]any {
	merged := map[string]any{}
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range extra {
		merged[key] = value
	}
	return merged
}

// --- search and read ---------------------------------------------------

// ThreadView is GetMailboxThread as the tools read it.
type ThreadView struct {
	ThreadID string `json:"threadId"`
	Subject  string `json:"subject"`
	Summary  *struct {
		Summary string `json:"summary"`
	} `json:"summary"`
	Items []struct {
		FolderID   string `json:"folderId"`
		FolderName string `json:"folderName"`
		Item       struct {
			ID      string `json:"id"`
			MailID  string `json:"mailId"`
			Seen    bool   `json:"seen"`
			Flagged bool   `json:"flagged"`
			Draft   bool   `json:"draft"`
			Mail    *struct {
				ID         string    `json:"id"`
				From       string    `json:"from"`
				FromName   string    `json:"fromName"`
				Recipients []string  `json:"recipients"`
				Subject    string    `json:"subject"`
				ReceivedAt time.Time `json:"receivedAt"`
				MessageID  string    `json:"messageId"`
			} `json:"mail"`
		} `json:"item"`
	} `json:"items"`
}

const DocumentGetThread = `query ($itemId: String, $threadId: String) { GetMailboxThread(itemId: $itemId, threadId: $threadId) {
	threadId subject summary { summary }
	items { folderId folderName item { id mailId seen flagged draft mail { id from fromName recipients subject receivedAt messageId } } }
} }`

// GetThread reads the conversation of a message by its item id.
func GetThread(ctx context.Context, operations tools.Operations, itemId string) (*ThreadView, error) {
	return GetThreadOrByID(ctx, operations, itemId, "")
}

// GetThreadOrByID reads the conversation of a message by its item id, or by
// the conversation's id when the item id is empty or is gone: a message that
// was moved to another folder has a new item id and the same thread id.
func GetThreadOrByID(ctx context.Context, operations tools.Operations, itemId, threadId string) (*ThreadView, error) {
	variables := map[string]any{}
	if itemId != "" {
		variables["itemId"] = itemId
	}
	if threadId != "" {
		variables["threadId"] = threadId
	}
	name := itemId
	if name == "" {
		name = threadId
	}
	var result struct {
		GetMailboxThread *ThreadView `json:"GetMailboxThread"`
	}
	if err := operations.Execute(ctx, DocumentGetThread, variables, &result); err != nil {
		if strings.Contains(errorprefix.ForPerson(err), "not found") {
			return nil, errorprefix.Errorf("mailbox: there is no message %q; item ids change when a message is moved, so search again", name)
		}
		return nil, err
	}
	if result.GetMailboxThread == nil {
		return nil, errorprefix.Errorf("mailbox: there is no message %q; item ids change when a message is moved, so search again", name)
	}
	return result.GetMailboxThread, nil
}

const DocumentGetContent = `query ($mailId: String!) { GetMailContent(mailId: $mailId) {
	text html attachments { index filename contentType size } headers { key value } facts
} }`

type ContentView struct {
	Text        string `json:"text"`
	HTML        string `json:"html"`
	Attachments []struct {
		Index       int    `json:"index"`
		Filename    string `json:"filename"`
		ContentType string `json:"contentType"`
		Size        int64  `json:"size"`
	} `json:"attachments"`
	Headers []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"headers"`
	Facts []string `json:"facts"`
}

func GetContent(ctx context.Context, operations tools.Operations, mailId string) (*ContentView, error) {
	var result struct {
		GetMailContent *ContentView `json:"GetMailContent"`
	}
	if err := operations.Execute(ctx, DocumentGetContent, map[string]any{"mailId": mailId}, &result); err != nil {
		return nil, err
	}
	return result.GetMailContent, nil
}

// InvitationView is the calendar invitation a message carried, as the reader
// shows it above the message.
type InvitationView struct {
	Method        string `json:"method"`
	Because       string `json:"because,omitempty"`
	Summary       string `json:"summary,omitempty"`
	Location      string `json:"location,omitempty"`
	StartsAt      string `json:"startsAt,omitempty"`
	EndsAt        string `json:"endsAt,omitempty"`
	AllDay        bool   `json:"allDay"`
	Cancelled     bool   `json:"cancelled"`
	Organizer     string `json:"organizer,omitempty"`
	Participation string `json:"participation,omitempty"`
	Attendees     []struct {
		Address       string `json:"address"`
		Name          string `json:"name"`
		Participation string `json:"participation"`
		Role          string `json:"role"`
	} `json:"attendees"`
}

const (
	DocumentGetInvitation = `query ($itemId: String!) { GetMailInvitation(itemId: $itemId) {
	method because summary location startsAt endsAt allDay cancelled organizer participation
	attendees { address name participation role }
} }`

	DocumentAnswerInvitation = `mutation ($requestId: String, $itemId: String!, $answer: String!) { AnswerMailInvitation(requestId: $requestId, itemId: $itemId, answer: $answer) {
	method because summary location startsAt endsAt allDay cancelled organizer participation
	attendees { address name participation role }
} }`
)

// GetInvitation is the invitation a message carried, or nil for a message
// that carried none.
func GetInvitation(ctx context.Context, operations tools.Operations, itemId string) (*InvitationView, error) {
	var result struct {
		GetMailInvitation *InvitationView `json:"GetMailInvitation"`
	}
	if err := operations.Execute(ctx, DocumentGetInvitation, map[string]any{"itemId": itemId}, &result); err != nil {
		return nil, err
	}
	return result.GetMailInvitation, nil
}

// AnswerInvitation says whether the person is coming, which also writes to
// whoever sent the invitation. answer is ACCEPTED, DECLINED or TENTATIVE.
// The server answers a repeated requestId once, so a retry of the same call
// does not mail the organizer again.
func AnswerInvitation(ctx context.Context, operations tools.Operations, requestId, itemId, answer string) (*InvitationView, error) {
	var result struct {
		AnswerMailInvitation *InvitationView `json:"AnswerMailInvitation"`
	}
	if err := operations.Execute(ctx, DocumentAnswerInvitation, map[string]any{"requestId": requestId, "itemId": itemId, "answer": answer}, &result); err != nil {
		return nil, err
	}
	return result.AnswerMailInvitation, nil
}

// MailboxOfItem is the granted mailbox an item is in, and its thread.
func MailboxOfItem(ctx context.Context, operations tools.Operations, views []*MailboxView, itemId string) (*MailboxView, *ThreadView, error) {
	return MailboxOfItemOrThread(ctx, operations, views, itemId, "")
}

// MailboxOfItemOrThread is MailboxOfItem that falls back to the thread id
// when the item id is empty or is gone.
func MailboxOfItemOrThread(ctx context.Context, operations tools.Operations, views []*MailboxView, itemId, threadId string) (*MailboxView, *ThreadView, error) {
	thread, err := GetThreadOrByID(ctx, operations, itemId, threadId)
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range thread.Items {
		if view, _ := FolderByID(views, entry.FolderID); view != nil {
			return view, thread, nil
		}
	}
	return nil, thread, errorprefix.Errorf("mailbox: the message is not in a mailbox the agent may reach")
}

// MailboxProperty is the mailbox parameter every tool of the family takes.
var MailboxProperty = tools.StringProperty("the mailbox, by name or id; optional when the person has one, or when the item says")

// MailboxArguments are the arguments of a tool that takes a mailbox alone.
type MailboxArguments struct {
	Mailbox string `json:"mailbox"`
}

// --- drafts -------------------------------------------------------------

// DraftView is a draft as the tools hold on to one.
type DraftView struct {
	MailboxID string   `json:"mailboxId"`
	ItemID    string   `json:"itemId"`
	Key       string   `json:"key"`
	Subject   string   `json:"subject"`
	From      string   `json:"from"`
	To        []string `json:"to"`
	Cc        []string `json:"cc"`
	Bcc       []string `json:"bcc"`
}

// FindDraft is the draft a tool was given the name of, wherever it is now.
//
// A draft is named by its key, which survives being saved again; an item id
// names one save of it, and stops naming anything the moment the person
// opens the draft in the composer and it saves itself. Both are accepted --
// the key first, then the id -- because a conversation from before keys
// existed, or a draft the person made in the composer, has only the id.
func FindDraft(ctx context.Context, operations tools.Operations, view *MailboxView, name string) (*DraftView, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errorprefix.Errorf("mailbox: which draft? give draft_id")
	}
	var byKey struct {
		FindMailboxDraft *DraftView `json:"FindMailboxDraft"`
	}
	if err := operations.Execute(ctx, `query ($mailboxId: String!, $key: String!) { FindMailboxDraft(mailboxId: $mailboxId, key: $key) { mailboxId itemId key subject from to cc bcc } }`,
		map[string]any{"mailboxId": view.Mailbox.ID, "key": name}, &byKey); err == nil && byKey.FindMailboxDraft != nil {
		return byKey.FindMailboxDraft, nil
	}
	var byItem struct {
		GetMailboxDraft *DraftView `json:"GetMailboxDraft"`
	}
	if err := operations.Execute(ctx, `query ($itemId: String!) { GetMailboxDraft(itemId: $itemId) { mailboxId itemId key subject from to cc bcc } }`,
		map[string]any{"itemId": name}, &byItem); err != nil {
		return nil, errorprefix.Errorf("mailbox: there is no draft %q; it may have been sent or thrown away", name)
	}
	if byItem.GetMailboxDraft == nil || byItem.GetMailboxDraft.MailboxID != view.Mailbox.ID {
		return nil, errorprefix.Errorf("mailbox: there is no draft %q; it may have been sent or thrown away", name)
	}
	return byItem.GetMailboxDraft, nil
}
