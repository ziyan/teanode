package mailbox

import (
	"context"
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/models"
)

// What a message carried, and what the person did about it.
//
// The agent reads a message it thinks carries an appointment or somebody's
// details and writes what it found onto the insight as a proposal. Nothing is
// in the calendar or the address book at that point: the reader draws a card
// from the proposal with the fields filled in, and the person adds it or
// waves it away. This is where their answer is recorded, so that a card they
// have dealt with does not come back.
//
// Calendar acceptance binds the corrected fields to the original offer in one
// retained request. Contact saves still use their ordinary mutation followed by
// a status update. Dismissal only records what became of the offer.

// SetMailProposalStatusArguments name one proposal on one message.
type SetMailProposalStatusArguments struct {
	ItemID string `json:"itemId"`

	// Index is the proposal's place in the list the reader was shown.
	Index int `json:"index"`

	// Status is "accepted" or "dismissed".
	Status string `json:"status"`
}

// SetMailProposalStatus records what the person did with one proposal.
func (self *MailboxResolver) SetMailProposalStatus(ctx context.Context, arguments SetMailProposalStatusArguments) (*models.MailInsight, error) {
	items, mailbox, err := self.RequireItems(ctx, models.PermissionMailWrite, []string{arguments.ItemID})
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, api.ErrNotFound
	}
	status := strings.ToLower(strings.TrimSpace(arguments.Status))
	switch status {
	case models.MailProposalAccepted, models.MailProposalDismissed:
	default:
		return nil, fmt.Errorf("%w: a proposal is accepted or dismissed", api.ErrInvalidArguments)
	}
	tx := api.ContextTransaction(ctx)
	insight, err := tx.LockMailInsight(mailbox.ID, items[0].MailID)
	if err != nil {
		return nil, err
	}
	if insight == nil || arguments.Index < 0 || arguments.Index >= len(insight.Proposals) {
		return nil, api.ErrNotFound
	}
	insight.Proposals[arguments.Index].Status = status
	if err := tx.SetMailProposalStatus(mailbox.ID, items[0].MailID, arguments.Index, status); err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	return insight, nil
}
