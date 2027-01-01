package calendar

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/calendar"
	calendarcommands "github.com/ziyan/teanode/internal/calendar/commands"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/mailer"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/util/mailparse"
)

// Invitations that arrived as mail: what the reader shows on a message that
// carried one, and the three buttons.

// CalendarInvitationQuery reads them.
type CalendarInvitationQuery interface {
	// The invitation a message carried, or nothing. Needs mail:read.
	GetMailInvitation(ctx context.Context, arguments MailInvitationArguments) (*MailInvitationView, error)
}

// CalendarInvitationMutation answers them.
type CalendarInvitationMutation interface {
	// Say whether you are coming: ACCEPTED, DECLINED or TENTATIVE. Your
	// own copy is marked, and the answer is sent to whoever asked you.
	// Needs mail:read and calendar:use.
	AnswerMailInvitation(ctx context.Context, arguments AnswerMailInvitationArguments) (*MailInvitationView, error)
}

// MailInvitationView is what the reader draws above a message that carried an
// invitation.
type MailInvitationView struct {
	ID     string `json:"id"`
	Status string `json:"status"`

	// Method is REQUEST, REPLY or CANCEL. A reader shows a card for a
	// request and a line for the other two.
	Method string `json:"method"`
	UID    string `json:"uid,omitempty"`

	// Because says why nothing was done, when nothing was.
	Because string `json:"because,omitempty"`

	Summary   string `json:"summary,omitempty"`
	Location  string `json:"location,omitempty"`
	StartsAt  string `json:"startsAt,omitempty"`
	EndsAt    string `json:"endsAt,omitempty"`
	AllDay    bool   `json:"allDay"`
	Cancelled bool   `json:"cancelled"`

	Organizer string              `json:"organizer,omitempty"`
	Attendees []*CalendarAttendee `json:"attendees"`

	// Participation is what this person has said about coming, so the
	// reader can show which of the three buttons is the current answer.
	Participation string `json:"participation,omitempty"`

	// CalendarID and EventID name the copy in their calendar, so the
	// reader can link to it.
	CalendarID string `json:"calendarId,omitempty"`
	EventID    string `json:"eventId,omitempty"`
}

type MailInvitationArguments struct {
	ItemID string `json:"itemId"`
}

type AnswerMailInvitationArguments struct {
	RequestID string `json:"requestId" graphapi:"nullable"`
	ItemID    string `json:"itemId"`

	// Answer is ACCEPTED, DECLINED or TENTATIVE.
	Answer string `json:"answer"`
}

func (self *CalendarResolver) GetMailInvitation(ctx context.Context, arguments MailInvitationArguments) (*MailInvitationView, error) {
	invitation, _, err := self.invitationFor(ctx, arguments.ItemID)
	if err != nil {
		return nil, err
	}
	if invitation == nil {
		return nil, nil
	}
	return self.invitationView(ctx, invitation)
}

// invitationFor is the row a message has, if it has one, refused unless the
// caller may read that mailbox.
func (self *CalendarResolver) invitationFor(ctx context.Context, itemId string) (*models.CalendarInvitation, *models.Mailbox, error) {
	items, mailbox, err := self.RequireItems(ctx, models.PermissionMailRead, []string{strings.TrimSpace(itemId)})
	if err != nil {
		return nil, nil, err
	}
	invitation, err := api.ContextTransaction(ctx).GetCalendarInvitationForItem(mailbox.ID, items[0].ID)
	if err != nil {
		return nil, nil, err
	}
	// A message that carried nothing has a row saying so, and a message
	// still waiting to be read has one too. Neither is an invitation, and
	// a reader asking about an ordinary message should be told nothing
	// rather than shown an empty card.
	if invitation == nil || invitation.UID == "" {
		return nil, mailbox, nil
	}
	return invitation, mailbox, nil
}

func (self *CalendarResolver) invitationView(ctx context.Context, invitation *models.CalendarInvitation) (*MailInvitationView, error) {
	view := &MailInvitationView{
		ID: invitation.ID, Status: string(invitation.Status), Method: invitation.Method,
		UID: invitation.UID, Because: invitation.Error, Organizer: invitation.Organizer,
		CalendarID: invitation.CalendarID, EventID: invitation.ObjectID,
		Attendees: []*CalendarAttendee{},
	}
	if invitation.CalendarID == "" || invitation.ObjectID == "" {
		return view, nil
	}
	object, err := api.ContextTransaction(ctx).GetCalendarObject(invitation.CalendarID, invitation.ObjectID)
	if err != nil {
		return nil, err
	}
	if object == nil {
		// The copy is gone -- somebody deleted it from their calendar.
		// The card still says what arrived, because the message is still
		// in the mailbox and it is still about something.
		return view, nil
	}
	view.Summary = object.Summary
	view.Location = object.Location
	view.StartsAt = object.StartsAt.UTC().Format(time.RFC3339)
	view.EndsAt = object.EndsAt.UTC().Format(time.RFC3339)
	view.AllDay = object.AllDay
	view.Cancelled = object.Status == "CANCELLED"

	parsed, err := calendar.Parse([]byte(object.Data))
	if err != nil {
		return view, nil
	}
	if parsed.Organizer != "" {
		view.Organizer = parsed.Organizer
	}
	theirs, err := self.addressesOf(ctx, invitation.MailboxID)
	if err != nil {
		return nil, err
	}
	for _, attendee := range parsed.Attendees {
		view.Attendees = append(view.Attendees, &CalendarAttendee{
			Address: attendee.Address, Name: attendee.Name,
			Participation: attendee.Participation, Role: attendee.Role,
		})
		if theirs[strings.ToLower(attendee.Address)] {
			view.Participation = attendee.Participation
		}
	}
	return view, nil
}

// addressesOf is the addresses that deliver to one mailbox, lowercased, so
// that "which of these attendees is me" can be answered.
func (self *CalendarResolver) addressesOf(ctx context.Context, mailboxId string) (map[string]bool, error) {
	mailbox, err := api.ContextTransaction(ctx).GetMailbox(mailboxId)
	if err != nil {
		return nil, err
	}
	theirs := make(map[string]bool)
	if mailbox == nil {
		return theirs, nil
	}
	for _, address := range mailbox.Addresses {
		theirs[strings.ToLower(strings.TrimSpace(address.Address))] = true
	}
	return theirs, nil
}

func (self *CalendarResolver) AnswerMailInvitation(ctx context.Context, arguments AnswerMailInvitationArguments) (*MailInvitationView, error) {
	principal, err := self.RequireCalendarPerson(ctx)
	if err != nil {
		return nil, err
	}
	answer := strings.ToUpper(strings.TrimSpace(arguments.Answer))
	if !calendar.KnownParticipation(answer) {
		return nil, fmt.Errorf("%w: an answer is accepted, declined or tentative", api.ErrInvalidArguments)
	}
	invitation, _, err := self.invitationFor(ctx, arguments.ItemID)
	if err != nil {
		return nil, err
	}
	if invitation == nil {
		return nil, api.ErrNotFound
	}
	if invitation.Method != models.CalendarMethodRequest {
		return nil, fmt.Errorf("%w: only an invitation can be answered", api.ErrInvalidArguments)
	}
	if invitation.CalendarID == "" || invitation.ObjectID == "" {
		return nil, fmt.Errorf("%w: that invitation is not in your calendar", api.ErrInvalidArguments)
	}

	executeAnswer := func(ctx context.Context, transaction db.Transaction) (calendarcommands.RequestResult, error) {
		ctx = api.ContextWithTransaction(ctx, transaction)
		theirs, err := self.addressesOf(ctx, invitation.MailboxID)
		if err != nil {
			return calendarcommands.RequestResult{}, err
		}

		var speaking string
		_, err = calendarcommands.New(transaction).SaveEvent(ctx, principal, calendarcommands.EventRequest{CalendarID: invitation.CalendarID, ID: invitation.ObjectID}, func(ctx context.Context, transaction db.Transaction, object *models.CalendarObject) (*calendar.Parsed, error) {
			parsed, err := calendar.Parse([]byte(object.Data))
			if err != nil {
				return nil, fmt.Errorf("%w: that event cannot be read back", api.ErrInvalidArguments)
			}
			// Which of their addresses the event actually invites. An event
			// may name a person by an address that is one of several their
			// mailbox answers to, and the reply has to come from that one or
			// the organizer will not match it to anybody.
			var answering []calendar.Attendee
			for _, attendee := range parsed.Attendees {
				if !theirs[strings.ToLower(attendee.Address)] {
					continue
				}
				speaking = attendee.Address
				answering = append(answering, calendar.Attendee{
					Address: attendee.Address, Participation: answer,
				})
			}
			if len(answering) == 0 {
				return nil, fmt.Errorf("%w: that invitation does not name any of your addresses", api.ErrInvalidArguments)
			}
			updated, err := calendar.Answer([]byte(object.Data), answering)
			if err != nil {
				return nil, fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(err))
			}
			return updated, nil
		}, func(ctx context.Context, transaction db.Transaction, stored, _ *models.CalendarObject) error {
			return self.sendInvitationReply(api.ContextWithTransaction(ctx, transaction), stored, speaking, answer)
		})
		if err != nil {
			return calendarcommands.RequestResult{}, graphaccess.TranslateError(err)
		}

		return calendarcommands.RequestResult{ObjectID: invitation.ObjectID, IsMailSendRequired: true}, nil
	}
	if arguments.RequestID == "" {
		_, err = executeAnswer(ctx, api.ContextTransaction(ctx))
	} else {
		// Every RSVP requires sending permission, including a replay that sends nothing.
		if _, err := graphaccess.RequirePermission(ctx, models.PermissionMailSend); err != nil {
			return nil, err
		}
		requestContent, err := json.Marshal(arguments)
		if err != nil {
			return nil, err
		}
		_, err = calendarcommands.New(api.ContextTransaction(ctx)).ExecuteRequest(ctx, principal, calendarcommands.RequestIdentity{RequestID: arguments.RequestID, CalendarID: invitation.CalendarID, Operation: "answer", Content: requestContent}, executeAnswer)
		if err != nil {
			return nil, graphaccess.TranslateError(err)
		}
	}
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}

	return self.invitationView(ctx, invitation)
}

// sendInvitationReply tells the organizer what was said.
func (self *CalendarResolver) sendInvitationReply(ctx context.Context, object *models.CalendarObject,
	speaking, answer string) error {
	if self.Mailer == nil {
		return errorprefix.Errorf("apigraph: this server cannot send mail")
	}
	// Answering an invitation writes to the organizer, so it asks for the
	// permission to send, the way everything else that sends does.
	if _, err := graphaccess.RequirePermission(ctx, models.PermissionMailSend); err != nil {
		return err
	}
	parsed, err := calendar.Parse([]byte(object.Data))
	if err != nil {
		return errorprefix.Errorf("apigraph: that event cannot be read back")
	}
	if parsed.Organizer == "" {
		// Nobody to tell. An event somebody put in their own calendar
		// with attendees but no organizer is not an invitation anybody is
		// waiting on.
		return nil
	}
	written, err := calendar.Reply([]byte(object.Data), speaking, answer)
	if err != nil {
		return err
	}
	said := map[string]string{
		calendar.Accepted:  "Accepted",
		calendar.Declined:  "Declined",
		calendar.Tentative: "Tentatively accepted",
	}[answer]
	summary := object.Summary
	if strings.TrimSpace(summary) == "" {
		summary = "your invitation"
	}
	message := &mailer.Message{
		From:    speaking,
		To:      []string{parsed.Organizer},
		Subject: said + ": " + summary,
		Text:    said + " " + summary + ".\r\n",
		Attachments: []*mailparse.Attachment{{
			Filename: "invite.ics",
			// The method belongs in the content type: it is how a mail
			// program knows this is an answer rather than an invitation,
			// and without it some of them show the reply as a new meeting
			// and offer to accept it.
			ContentType: "text/calendar; method=REPLY; charset=utf-8",
			Content:     written,
		}},
		Headers: []string{"Auto-Submitted: auto-replied"},
	}
	envelope, err := self.calendarEnvelope(ctx, speaking)
	if err != nil {
		return err
	}
	_, err = self.Mailer.AcceptSubmission(ctx, api.ContextTransaction(ctx), envelope, message)
	return err
}
