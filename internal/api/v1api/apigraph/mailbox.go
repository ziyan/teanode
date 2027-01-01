package apigraph

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/bimi"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mailbox"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/strainer"
)

// The mailbox, as the web UI reads it: the caller's own mailboxes, each with
// its folder tree and counts; the items of a folder, each with the message
// it refers to; and the changes a person makes to what they hold.
//
// Everything here is checked against ownership: a mailbox is the caller's or
// it is not found. The permissions on the Member role — mail:read,
// mail:write, mailbox:manage — say what an owner may do with their own.

type MailboxQuery interface {
	// List the caller's mailboxes, each with its folders and their counts
	ListMailboxes(ctx context.Context) ([]*MailboxView, error)

	// List the items of a folder, newest first, each with its message
	ListMailboxItems(ctx context.Context, arguments ListMailboxItemsArguments) (*MailboxItemPage, error)

	// Get one item with its message
	GetMailboxItem(ctx context.Context, arguments GetMailboxItemArguments) (*models.MailboxItem, error)

	// List a folder as conversations, newest first, one row for each
	ListMailboxThreads(ctx context.Context, arguments ListMailboxThreadsArguments) (*MailboxThreadPage, error)

	// Get the whole conversation a message belongs to, across every folder
	GetMailboxThread(ctx context.Context, arguments GetMailboxThreadArguments) (*MailboxThreadView, error)

	// List the mailing lists this mailbox receives, newest first
	ListMailboxSubscriptions(ctx context.Context, arguments ListMailboxSubscriptionsArguments) (*MailboxSubscriptionPage, error)

	// Read one mailing list's mail, newest first, the way a conversation is read
	ReadMailboxSubscription(ctx context.Context, arguments ReadMailboxSubscriptionArguments) (*MailboxThreadView, error)

	// Get one mailing list this mailbox receives
	GetMailboxSubscription(ctx context.Context, arguments GetMailboxSubscriptionArguments) (*models.MailboxSubscription, error)
}

type MailboxMutation interface {
	// Ask a mailing list to stop writing, the way that list said to ask
	UnsubscribeMailboxSubscription(ctx context.Context, arguments UnsubscribeMailboxSubscriptionArguments) (*models.MailboxSubscription, error)

	// Keep a mailing list out of the Inbox without leaving it: its mail is filed in the Archive, read, and what the Inbox holds from it is filed too
	MuteMailboxSubscription(ctx context.Context, arguments MuteMailboxSubscriptionArguments) (*models.MailboxSubscription, error)

	// Load the pictures in a mailing list's mail without asking, every time
	ShowMailboxSubscriptionImages(ctx context.Context, arguments ShowMailboxSubscriptionImagesArguments) (*models.MailboxSubscription, error)

	// Remember that the reader loaded these messages' remote pictures, so opening them again does not ask
	ShowMailboxItemImages(ctx context.Context, arguments ShowMailboxItemImagesArguments) (int, error)

	// Run the stored rules over the mail already in a folder, as arrival would have, except that nothing is forwarded
	ApplyMailboxRules(ctx context.Context, arguments ApplyMailboxRulesArguments) (*MailboxRuleApplication, error)

	// Set flags on items: read, flagged
	SetMailboxItemFlags(ctx context.Context, arguments SetMailboxItemFlagsArguments) (int, error)

	// Sort messages by hand: the category, the priority, whether a reply is
	// needed, for every message named, with the fields left out kept as
	// they are. What the agent had decided is recorded as a correction it
	// learns from. Needs mail:write.
	SortMailboxItems(ctx context.Context, arguments SortMailboxItemsArguments) (int, error)
	SetMailProposalStatus(ctx context.Context, arguments SetMailProposalStatusArguments) (*models.MailInsight, error)

	// Move items to another folder of the same mailbox
	MoveMailboxItems(ctx context.Context, arguments MoveMailboxItemsArguments) ([]*models.MailboxItem, error)

	// Report messages as junk, or as not junk: moved, and the filter taught
	ReportMailboxJunk(ctx context.Context, arguments ReportMailboxJunkArguments) (int, error)

	// Delete items: into Trash, or for good when they are already there
	DeleteMailboxItems(ctx context.Context, arguments DeleteMailboxItemsArguments) (int, error)

	// Remove everything in Trash
	EmptyMailboxTrash(ctx context.Context, arguments EmptyMailboxTrashArguments) (int, error)

	// Add a folder, at the top or under another
	CreateMailboxFolder(ctx context.Context, arguments CreateMailboxFolderArguments) (*models.MailboxFolder, error)

	// Rename or move a folder the owner made
	UpdateMailboxFolder(ctx context.Context, arguments UpdateMailboxFolderArguments) (*models.MailboxFolder, error)

	// Remove a folder the owner made, and everything in it
	DeleteMailboxFolder(ctx context.Context, arguments DeleteMailboxFolderArguments) error

	// Pin a folder to the top of the rail beside the Inbox and Starred, or take it down
	SetMailboxFolderPinned(ctx context.Context, arguments SetMailboxFolderPinnedArguments) (*models.MailboxFolder, error)

	// Change a mailbox's name, signature, rules or out-of-office setting
	UpdateMailbox(ctx context.Context, arguments UpdateMailboxArguments) (*MailboxView, error)
}

// MailboxView is a mailbox with its folder tree.
type MailboxView struct {
	Mailbox *models.Mailbox         `json:"mailbox"`
	Folders []*models.MailboxFolder `json:"folders"`

	// Unread is the Inbox's unread count, for the switcher and the tab title.
	Unread int64 `json:"unread"`

	// StarredUnread and PriorityUnread are the unread counts of the two
	// views that are not folders — every flagged message, every message
	// the agent marked high — for their rows in the rail and their titles.
	StarredUnread  int64 `json:"starredUnread"`
	PriorityUnread int64 `json:"priorityUnread"`

	// MaxMessageSize is the most a message may be, in bytes, so the compose
	// page can refuse a selection of files before uploading it; zero when
	// there is no limit.
	MaxMessageSize uint64 `json:"maxMessageSize"`
}

// requireMailbox finds a mailbox the caller owns and holds the permission
// for: not found otherwise.
func (self *graph) requireMailbox(ctx context.Context, permission models.Permission, mailboxId string) (*models.Mailbox, error) {
	if err := self.requireService(models.ServiceMailboxes); err != nil {
		return nil, err
	}
	principal, err := self.requirePermission(ctx, permission)
	if err != nil {
		return nil, err
	}
	box, err := self.transaction(ctx).GetMailbox(mailboxId)
	if err != nil {
		return nil, err
	}
	if box == nil || principal.User == nil || box.UserID != principal.User.ID || mailbox.IsOutOfAgentReach(ctx, principal.User.ID, box) {
		return nil, api.ErrNotFound
	}
	return box, nil
}

// requireFolder is requireMailbox by way of a folder.
func (self *graph) requireFolder(ctx context.Context, permission models.Permission, folderId string) (*models.Mailbox, *models.MailboxFolder, error) {
	if _, err := self.requirePermission(ctx, permission); err != nil {
		return nil, nil, err
	}
	folder, err := self.transaction(ctx).GetFolder(folderId)
	if err != nil {
		return nil, nil, err
	}
	if folder == nil {
		return nil, nil, api.ErrNotFound
	}
	mailbox, err := self.requireMailbox(ctx, permission, folder.MailboxID)
	if err != nil {
		return nil, nil, err
	}
	return mailbox, folder, nil
}

// requireItems is the items named, refused unless every one is in a folder
// of a mailbox the caller owns. Returns the items and their mailbox.
func (self *graph) requireItems(ctx context.Context, permission models.Permission, itemIds []string) ([]*models.MailboxItem, *models.Mailbox, error) {
	if _, err := self.requirePermission(ctx, permission); err != nil {
		return nil, nil, err
	}
	if len(itemIds) == 0 {
		return nil, nil, api.ErrInvalidArguments
	}
	tx := self.transaction(ctx)
	var mailbox *models.Mailbox
	folders := map[string]*models.MailboxFolder{}
	items := make([]*models.MailboxItem, 0, len(itemIds))
	for _, itemId := range itemIds {
		item, err := tx.GetItem(itemId)
		if err != nil {
			return nil, nil, err
		}
		if item == nil {
			return nil, nil, api.ErrNotFound
		}
		folder, ok := folders[item.FolderID]
		if !ok {
			if folder, err = tx.GetFolder(item.FolderID); err != nil {
				return nil, nil, err
			}
			if folder == nil {
				return nil, nil, api.ErrNotFound
			}
			folders[item.FolderID] = folder
		}
		if mailbox == nil {
			if mailbox, err = self.requireMailbox(ctx, permission, folder.MailboxID); err != nil {
				return nil, nil, err
			}
		} else if folder.MailboxID != mailbox.ID {
			return nil, nil, api.ErrNotFound
		}
		items = append(items, item)
	}
	return items, mailbox, nil
}

func (self *graph) describeMailbox(ctx context.Context, mailbox *models.Mailbox) (*MailboxView, error) {
	// Counted without what is flagged deleted: a phone that edits a note
	// flags the old version and leaves it for later, and the dashboard shows
	// neither it nor a count that includes it. The notes are counted too, so
	// a folder holding nothing else is shown as notes.
	folders, err := self.transaction(ctx).ListFolders(mailbox.ID, &db.FolderOptions{ShouldExcludeDeleted: true, ShouldCountNotes: true})
	if err != nil {
		return nil, err
	}
	view := &MailboxView{Mailbox: mailbox, Folders: folders, MaxMessageSize: self.config.Current().SMTP.MaxMessageSize.Bytes()}
	for _, folder := range folders {
		if folder.Kind == models.MailboxFolderKindInbox {
			view.Unread = folder.Unread
		}
	}
	unseen, flagged, isDeleted := true, true, false
	tx := self.transaction(ctx)
	aside := []models.MailboxFolderKind{models.MailboxFolderKindJunk, models.MailboxFolderKindTrash}
	if view.StarredUnread, err = tx.CountItems("", &db.ItemOptions{MailboxID: mailbox.ID, Unseen: &unseen, Flagged: &flagged, ExcludeKinds: aside, Deleted: &isDeleted}); err != nil {
		return nil, err
	}
	if mailbox.Agent != nil && mailbox.Agent.Granted && mailbox.Agent.Triage != nil && mailbox.Agent.Triage.Enabled {
		if view.PriorityUnread, err = tx.CountItems("", &db.ItemOptions{MailboxID: mailbox.ID, Unseen: &unseen, Priority: "high", ExcludeKinds: aside, Deleted: &isDeleted}); err != nil {
			return nil, err
		}
	}
	return view, nil
}

func (self *graph) ListMailboxes(ctx context.Context) ([]*MailboxView, error) {
	principal, err := self.requirePermission(ctx, models.PermissionMailRead)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return []*MailboxView{}, nil
	}
	mailboxes, err := self.transaction(ctx).ListMailboxes(principal.User.ID)
	if err != nil {
		return nil, err
	}
	views := make([]*MailboxView, 0, len(mailboxes))
	for _, mailbox := range mailboxes {
		view, err := self.describeMailbox(ctx, mailbox)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

type ListMailboxItemsArguments struct {
	// ID of the folder; or empty with a mailbox id, for every folder at once
	FolderID string `json:"folderId" graphapi:"nullable"`

	// ID of the mailbox, to search all of it
	MailboxID *string `json:"mailboxId"`

	// Part of the sender, a recipient or the subject, case-insensitively
	From    *string `json:"from"`
	To      *string `json:"to"`
	Subject *string `json:"subject"`

	// Received on or after, and before
	Since  *time.Time `json:"since"`
	Before *time.Time `json:"before"`

	// Only with, or only without, an attachment
	HasAttachment *bool `json:"hasAttachment"`

	// How many to skip, for a page of a search across folders
	Offset *int `json:"offset"`

	// Only unread, or only flagged, when set
	Unread  *bool `json:"unread"`
	Flagged *bool `json:"flagged"`

	// Words to search for, over subject, sender, recipients and text
	Search *string `json:"search"`

	// Only messages of one conversation. With a mailbox id and no folder,
	// that is the whole conversation wherever its messages are filed.
	ThreadID *string `json:"threadId"`

	// How many, at most 200; and the item to continue after
	First *int    `json:"first"`
	After *string `json:"after"`

	// Category, Priority and NeedsReply narrow to what the owner's agent
	// worked out: one of the categories, high|normal|low, or messages
	// waiting for an answer.
	Category   *string `json:"category"`
	Priority   *string `json:"priority"`
	NeedsReply *bool   `json:"needsReply"`

	// MailIDs keeps only these messages, for rows a search by meaning ranked.
	MailIDs []string `json:"mailIds" graphapi:"nullable"`
}

// MailboxItemPage is one page of a folder, with how many the folder holds.
type MailboxItemPage struct {
	Items []*models.MailboxItem `json:"items"`
	Total int64                 `json:"total"`
}

func (self *graph) ListMailboxItems(ctx context.Context, arguments ListMailboxItemsArguments) (*MailboxItemPage, error) {
	// What is flagged deleted is on its way out and is not listed here;
	// IMAP lists it until a client expunges it.
	isDeleted := false
	// Newest first by when each message was written, in a folder too: a
	// message moved into the folder is filed by its own date, not put on top
	// for having arrived in the folder last.
	options := &db.ItemOptions{Limit: 50, Flagged: arguments.Flagged, HasAttachment: arguments.HasAttachment, Deleted: &isDeleted, ByReceived: true}
	folderId := arguments.FolderID
	if folderId != "" {
		_, folder, err := self.requireFolder(ctx, models.PermissionMailRead, folderId)
		if err != nil {
			return nil, err
		}
		folderId = folder.ID
	} else if arguments.MailboxID != nil && *arguments.MailboxID != "" {
		mailbox, err := self.requireMailbox(ctx, models.PermissionMailRead, *arguments.MailboxID)
		if err != nil {
			return nil, err
		}
		options.MailboxID = mailbox.ID
	} else {
		return nil, api.ErrInvalidArguments
	}
	if arguments.From != nil {
		options.From = strings.TrimSpace(*arguments.From)
	}
	if arguments.To != nil {
		options.To = strings.TrimSpace(*arguments.To)
	}
	if arguments.Subject != nil {
		options.Subject = strings.TrimSpace(*arguments.Subject)
	}
	if arguments.Since != nil {
		options.Since = *arguments.Since
	}
	if arguments.Before != nil {
		options.Before = *arguments.Before
	}
	if arguments.Offset != nil && *arguments.Offset > 0 {
		options.Offset = *arguments.Offset
	}
	if arguments.Unread != nil {
		options.Unseen = arguments.Unread
	}
	if arguments.Search != nil {
		options.Search = strings.TrimSpace(*arguments.Search)
	}
	if arguments.Category != nil {
		options.Category = strings.ToLower(strings.TrimSpace(*arguments.Category))
	}
	if arguments.Priority != nil {
		options.Priority = strings.ToLower(strings.TrimSpace(*arguments.Priority))
	}
	// A view over the whole mailbox — Starred, Priority — leaves out what
	// was thrown away or junked; those are reached in their own folders.
	if folderId == "" && (options.Flagged != nil || options.Priority != "") {
		options.ExcludeKinds = []models.MailboxFolderKind{models.MailboxFolderKindJunk, models.MailboxFolderKindTrash}
	}
	// A search of the whole mailbox is a search of its mail, and a phone's
	// notes are not mail; they are found in the folder that holds them.
	if folderId == "" {
		options.ExcludeMailKinds = []models.MailKind{models.MailKindNote}
	}
	if arguments.NeedsReply != nil {
		options.NeedsReply = arguments.NeedsReply
	}
	if len(arguments.MailIDs) > 0 {
		options.MailIDs = arguments.MailIDs
	}
	if arguments.ThreadID != nil {
		options.ThreadID = strings.TrimSpace(*arguments.ThreadID)
	}
	if arguments.First != nil && *arguments.First > 0 {
		options.Limit = min(*arguments.First, 200)
	}
	if arguments.After != nil && folderId != "" {
		// A UID cursor is a folder's; across the mailbox the page is by
		// offset, and a cursor sent anyway is ignored rather than obeyed.
		options.Cursor = *arguments.After
	}
	tx := self.transaction(ctx)
	items, err := tx.ListItems(folderId, options)
	if err != nil {
		return nil, err
	}
	total, err := tx.CountItems(folderId, options)
	if err != nil {
		return nil, err
	}
	if err := self.attachMails(ctx, items); err != nil {
		return nil, err
	}
	return &MailboxItemPage{Items: items, Total: total}, nil
}

// attachMails resolves each item's message, in one query.
func (self *graph) attachMails(ctx context.Context, items []*models.MailboxItem) error {
	if len(items) == 0 {
		return nil
	}
	mailIds := make([]string, 0, len(items))
	for _, item := range items {
		mailIds = append(mailIds, item.MailID)
	}
	mails, err := self.transaction(ctx).GetMails(mailIds, nil)
	if err != nil {
		return err
	}
	for index, item := range items {
		item.Mail = mails[index]
	}
	if err := self.attachInsights(ctx, items); err != nil {
		return err
	}
	return self.attachLogos(ctx, mails)
}

// attachInsights hangs what the owner's agent worked out on each item. The
// items of one call are one mailbox's, so the mailbox is the first item's
// folder's; an insight belongs to a mailbox, not to a message.
func (self *graph) attachInsights(ctx context.Context, items []*models.MailboxItem) error {
	if len(items) == 0 {
		return nil
	}
	tx := self.transaction(ctx)
	folder, err := tx.GetFolder(items[0].FolderID)
	if err != nil || folder == nil {
		return err
	}
	mailIds := make([]string, 0, len(items))
	for _, item := range items {
		mailIds = append(mailIds, item.MailID)
	}
	insights, err := tx.GetMailInsights(folder.MailboxID, mailIds)
	if err != nil {
		return err
	}
	for _, item := range items {
		item.Insight = insights[item.MailID]
	}
	return nil
}

// attachLogos hangs the sender's published mark on each message that has one
// and has earned it.
//
// One query for all of them: a list of fifty messages is a handful of distinct
// sending domains, and asking per message would be fifty round trips to say
// the same few things. Nothing is fetched here — what is not in the cache is
// simply not shown, and the background pass will have it by the next visit.
func (self *graph) attachLogos(ctx context.Context, mails []*models.Mail) error {
	domains := make([]string, 0, len(mails))
	for _, mail := range mails {
		if !mail.DMARCPassed() {
			continue
		}
		if domain := mail.SenderDomain(); domain != "" {
			domains = append(domains, domain)
		}
	}
	if len(domains) == 0 {
		return nil
	}
	logos, err := self.transaction(ctx).ListBimiLogos(domains, bimi.DefaultSelector)
	if err != nil {
		return err
	}
	for _, mail := range mails {
		if !mail.DMARCPassed() {
			continue
		}
		domain := mail.SenderDomain()
		if logo := logos[domain]; logo != nil && logo.ContentType != "" {
			mail.LogoDomain = domain
		}
	}
	return nil
}

// Conversations. A conversation is every message sharing a thread id, which
// the server works out from the In-Reply-To and References headers when it
// stores a message. It is not a stored thing and has no id of its own beyond
// the id of the message that started it.

type ListMailboxThreadsArguments struct {
	// ID of the folder; or empty with a mailbox id, for every folder at once
	FolderID string `json:"folderId" graphapi:"nullable"`

	// ID of the mailbox, to search all of it
	MailboxID *string `json:"mailboxId"`

	// The same filters a list of messages takes
	From          *string    `json:"from"`
	To            *string    `json:"to"`
	Subject       *string    `json:"subject"`
	Since         *time.Time `json:"since"`
	Before        *time.Time `json:"before"`
	HasAttachment *bool      `json:"hasAttachment"`
	Unread        *bool      `json:"unread"`
	Flagged       *bool      `json:"flagged"`
	Search        *string    `json:"search"`

	// How many to skip, and how many to return, at most 200
	Offset *int `json:"offset"`
	First  *int `json:"first"`

	// Category, Priority and NeedsReply narrow to what the owner's agent
	// worked out: one of the categories, high|normal|low, or messages
	// waiting for an answer.
	Category   *string `json:"category"`
	Priority   *string `json:"priority"`
	NeedsReply *bool   `json:"needsReply"`

	// MailIDs keeps only these messages, for rows a search by meaning ranked.
	MailIDs []string `json:"mailIds" graphapi:"nullable"`
}

// MailboxThreadPage is one page of a folder's conversations, with how many
// conversations the folder holds.
type MailboxThreadPage struct {
	Threads []*models.MailboxThread `json:"threads"`
	Total   int64                   `json:"total"`
}

// ListMailboxThreads is a folder read as conversations rather than messages:
// one row for each, carrying the newest of its messages in that folder.
func (self *graph) ListMailboxThreads(ctx context.Context, arguments ListMailboxThreadsArguments) (*MailboxThreadPage, error) {
	isDeleted := false
	// Newest first by when each message was written, in a folder too: a
	// message moved into the folder is filed by its own date, not put on top
	// for having arrived in the folder last.
	options := &db.ItemOptions{Limit: 50, Flagged: arguments.Flagged, HasAttachment: arguments.HasAttachment, Deleted: &isDeleted, ByReceived: true}
	folderId := arguments.FolderID
	if folderId != "" {
		_, folder, err := self.requireFolder(ctx, models.PermissionMailRead, folderId)
		if err != nil {
			return nil, err
		}
		folderId = folder.ID
	} else if arguments.MailboxID != nil && *arguments.MailboxID != "" {
		mailbox, err := self.requireMailbox(ctx, models.PermissionMailRead, *arguments.MailboxID)
		if err != nil {
			return nil, err
		}
		options.MailboxID = mailbox.ID
	} else {
		return nil, api.ErrInvalidArguments
	}
	if arguments.From != nil {
		options.From = strings.TrimSpace(*arguments.From)
	}
	if arguments.To != nil {
		options.To = strings.TrimSpace(*arguments.To)
	}
	if arguments.Subject != nil {
		options.Subject = strings.TrimSpace(*arguments.Subject)
	}
	if arguments.Since != nil {
		options.Since = *arguments.Since
	}
	if arguments.Before != nil {
		options.Before = *arguments.Before
	}
	if arguments.Unread != nil {
		options.Unseen = arguments.Unread
	}
	if arguments.Search != nil {
		options.Search = strings.TrimSpace(*arguments.Search)
	}
	if arguments.Category != nil {
		options.Category = strings.ToLower(strings.TrimSpace(*arguments.Category))
	}
	if arguments.Priority != nil {
		options.Priority = strings.ToLower(strings.TrimSpace(*arguments.Priority))
	}
	// A view over the whole mailbox — Starred, Priority — leaves out what
	// was thrown away or junked; those are reached in their own folders.
	if folderId == "" && (options.Flagged != nil || options.Priority != "") {
		options.ExcludeKinds = []models.MailboxFolderKind{models.MailboxFolderKindJunk, models.MailboxFolderKindTrash}
	}
	// A search of the whole mailbox is a search of its mail, and a phone's
	// notes are not mail; they are found in the folder that holds them.
	if folderId == "" {
		options.ExcludeMailKinds = []models.MailKind{models.MailKindNote}
	}
	if arguments.NeedsReply != nil {
		options.NeedsReply = arguments.NeedsReply
	}
	if len(arguments.MailIDs) > 0 {
		options.MailIDs = arguments.MailIDs
	}
	if arguments.Offset != nil && *arguments.Offset > 0 {
		options.Offset = *arguments.Offset
	}
	if arguments.First != nil && *arguments.First > 0 {
		options.Limit = min(*arguments.First, 200)
	}
	tx := self.transaction(ctx)
	threads, err := tx.ListThreads(folderId, options)
	if err != nil {
		return nil, err
	}
	total, err := tx.CountThreads(folderId, options)
	if err != nil {
		return nil, err
	}
	items := make([]*models.MailboxItem, 0, len(threads))
	for _, thread := range threads {
		if thread.Item != nil {
			items = append(items, thread.Item)
		}
	}
	if err := self.attachMails(ctx, items); err != nil {
		return nil, err
	}
	return &MailboxThreadPage{Threads: threads, Total: total}, nil
}

type GetMailboxThreadArguments struct {
	// Any message of the conversation. The conversation is found from it, so
	// that a link to a message keeps working. May be empty when ThreadID is
	// given.
	ItemID string `json:"itemId" graphapi:"nullable"`

	// The conversation's id, which a message keeps when it is moved to
	// another folder although its item id does not. Read when the item id is
	// empty or is gone, so that a link to a message that has since been moved
	// still opens it.
	ThreadID string `json:"threadId" graphapi:"nullable"`
}

// MailboxThreadView is a conversation as it is read: every message of it in
// this mailbox, newest first, whatever folder each is in.
type MailboxThreadView struct {
	// ThreadID is the id of the message that began the conversation.
	ThreadID string `json:"threadId"`

	// Subject is the conversation's subject, from its oldest message, with
	// the Re: and Fwd: the answers added left off.
	Subject string `json:"subject"`

	// Items are its messages, newest first, each with the folder it is in.
	Items []*MailboxThreadItem `json:"items"`

	// Truncated says the conversation has more messages than were returned,
	// so that a reader showing it can say so rather than quietly leaving
	// the oldest out.
	Truncated bool `json:"truncated"`

	// Summary is what the owner's agent wrote about the conversation, when
	// the agent summarizes this mailbox; nil otherwise.
	Summary *ThreadSummaryView `json:"summary"`

	// HeldReply is the reply the owner's agent is holding for this
	// conversation, if any: the reader offers to cancel it or take it over.
	HeldReply *models.AgentReply `json:"heldReply"`
}

// ThreadSummaryView is a conversation's summary as the reader shows it: the
// text, how far it reads, and whether a fresher one is on its way.
type ThreadSummaryView struct {
	Summary       string    `json:"summary"`
	ThroughMailID string    `json:"throughMailId"`
	MessageCount  int       `json:"messageCount"`
	Model         string    `json:"model"`
	CreatedAt     time.Time `json:"createdAt"`

	// Stale says the conversation has grown past what the summary covers;
	// Pending says a run has been queued to catch it up, so the reader may
	// ask again in a moment. An empty summary that is pending is one being
	// written for the first time.
	Stale   bool `json:"stale"`
	Pending bool `json:"pending"`
}

// threadLimit is how many messages of one conversation are returned. Long
// enough that no ordinary conversation reaches it, and bounded because the
// whole of it is rendered at once.
const threadLimit = 200

// MailboxThreadItem is one message of a conversation, and where it is filed.
type MailboxThreadItem struct {
	Item *models.MailboxItem `json:"item"`

	// FolderID and FolderName say where this message is, so the reader can
	// tell you a message of the conversation is in Archive or in Sent.
	FolderID   string `json:"folderId"`
	FolderName string `json:"folderName"`

	// FolderKind is the folder's kind — inbox, sent, drafts and so on, or
	// empty for a folder the owner made.
	FolderKind string `json:"folderKind"`
}

// GetMailboxThread is the whole conversation a message belongs to, across
// every folder of that mailbox.
//
// Across folders rather than within one because the answers are in Sent while
// the conversation is being read from the Inbox, and a conversation missing
// your own replies reads as though you never answered.
func (self *graph) GetMailboxThread(ctx context.Context, arguments GetMailboxThreadArguments) (*MailboxThreadView, error) {
	if arguments.ItemID == "" && arguments.ThreadID == "" {
		return nil, api.ErrInvalidArguments
	}
	tx := self.transaction(ctx)
	var items []*models.MailboxItem
	var mailbox *models.Mailbox
	threadId := arguments.ThreadID
	if arguments.ItemID != "" {
		var err error
		items, mailbox, err = self.requireItems(ctx, models.PermissionMailRead, []string{arguments.ItemID})
		// A message moved since it was named is found by its thread instead.
		isFoundByThread := errors.Is(err, api.ErrNotFound) && arguments.ThreadID != ""
		if err != nil && !isFoundByThread {
			return nil, err
		}
		if err == nil {
			mails, err := tx.GetMails([]string{items[0].MailID}, nil)
			if err != nil {
				return nil, err
			}
			if len(mails) == 0 || mails[0] == nil {
				return nil, api.ErrNotFound
			}
			threadId = mails[0].ThreadID
			if threadId == "" {
				// A message stored before conversations existed, or by a path that
				// did not work one out. It is a conversation of one.
				threadId = mails[0].ID
			}
		}
	}
	if mailbox == nil {
		// The message's item is gone, as it is when the message was moved to
		// another folder, so the conversation is found by its id among this
		// person's own mailboxes only.
		var err error
		if mailbox, items, err = self.findThread(ctx, threadId); err != nil {
			return nil, err
		}
	}

	// By when each message was written, not by when its item was filed:
	// moving a message to another folder makes a new item with a new
	// added_at, and a conversation ordered that way puts whatever was last
	// archived at the top of it.
	// Without what is flagged deleted, as every list the dashboard shows is.
	isDeleted := false
	found, err := tx.ListItems("", &db.ItemOptions{
		MailboxID:  mailbox.ID,
		ThreadID:   threadId,
		ByReceived: true,
		Limit:      threadLimit,
		Deleted:    &isDeleted,
	})
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		// The message itself, at least: a thread id that matches nothing
		// means the message predates threading.
		found = items
	}
	if err := self.attachMails(ctx, found); err != nil {
		return nil, err
	}

	view, err := self.threadViewOf(ctx, mailbox, found, arguments.ItemID)
	if err != nil {
		return nil, err
	}
	view.ThreadID = threadId

	// The subject of the message that started the conversation, which is the
	// one the answers all carry with a Re: in front. Its id is the
	// conversation's id, so it is found by name rather than by position —
	// a very long conversation returns only its newest messages, and the
	// oldest of those is somebody's reply.
	named := view.Items[len(view.Items)-1]
	for _, entry := range view.Items {
		if entry.Item.MailID == threadId {
			named = entry
			break
		}
	}
	if named.Item.Mail != nil {
		view.Subject = threadSubject(named.Item.Mail.Subject)
	}
	view.Summary = self.threadSummary(ctx, mailbox, threadId, found)
	if held, err := tx.ListAgentReplies(&db.AgentReplyFilter{MailboxID: mailbox.ID, ThreadID: threadId, Statuses: []models.AgentReplyStatus{models.AgentReplyHeld}}, &db.Options{Limit: 1}); err != nil {
		return nil, err
	} else if len(held) > 0 {
		view.HeldReply = held[0]
	}
	return view, nil
}

// findThread is the person's mailbox that holds the conversation with this
// id, and its messages that are not flagged deleted, newest first. The
// conversation's id is the same before and after a message is moved, which an
// item's id is not.
func (self *graph) findThread(ctx context.Context, threadId string) (*models.Mailbox, []*models.MailboxItem, error) {
	if err := self.requireService(models.ServiceMailboxes); err != nil {
		return nil, nil, err
	}
	principal, err := self.requirePermission(ctx, models.PermissionMailRead)
	if err != nil {
		return nil, nil, err
	}
	if principal.User == nil {
		return nil, nil, api.ErrNotFound
	}
	tx := self.transaction(ctx)
	mailboxes, err := tx.ListMailboxes(principal.User.ID)
	if err != nil {
		return nil, nil, err
	}
	isDeleted := false
	for _, box := range mailboxes {
		if mailbox.IsOutOfAgentReach(ctx, principal.User.ID, box) {
			continue
		}
		found, err := tx.ListItems("", &db.ItemOptions{
			MailboxID:  box.ID,
			ThreadID:   threadId,
			ByReceived: true,
			Limit:      threadLimit,
			Deleted:    &isDeleted,
		})
		if err != nil {
			return nil, nil, err
		}
		if len(found) > 0 {
			return box, found, nil
		}
	}
	return nil, nil, api.ErrNotFound
}

// threadSummary is the agent's summary of a conversation, for a mailbox the
// agent summarizes. Opening a conversation the summary has fallen behind
// on, or one that has none, queues the run that writes it: the reader is the
// one place a summary is wanted at once, so it is the one place that asks.
func (self *graph) threadSummary(ctx context.Context, mailbox *models.Mailbox, threadId string, items []*models.MailboxItem) *ThreadSummaryView {
	source := mailbox.Agent
	if source == nil || !source.Granted || source.Summaries == nil || !source.Summaries.Enabled {
		return nil
	}
	configuration := self.config.Current()
	if !agent.FeatureAllowed(configuration, "summaries") {
		return nil
	}
	// A conversation of one is not worth a summary: the message is on the
	// screen under it. Counted by message and not by item -- a message
	// somebody sends to themselves is filed in Sent and in the Inbox, which
	// is two items and one message, and it was the one kind of single
	// message that got itself summarized and then went on showing the
	// summary. First of all, because most threads are one message and this
	// is read every time one is opened: the lookup below is a query that
	// would be thrown away.
	if agent.CountMessages(items) < 2 {
		return nil
	}
	tx := self.transaction(ctx)
	summary, err := tx.GetThreadSummary(mailbox.ID, threadId)
	if err != nil {
		log.Warningf("cannot read the summary of conversation %q: %s", threadId, err)
		return nil
	}
	// The newest message the mailbox has of the conversation, which is
	// what a fresh summary reads through.
	newest := ""
	var newestAt time.Time
	for _, item := range items {
		if item.Mail != nil && (newest == "" || item.Mail.ReceivedAt.After(newestAt)) {
			newest, newestAt = item.MailID, item.Mail.ReceivedAt
		}
	}
	view := &ThreadSummaryView{}
	if summary != nil {
		view.Summary = summary.Summary
		view.ThroughMailID = summary.ThroughMailID
		view.MessageCount = summary.MessageCount
		view.Model = summary.Model
		view.CreatedAt = summary.CreatedAt
		view.Stale = summary.ThroughMailID != newest
	} else {
		view.Stale = true
	}
	if !view.Stale {
		return view
	}
	owner, err := tx.GetAgentByUser(mailbox.UserID)
	if err != nil || owner == nil || !owner.Active() {
		return view
	}
	if _, err := tx.EnqueueAgentJob(&models.AgentJob{AgentID: owner.ID, MailboxID: mailbox.ID, Kind: models.AgentJobSummarize, SubjectID: threadId}); err != nil {
		log.Warningf("cannot queue a summary of conversation %q: %s", threadId, err)
		return view
	}
	view.Pending = true
	return view
}

// threadViewOf turns a mailbox's items into what a reader shows: one entry per
// message, each saying which folder it is filed in.
//
// One entry per message, not per item. A message you sent to somebody on this
// server is one row filed in your Sent folder and in their Inbox — and when
// you send to yourself, in both of yours — so listing items would show the
// same message twice, once under each folder. The copy that was asked for
// wins, so a link to a message opens on that copy; otherwise the first, which
// is the most recently filed.
//
// Shared by a conversation and by a mailing list, which are read the same way
// and differ only in what gathers the messages.
func (self *graph) threadViewOf(ctx context.Context, mailbox *models.Mailbox,
	items []*models.MailboxItem, preferred string) (*MailboxThreadView, error) {
	folders, err := self.transaction(ctx).ListFolders(mailbox.ID, &db.FolderOptions{ShouldExcludeDeleted: true})
	if err != nil {
		return nil, err
	}
	byId := make(map[string]*models.MailboxFolder, len(folders))
	for _, folder := range folders {
		byId[folder.ID] = folder
	}

	view := &MailboxThreadView{Items: make([]*MailboxThreadItem, 0, len(items))}
	at := make(map[string]int, len(items))
	for _, item := range items {
		entry := &MailboxThreadItem{Item: item, FolderID: item.FolderID}
		if folder := byId[item.FolderID]; folder != nil {
			entry.FolderName = folder.Name
			entry.FolderKind = string(folder.Kind)
		}
		if index, seen := at[item.MailID]; seen {
			if item.ID == preferred {
				view.Items[index] = entry
			}
			continue
		}
		at[item.MailID] = len(view.Items)
		view.Items = append(view.Items, entry)
	}
	view.Truncated = len(items) >= threadLimit
	return view, nil
}

// threadSubject strips the Re: and Fwd: that answering adds, so a
// conversation is named once rather than "Re: Re: Fwd: hello".
func threadSubject(subject string) string {
	for {
		trimmed := strings.TrimSpace(subject)
		lowered := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lowered, "re:"):
			subject = trimmed[len("re:"):]
		case strings.HasPrefix(lowered, "fw:"):
			subject = trimmed[len("fw:"):]
		case strings.HasPrefix(lowered, "fwd:"):
			subject = trimmed[len("fwd:"):]
		default:
			return trimmed
		}
	}
}

type GetMailboxItemArguments struct {
	ItemID string `json:"itemId"`
}

func (self *graph) GetMailboxItem(ctx context.Context, arguments GetMailboxItemArguments) (*models.MailboxItem, error) {
	items, _, err := self.requireItems(ctx, models.PermissionMailRead, []string{arguments.ItemID})
	if err != nil {
		return nil, err
	}
	if err := self.attachMails(ctx, items); err != nil {
		return nil, err
	}
	return items[0], nil
}

type SetMailboxItemFlagsArguments struct {
	ItemIDs []string `json:"itemIds"`
	Seen    *bool    `json:"seen"`
	Flagged *bool    `json:"flagged"`
}

func (self *graph) SetMailboxItemFlags(ctx context.Context, arguments SetMailboxItemFlagsArguments) (int, error) {
	if _, _, err := self.requireItems(ctx, models.PermissionMailWrite, arguments.ItemIDs); err != nil {
		return 0, err
	}
	changed, err := self.transaction(ctx).SetItemFlags(arguments.ItemIDs, models.MailboxItemFlags{Seen: arguments.Seen, Flagged: arguments.Flagged})
	if err != nil {
		return 0, translateError(err)
	}
	return int(changed), nil
}

type SortMailboxItemsArguments struct {
	ItemIDs    []string `json:"itemIds"`
	Category   *string  `json:"category"`
	Priority   *string  `json:"priority"`
	NeedsReply *bool    `json:"needsReply"`
}

func (self *graph) SortMailboxItems(ctx context.Context, arguments SortMailboxItemsArguments) (int, error) {
	items, mailbox, err := self.requireItems(ctx, models.PermissionMailWrite, arguments.ItemIDs)
	if err != nil {
		return 0, err
	}
	var category, priority string
	if arguments.Category != nil {
		category = strings.ToLower(strings.TrimSpace(*arguments.Category))
	}
	if arguments.Priority != nil {
		priority = strings.ToLower(strings.TrimSpace(*arguments.Priority))
		switch priority {
		case "high", "normal", "low":
		default:
			return 0, fmt.Errorf("%w: priority is high, normal or low", api.ErrInvalidArguments)
		}
	}
	if category == "" && priority == "" && arguments.NeedsReply == nil {
		return 0, api.ErrInvalidArguments
	}
	tx := self.transaction(ctx)
	owner, err := tx.GetAgentByUser(mailbox.UserID)
	if err != nil {
		return 0, err
	}
	// An agent row made so that the person can chat learns nothing from this.
	if owner.IsPlaceholder() {
		owner = nil
	}
	mailIds := make([]string, 0, len(items))
	for _, item := range items {
		mailIds = append(mailIds, item.MailID)
	}
	existing, err := tx.GetMailInsights(mailbox.ID, mailIds)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, item := range items {
		before := existing[item.MailID]
		after := &models.MailInsight{MailID: item.MailID, MailboxID: mailbox.ID, Category: "other", Priority: "normal"}
		if before != nil {
			copied := *before
			after = &copied
		} else if owner != nil {
			after.AgentID = owner.ID
		}
		if category != "" {
			after.Category = category
		}
		if priority != "" {
			after.Priority = priority
		}
		if arguments.NeedsReply != nil {
			after.NeedsReply = *arguments.NeedsReply
		}
		if err := tx.PutMailInsight(after); err != nil {
			return changed, translateError(err)
		}
		if owner != nil {
			mail, err := tx.GetMail(item.MailID, nil)
			if err != nil {
				return changed, err
			}
			if err := agent.RecordSorted(tx, owner.ID, mailbox.ID, mail, before, after); err != nil {
				return changed, err
			}
		}
		changed++
	}
	return changed, nil
}

type ShowMailboxItemImagesArguments struct {
	// IDs of the items whose pictures were loaded
	ItemIDs []string `json:"itemIds"`

	// Show: false forgets the choice, so the question is asked again
	Show bool `json:"show"`
}

// ShowMailboxItemImages remembers that the reader loaded these messages'
// remote pictures.
//
// Recorded because the question has already been answered, and answering it
// again protects nobody: the sender was told the message was opened the first
// time. It is remembered per mailbox, since two people who received the same
// message decide separately.
func (self *graph) ShowMailboxItemImages(ctx context.Context, arguments ShowMailboxItemImagesArguments) (int, error) {
	if _, _, err := self.requireItems(ctx, models.PermissionMailWrite, arguments.ItemIDs); err != nil {
		return 0, err
	}
	if err := self.transaction(ctx).SetItemImages(arguments.ItemIDs, arguments.Show); err != nil {
		return 0, translateError(err)
	}
	return len(arguments.ItemIDs), nil
}

type MoveMailboxItemsArguments struct {
	ItemIDs  []string `json:"itemIds"`
	FolderID string   `json:"folderId"`
}

func (self *graph) MoveMailboxItems(ctx context.Context, arguments MoveMailboxItemsArguments) ([]*models.MailboxItem, error) {
	items, mailbox, err := self.requireItems(ctx, models.PermissionMailWrite, arguments.ItemIDs)
	if err != nil {
		return nil, err
	}
	target, err := self.transaction(ctx).GetFolder(arguments.FolderID)
	if err != nil {
		return nil, err
	}
	if target == nil || target.MailboxID != mailbox.ID {
		return nil, api.ErrNotFound
	}
	tx := self.transaction(ctx)
	// A sorted message the person files by hand is a correction, when it
	// is their hand: the agent's own moves teach it nothing.
	var corrections []*models.MailboxItem
	if db.PrincipalFromContext(ctx).ActorKind != models.AuditActorAgent && mailbox.Agent != nil && mailbox.Agent.Granted {
		corrections = items
	}
	moved, err := tx.MoveItems(arguments.ItemIDs, target.ID)
	if err != nil {
		return nil, translateError(err)
	}
	if err := self.attachMails(ctx, moved); err != nil {
		return nil, err
	}
	if len(corrections) > 0 {
		self.recordFiled(ctx, mailbox, corrections, target)
	}
	return moved, nil
}

// recordFiled records where the person filed messages the agent had
// sorted, as corrections for the next sorting.
func (self *graph) recordFiled(ctx context.Context, mailbox *models.Mailbox, items []*models.MailboxItem, target *models.MailboxFolder) {
	tx := self.transaction(ctx)
	found, err := tx.GetAgentByUser(mailbox.UserID)
	if err != nil || found == nil || found.IsPlaceholder() {
		return
	}
	mailIds := mailIdsOf(items)
	insights, err := tx.GetMailInsights(mailbox.ID, mailIds)
	if err != nil || len(insights) == 0 {
		return
	}
	mails, err := tx.GetMails(mailIds, nil)
	if err != nil {
		return
	}
	for _, mail := range mails {
		if mail == nil {
			continue
		}
		insight := insights[mail.ID]
		if insight == nil || target.Kind == models.MailboxFolderKindTrash || target.Kind == models.MailboxFolderKindJunk {
			continue
		}
		if err := agent.RecordFiled(tx, found.ID, mailbox.ID, mail, insight, target.Name); err != nil {
			log.Warningf("cannot record the correction for message %q: %s", mail.ID, err)
		}
	}
}

type DeleteMailboxItemsArguments struct {
	ItemIDs []string `json:"itemIds"`
}

// DeleteMailboxItems moves items to Trash, and removes for good the ones
// already there. The message itself is touched by neither: retention takes
// it once nothing holds it.
func (self *graph) DeleteMailboxItems(ctx context.Context, arguments DeleteMailboxItemsArguments) (int, error) {
	items, mailbox, err := self.requireItems(ctx, models.PermissionMailWrite, arguments.ItemIDs)
	if err != nil {
		return 0, err
	}
	tx := self.transaction(ctx)
	trash, err := tx.GetFolderByKind(mailbox.ID, models.MailboxFolderKindTrash)
	if err != nil {
		return 0, err
	}
	var toTrash, toRemove []string
	count := 0
	for _, item := range items {
		// A draft is the one message nobody wants back: gone for good, with
		// its row and its bytes, rather than moved to Trash.
		if item.Draft {
			if err := self.removeDraft(ctx, tx, mailbox, item.ID); err != nil {
				return 0, err
			}
			count++
			continue
		}
		if trash == nil || item.FolderID == trash.ID {
			toRemove = append(toRemove, item.ID)
		} else {
			toTrash = append(toTrash, item.ID)
		}
	}
	if len(toTrash) > 0 {
		moved, err := tx.MoveItems(toTrash, trash.ID)
		if err != nil {
			return 0, translateError(err)
		}
		count += len(moved)
	}
	if len(toRemove) > 0 {
		removed, err := tx.DeleteItems(toRemove)
		if err != nil {
			return 0, translateError(err)
		}
		count += int(removed)
	}
	return count, nil
}

type ReportMailboxJunkArguments struct {
	// The messages being reported, which the dashboard passes as the whole
	// conversation in this folder.
	ItemIDs []string `json:"itemIds"`

	// NotJunk reverses it: back to the Inbox, and the filter told it was
	// wrong. Default false, which is reporting junk.
	NotJunk *bool `json:"notJunk"`
}

// ReportMailboxJunk moves messages to Junk and teaches the spam filter what
// they are — or, with notJunk, back to the Inbox and the opposite.
//
// Moving without teaching leaves the next one from the same sender in the
// Inbox, and teaching without moving leaves the reader looking at what they
// have just called junk. It is one action because it is one intention.
//
// The permission is the owner's over their own mailbox, not the server
// manager's: a person reporting junk in their own Inbox is doing something to
// their own mail. What it teaches is the one classifier this server has, so
// on a server with several people one person's judgement does inform
// everybody's filter — which is the tradeoff a shared Bayesian filter is.
func (self *graph) ReportMailboxJunk(ctx context.Context, arguments ReportMailboxJunkArguments) (int, error) {
	if len(arguments.ItemIDs) == 0 {
		return 0, nil
	}
	items, mailbox, err := self.requireItems(ctx, models.PermissionMailWrite, arguments.ItemIDs)
	if err != nil {
		return 0, err
	}
	notJunk := arguments.NotJunk != nil && *arguments.NotJunk

	kind := models.MailboxFolderKindJunk
	label := models.SpamTrainingLabelSpam
	if notJunk {
		kind = models.MailboxFolderKindInbox
		label = models.SpamTrainingLabelHam
	}
	tx := self.transaction(ctx)
	target, err := tx.GetFolderByKind(mailbox.ID, kind)
	if err != nil {
		return 0, err
	}
	if target == nil {
		return 0, api.ErrNotFound
	}

	// Teach first, from the messages as they are: moving an item makes a new
	// one, and there is nothing to learn from a message whose spool file has
	// been swept.
	taught := map[string]bool{}
	for _, item := range items {
		if taught[item.MailID] {
			continue
		}
		taught[item.MailID] = true
		headers, body, err := self.storage.Get(ctx, item.MailID)
		if err != nil {
			// The message is out of the spool. Moving it is still worth
			// doing; there is simply nothing left to learn from.
			log.Warningf("cannot learn from message %q, which is no longer in the spool: %s", item.MailID, err)
			continue
		}
		if err := strainer.Learn(self.database, item.MailID, label, headers, body); err != nil {
			return 0, err
		}
	}

	moving := make([]string, 0, len(items))
	for _, item := range items {
		if item.FolderID != target.ID {
			moving = append(moving, item.ID)
		}
	}
	if len(moving) > 0 {
		if _, err := tx.MoveItems(moving, target.ID); err != nil {
			return 0, err
		}
	}
	log.Noticef("%s reported %d message(s) of mailbox %q as %s", operatorName(ctx), len(items), mailbox.ID, label)
	return len(items), nil
}

type EmptyMailboxTrashArguments struct {
	MailboxID string `json:"mailboxId"`
}

func (self *graph) EmptyMailboxTrash(ctx context.Context, arguments EmptyMailboxTrashArguments) (int, error) {
	mailbox, err := self.requireMailbox(ctx, models.PermissionMailWrite, arguments.MailboxID)
	if err != nil {
		return 0, err
	}
	tx := self.transaction(ctx)
	trash, err := tx.GetFolderByKind(mailbox.ID, models.MailboxFolderKindTrash)
	if err != nil {
		return 0, err
	}
	if trash == nil {
		return 0, nil
	}
	items, err := tx.ListItems(trash.ID, &db.ItemOptions{Limit: 10000})
	if err != nil {
		return 0, err
	}
	itemIds := make([]string, 0, len(items))
	for _, item := range items {
		itemIds = append(itemIds, item.ID)
	}
	removed, err := tx.DeleteItems(itemIds)
	if err != nil {
		return 0, translateError(err)
	}
	return int(removed), nil
}

type CreateMailboxFolderArguments struct {
	MailboxID string  `json:"mailboxId"`
	Name      string  `json:"name"`
	ParentID  *string `json:"parentId"`
}

func (self *graph) CreateMailboxFolder(ctx context.Context, arguments CreateMailboxFolderArguments) (*models.MailboxFolder, error) {
	principal, err := self.requirePermission(ctx, models.PermissionMailboxManage)
	if err != nil {
		return nil, err
	}
	request := mailbox.CreateFolderRequest{MailboxID: arguments.MailboxID, Name: arguments.Name}
	if arguments.ParentID != nil {
		request.ParentID = *arguments.ParentID
	}
	created, err := mailbox.New(self.transaction(ctx)).CreateFolder(ctx, principal, request)
	return created, translateError(err)
}

type UpdateMailboxFolderArguments struct {
	FolderID string  `json:"folderId"`
	Name     *string `json:"name"`
	ParentID *string `json:"parentId"`
}

func (self *graph) UpdateMailboxFolder(ctx context.Context, arguments UpdateMailboxFolderArguments) (*models.MailboxFolder, error) {
	principal, err := self.requirePermission(ctx, models.PermissionMailboxManage)
	if err != nil {
		return nil, err
	}
	updated, err := mailbox.New(self.transaction(ctx)).UpdateFolder(ctx, principal, mailbox.UpdateFolderRequest{
		FolderID: arguments.FolderID, Name: arguments.Name, ParentID: arguments.ParentID,
	})
	return updated, translateError(err)
}

type SetMailboxFolderPinnedArguments struct {
	FolderID string `json:"folderId"`
	Pinned   bool   `json:"pinned"`
}

func (self *graph) SetMailboxFolderPinned(ctx context.Context, arguments SetMailboxFolderPinnedArguments) (*models.MailboxFolder, error) {
	principal, err := self.requirePermission(ctx, models.PermissionMailboxManage)
	if err != nil {
		return nil, err
	}
	updated, err := mailbox.New(self.transaction(ctx)).SetFolderPinned(ctx, principal, arguments.FolderID, arguments.Pinned)
	return updated, translateError(err)
}

type DeleteMailboxFolderArguments struct {
	FolderID string `json:"folderId"`
}

func (self *graph) DeleteMailboxFolder(ctx context.Context, arguments DeleteMailboxFolderArguments) error {
	principal, err := self.requirePermission(ctx, models.PermissionMailboxManage)
	if err != nil {
		return err
	}
	return translateError(mailbox.New(self.transaction(ctx)).DeleteFolder(ctx, principal, arguments.FolderID))
}

type UpdateMailboxArguments struct {
	MailboxID     string                   `json:"mailboxId"`
	Name          *string                  `json:"name"`
	SignatureHTML *string                  `json:"signatureHtml"`
	SignatureText *string                  `json:"signatureText"`
	Rules         *[]models.MailboxRule    `json:"rules"`
	AutoReply     *models.MailboxAutoReply `json:"autoReply"`

	// Whether to clear the out-of-office setting altogether
	ClearAutoReply *bool `json:"clearAutoReply"`
}

func (self *graph) UpdateMailbox(ctx context.Context, arguments UpdateMailboxArguments) (*MailboxView, error) {
	mailbox, err := self.requireMailbox(ctx, models.PermissionMailboxManage, arguments.MailboxID)
	if err != nil {
		return nil, err
	}
	principal := api.ContextPrincipal(ctx)
	updated, err := self.transaction(ctx).UpdateMailbox(mailbox.ID, func(mailbox *models.Mailbox) error {
		if arguments.Name != nil {
			mailbox.Name = strings.TrimSpace(*arguments.Name)
		}
		if arguments.SignatureHTML != nil {
			mailbox.SignatureHTML = *arguments.SignatureHTML
		}
		if arguments.SignatureText != nil {
			mailbox.SignatureText = *arguments.SignatureText
		}
		if arguments.Rules != nil {
			// A rule that forwards is the one that needs mail:send: it
			// sends as the mailbox.
			for _, rule := range *arguments.Rules {
				for _, action := range rule.Actions {
					if action.Kind == "forward" && !principal.Permissions.Has(models.PermissionMailSend) {
						return api.ErrNotFound
					}
				}
			}
			mailbox.Rules = *arguments.Rules
		}
		if arguments.AutoReply != nil {
			// A reply is a message sent as the mailbox, so it needs what
			// a forward needs.
			if arguments.AutoReply.Enabled && !principal.Permissions.Has(models.PermissionMailSend) {
				return api.ErrNotFound
			}
			mailbox.AutoReply = arguments.AutoReply
		}
		if arguments.ClearAutoReply != nil && *arguments.ClearAutoReply {
			mailbox.AutoReply = nil
		}
		return nil
	})
	if err != nil {
		return nil, translateError(err)
	}
	return self.describeMailbox(ctx, updated)
}
