package apigraph

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/ziyan/teanode/internal/api"
	mailapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/mail"
	mailboxapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/mailbox"
	"github.com/ziyan/teanode/internal/mailbox"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/ceremony"
	"github.com/ziyan/teanode/internal/util/secretbox"
)

func (self *graph) initializeMailbox() {
	self.MailboxResolver = &mailboxapi.MailboxResolver{
		Database: self.database, Config: self.config, Storage: self.storage, Mailer: self.mailer, Locator: self.locator, Ceremonies: self.ceremonies,
		RequireMailbox: self.requireMailbox, RequireItems: self.requireItems, RequireService: self.requireService, RequireAgentPerson: self.requireAgentPerson,
		WriteUploadError: writeUploadError, TakeSetupProfile: self.takeSetupProfile, SetupProfileBox: self.setupProfileBox, SetupProfileOrigin: self.setupProfileOrigin, IsServiceEnabled: self.isServiceEnabled,
		ImpersonatorOf: self.impersonatorOf, ResolvePrincipal: self.resolvePrincipal, AuditPrincipal: self.auditPrincipal,
		OperatorName: operatorName, RefuseImpersonation: refuseImpersonation, ParseAddresses: parseAddresses,
		MailColumns: mailapi.MailColumns, RenderDraftContent: func(mailId string, headers []string, body []byte) (*mailboxapi.DraftContent, error) {
			content, err := mailapi.RenderContent(mailId, headers, body)
			if err != nil {
				return nil, err
			}
			return &mailboxapi.DraftContent{HTML: content.HTML, Text: content.Text, Attachments: content.Attachments}, nil
		},
		ErrTooLarge: errTooLarge, MultipartOverhead: multipartOverhead, ReadUploads: readUploads, WriteJSON: writeJson,
	}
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

// calendarProposal checks the exact offer the person saw before changing it.
func (self *graph) calendarProposal(ctx context.Context, arguments SaveCalendarEventArguments) (*models.MailInsight, error) {
	if arguments.ProposalIndex == nil || arguments.ExpectedProposal == "" {
		return nil, api.ErrInvalidArguments
	}
	items, mailbox, err := self.requireItems(ctx, models.PermissionMailWrite, []string{arguments.ProposalItemID})
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, api.ErrNotFound
	}
	insight, err := self.transaction(ctx).LockMailInsight(mailbox.ID, items[0].MailID)
	if err != nil {
		return nil, err
	}
	index := *arguments.ProposalIndex
	if insight == nil || index < 0 || index >= len(insight.Proposals) {
		return nil, api.ErrNotFound
	}
	proposal := insight.Proposals[index]
	if proposal.Kind != "event" || proposal.Status != "" {
		return nil, fmt.Errorf("%w: this proposal is no longer available", api.ErrInvalidArguments)
	}
	var expected models.MailProposal
	if err := json.Unmarshal([]byte(arguments.ExpectedProposal), &expected); err != nil {
		return nil, api.ErrInvalidArguments
	}
	original, err := json.Marshal(proposal)
	if err != nil {
		return nil, err
	}
	supplied, err := json.Marshal(expected)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(original, supplied) {
		return nil, fmt.Errorf("%w: this proposal changed; refresh it before accepting", api.ErrInvalidArguments)
	}
	return insight, nil
}

// setupProfileLabel binds the key a parked profile is sealed with to this
// one use of the server secret.
const setupProfileLabel = "teanode mailbox: setup profiles waiting to download"

// setupProfileBox seals and opens parked profiles.
func (self *graph) setupProfileBox() (*secretbox.Box, error) {
	return secretbox.New(self.settings.Secret, setupProfileLabel)
}

// setupProfileOrigin is the scheme and host the download link starts with:
// one the device can open.
//
// The name the dashboard was opened at, when it is not this machine's own:
// it reached this server, over https, and carries its port. Otherwise the
// server's configured name, as in every other link a person opens from
// outside. The command line on the server talks to 127.0.0.1, which the
// phone cannot open, so without a configured name the link is refused before
// an app password is spent on it, unless the caller downloads the file
// itself and never shows the link.
func (self *graph) setupProfileOrigin(request *http.Request, isDownloadOnly bool) (string, error) {
	if !api.IsLoopbackHost(hostOnly(request.Host)) {
		return self.originOf(request), nil
	}
	if base := self.config.Current().DashboardBase(); base != "" {
		return base, nil
	}
	if isDownloadOnly {
		return self.originOf(request), nil
	}
	return "", fmt.Errorf("%w: this server has no name a device can reach it at, so the link would point at this machine itself; set server.name, or save the profile to a file (teanode mailbox profile --output) and move it to the device", api.ErrInvalidArguments)
}

type ApplyMailboxRulesArguments = mailboxapi.ApplyMailboxRulesArguments
type CreateMailboxFolderArguments = mailboxapi.CreateMailboxFolderArguments
type CreateMailboxSetupProfileArguments = mailboxapi.CreateMailboxSetupProfileArguments
type CreatedSetupProfile = mailboxapi.CreatedSetupProfile
type DeleteMailboxAppPasswordArguments = mailboxapi.DeleteMailboxAppPasswordArguments
type DeleteMailboxFolderArguments = mailboxapi.DeleteMailboxFolderArguments
type DeleteMailboxItemsArguments = mailboxapi.DeleteMailboxItemsArguments
type DraftUploadResult = mailboxapi.DraftUploadResult
type EmptyMailboxTrashArguments = mailboxapi.EmptyMailboxTrashArguments
type FindMailboxDraftArguments = mailboxapi.FindMailboxDraftArguments
type GetMailboxDraftArguments = mailboxapi.GetMailboxDraftArguments
type GetMailboxDraftSubmissionArguments = mailboxapi.GetMailboxDraftSubmissionArguments
type GetMailboxItemArguments = mailboxapi.GetMailboxItemArguments
type GetMailboxSubmissionArguments = mailboxapi.GetMailboxSubmissionArguments
type GetMailboxSubscriptionArguments = mailboxapi.GetMailboxSubscriptionArguments
type GetMailboxThreadArguments = mailboxapi.GetMailboxThreadArguments
type ListMailboxAppPasswordsArguments = mailboxapi.ListMailboxAppPasswordsArguments
type ListMailboxItemsArguments = mailboxapi.ListMailboxItemsArguments
type ListMailboxSubscriptionsArguments = mailboxapi.ListMailboxSubscriptionsArguments
type ListMailboxThreadsArguments = mailboxapi.ListMailboxThreadsArguments
type MailProgramQuery = mailboxapi.MailProgramQuery
type MailboxAppPasswordMutation = mailboxapi.MailboxAppPasswordMutation
type MailboxAppPasswordQuery = mailboxapi.MailboxAppPasswordQuery
type MailboxComposeMutation = mailboxapi.MailboxComposeMutation
type MailboxComposeQuery = mailboxapi.MailboxComposeQuery
type MailboxDirectoryQuery = mailboxapi.MailboxDirectoryQuery
type MailboxDraft = mailboxapi.MailboxDraft
type MailboxItemPage = mailboxapi.MailboxItemPage
type MailboxMessageParameters = mailboxapi.MailboxMessageParameters
type MailboxMutation = mailboxapi.MailboxMutation
type MailboxQuery = mailboxapi.MailboxQuery
type MailboxRuleApplication = mailboxapi.MailboxRuleApplication
type MailboxRuleTest = mailboxapi.MailboxRuleTest
type MailboxRulesQuery = mailboxapi.MailboxRulesQuery
type MailboxSetupProfileMutation = mailboxapi.MailboxSetupProfileMutation
type MailboxSubmission = mailboxapi.MailboxSubmission
type MailboxSubscriptionPage = mailboxapi.MailboxSubscriptionPage
type MailboxSummary = mailboxapi.MailboxSummary
type MailboxThreadItem = mailboxapi.MailboxThreadItem
type MailboxThreadPage = mailboxapi.MailboxThreadPage
type MailboxThreadView = mailboxapi.MailboxThreadView
type MailboxView = mailboxapi.MailboxView
type MoveMailboxItemsArguments = mailboxapi.MoveMailboxItemsArguments
type MuteMailboxSubscriptionArguments = mailboxapi.MuteMailboxSubscriptionArguments
type ReadMailboxSubscriptionArguments = mailboxapi.ReadMailboxSubscriptionArguments
type ReportMailboxJunkArguments = mailboxapi.ReportMailboxJunkArguments
type SaveMailboxDraftArguments = mailboxapi.SaveMailboxDraftArguments
type SendMailboxMessageArguments = mailboxapi.SendMailboxMessageArguments
type SendMailboxMessageReturnValue = mailboxapi.SendMailboxMessageReturnValue
type SetMailProposalStatusArguments = mailboxapi.SetMailProposalStatusArguments
type SetMailboxFolderPinnedArguments = mailboxapi.SetMailboxFolderPinnedArguments
type SetMailboxItemFlagsArguments = mailboxapi.SetMailboxItemFlagsArguments
type ShowMailboxItemImagesArguments = mailboxapi.ShowMailboxItemImagesArguments
type ShowMailboxSubscriptionImagesArguments = mailboxapi.ShowMailboxSubscriptionImagesArguments
type SortMailboxItemsArguments = mailboxapi.SortMailboxItemsArguments
type TestMailboxRulesArguments = mailboxapi.TestMailboxRulesArguments
type ThreadSummaryView = mailboxapi.ThreadSummaryView
type UnsubscribeMailboxSubscriptionArguments = mailboxapi.UnsubscribeMailboxSubscriptionArguments
type UpdateMailboxArguments = mailboxapi.UpdateMailboxArguments
type UpdateMailboxFolderArguments = mailboxapi.UpdateMailboxFolderArguments

// takeSetupProfile reclaims a parked profile and opens it: nil when there is
// no profile under the token, because it was never made, was downloaded
// already, its time is up, or what is there is not a profile.
func (self *graph) takeSetupProfile(ctx context.Context, token string) ([]byte, error) {
	found, err := self.ceremonies.Take(ctx, token)
	if errors.Is(err, ceremony.ErrNoCeremonyInProgress) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if found.Kind != ceremony.KindSetupProfile || found.SealedSetupProfile == "" {
		return nil, nil
	}
	box, err := self.setupProfileBox()
	if err != nil {
		return nil, err
	}
	data, err := box.Open(found.SealedSetupProfile)
	if errors.Is(err, secretbox.ErrCipher) {
		// Sealed under a server secret that has since changed.
		return nil, nil
	}
	return data, err
}
