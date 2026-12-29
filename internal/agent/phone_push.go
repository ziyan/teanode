package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// Notifications on the person's phones, through the TeaNode app.
//
// Three things reach a phone, each only of the kinds the phone wants:
//
//   - The agent saying something on its own in the main conversation: an
//     alert, a coding session's question, a goal that needs the person, the
//     agent starting a conversation. These are read back from the
//     conversation with a cursor per phone, like a chat app's relay, so one
//     is never lost to a restart or sent twice by two instances.
//   - A card waiting for the person, approval or question, raised while
//     nobody is looking at the dashboard or the app.
//   - An answer to something asked from the app, finished after the person
//     left it.
//
// Each is encrypted for the phone (internal/push) and sent through the relay.

const (
	// phonePushEvery is how often the agent's own turns are looked for.
	phonePushEvery = 10 * time.Second

	// phonePushSettle leaves a turn alone until it has finished writing.
	phonePushSettle = 3 * time.Second

	// phonePushAtOnce bounds what one look sends to one phone; the rest
	// waits for the next look.
	phonePushAtOnce = 10

	// phonePushTimeout bounds one notification's trip through the relay.
	phonePushTimeout = 30 * time.Second
)

// The fixed words of the agent's notifications, in each language a phone is
// told in (push.Phrase).
var (
	// phrasePrivateAnswer is what a notification says in place of an answer
	// that may quote something private.
	phrasePrivateAnswer = push.Phrase{English: "Your answer is ready", Chinese: "你的回答已准备好", Japanese: "回答の準備ができました"}

	phraseWaitingForYou = push.Phrase{English: "Waiting for you", Chinese: "等你回复", Japanese: "あなたの返事を待っています"}
	phraseAgentNeedsYou = push.Phrase{English: "Your agent needs you", Chinese: "你的助手需要你", Japanese: "エージェントがあなたを必要としています"}
	phraseApprove       = push.Phrase{English: "Approve?", Chinese: "批准吗？", Japanese: "承認しますか？"}
	phraseWantsToUse    = push.Phrase{English: "Wants to use %s.", Chinese: "想要使用 %s。", Japanese: "%s を使おうとしています。"}
)

// privateAnswerWording puts phrasePrivateAnswer in the body, in the reader's
// language. The body is set to its English beforehand as well, so the
// answer is never what is left there.
func privateAnswerWording(content *push.Content, language string) {
	content.Body = phrasePrivateAnswer.In(language)
}

// Phones is what sends this agent's notifications, which is the chat hub's as
// well on a running server.
func (self *Agent) Phones() *PhoneNotifier {
	return self.phones
}

// phoneSender is how this server sends to phones now, or nil while
// notifications are off.
func (self *Agent) phoneSender() (push.Sender, error) {
	return self.phones.Sender()
}

// NotifyPhone sends one notification to one phone and records how it went.
func (self *Agent) NotifyPhone(ctx context.Context, phone *models.AgentPhone, content *push.Content) error {
	return self.phones.NotifyPhone(ctx, phone, content)
}

// notifyPhones sends a notification to each of the person's phones that
// wants its kind, in the background: nothing that raises one waits on Apple.
func (self *Agent) notifyPhones(agentId, notificationKind string, content *push.Content) {
	self.phones.NotifyPhones(agentId, notificationKind, content)
}

// startPhonePushes starts the loop that sends the agent's own turns.
func (self *Agent) startPhonePushes() {
	self.waitGroup.Add(1)
	go func() {
		defer deferutil.Recover()
		defer self.waitGroup.Done()
		ticker := time.NewTicker(phonePushEvery)
		defer ticker.Stop()
		for {
			select {
			case <-self.ctx.Done():
				return
			case <-ticker.C:
				func() {
					defer deferutil.Recover()
					self.pushOwnTurns(self.ctx, time.Now())
				}()
			}
		}
	}()
}

// pushOwnTurns sends each phone what the agent said on its own in the main
// conversation since the phone was last sent anything.
func (self *Agent) pushOwnTurns(ctx context.Context, now time.Time) {
	if sender, err := self.phoneSender(); err != nil || sender == nil {
		return
	}
	var phones []*models.AgentPhone
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		phones, err = tx.ListNotifiableAgentPhones()
		return err
	}); err != nil {
		log.Warningf("cannot list the phones to notify: %s", err)
		return
	}
	for _, phone := range phones {
		if !phone.Wants(models.NotificationMessage) {
			continue
		}
		answers, privateAnswers, agentName, err := self.claimOwnTurns(ctx, phone, now)
		if err != nil {
			log.Warningf("cannot read what to send phone %s: %s", phone.ID, err)
			continue
		}
		for _, answer := range answers {
			// A notification is read on a lock screen. A turn that called a
			// private tool (a schedule the person wrote that reads a note)
			// may quote it, so the phone is told only that there is an answer.
			content := &push.Content{
				NotificationKind: models.NotificationMessage,
				ConversationID:   answer.ConversationID,
				Title:            agentName,
				Body:             PhoneBody(answer.Content),
				ThreadID:         answer.ConversationID,
				Buttons:          []push.Button{{Label: "Reply", ButtonAction: "reply"}, {Label: "Open", ButtonAction: "open"}},
			}
			if privateAnswers[answer.ID] {
				content.Body = phrasePrivateAnswer.English
				content.Wording = privateAnswerWording
			}
			if err := self.NotifyPhone(ctx, phone, content); err != nil {
				log.Noticef("an answer did not reach phone %s: %s", phone.ID, err)
				if errors.Is(err, push.ErrGone) {
					break
				}
			}
		}
	}
}

// claimOwnTurns moves the phone's cursor past the agent's own turns written
// since it was last moved, and returns them; nothing when another instance
// moved it first.
//
// The cursor moves before anything is sent, so a turn reaches a phone at most
// once: a send that fails is not tried again, which for a notification is
// the better failure than a second copy. Turns are read only once they are
// phonePushSettle old, so one still being written is not stepped past.
//
// The second result holds the ids of the answers that belong to a private turn
// (see tools.PrivateTurns), judged over the whole conversation since the turn
// that made an answer begins before it.
func (self *Agent) claimOwnTurns(ctx context.Context, phone *models.AgentPhone, now time.Time) ([]*models.AgentMessage, map[string]bool, string, error) {
	var answers []*models.AgentMessage
	privateAnswers := map[string]bool{}
	agentName := "TeaNode"
	err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		person, err := tx.GetAgent(phone.AgentID)
		if err != nil || person == nil || !person.Active() {
			return err
		}
		if strings.TrimSpace(person.Name) != "" {
			agentName = person.Name
		}
		mains, err := tx.ListAgentConversations(phone.AgentID, []models.AgentConversationKind{models.AgentConversationMain}, &db.Options{Limit: 1})
		if err != nil || len(mains) == 0 {
			return err
		}
		before := now.Add(-phonePushSettle)
		found, err := tx.ListAgentOwnTurnAnswers(mains[0].ID, phone.PushedThrough, before, phonePushAtOnce)
		if err != nil {
			return err
		}
		through := ""
		if len(found) == phonePushAtOnce {
			through = found[len(found)-1].ID
		} else if through, err = tx.LastAgentMessageID(mains[0].ID, before); err != nil {
			return err
		}
		if through <= phone.PushedThrough {
			return nil
		}
		isAdvanced, err := tx.AdvanceAgentPhonePush(phone.ID, phone.PushedThrough, through)
		if err != nil || !isAdvanced {
			return err
		}
		if len(found) > 0 {
			stored, err := tx.ListAgentMessages(mains[0].ID, nil)
			if err != nil {
				return err
			}
			isPrivate := tools.PrivateTurns(stored)
			for index, message := range stored {
				if isPrivate[index] {
					privateAnswers[message.ID] = true
				}
			}
		}
		answers = found
		return nil
	})
	return answers, privateAnswers, agentName, err
}

// notifyInteraction tells the person's phones about a card raised while
// nobody is looking at the dashboard or the app.
func (self *AskRun) notifyInteraction(interaction *models.AgentInteraction) {
	if interaction == nil || self.settings.Agent == nil {
		return
	}
	if self.isWatched(time.Now()) {
		return
	}
	content := &push.Content{
		ConversationID: interaction.ConversationID,
		RunID:          interaction.RunID,
		CallID:         interaction.CallID,
		Body:           PhoneBody(interaction.InteractionText),
		ThreadID:       interaction.ConversationID,
	}
	title := phraseWaitingForYou
	if interaction.InteractionKind == models.InteractionTakeOver {
		title = phraseAgentNeedsYou
	}
	content.Title = title.English
	content.Wording = func(content *push.Content, language string) {
		content.Title = title.In(language)
	}
	notificationKind := models.NotificationQuestion
	if interaction.InteractionKind == models.InteractionApproval {
		notificationKind = models.NotificationApproval
		// Only the tool's name: an approval card's line can carry what the
		// call was given, a command or a token among it, and a notification
		// is read on a lock screen. The card in the app shows the rest. The
		// English is set as well as the wording, so the line is never what is
		// left in the body.
		toolName := interaction.ToolName
		content.Title = phraseApprove.English
		content.Body = phraseWantsToUse.In(push.LanguageEnglish, toolName)
		content.Wording = func(content *push.Content, language string) {
			content.Title = phraseApprove.In(language)
			content.Body = phraseWantsToUse.In(language, toolName)
		}
		content.Buttons = []push.Button{{Label: "Approve", ButtonAction: "approve"}, {Label: "Deny", ButtonAction: "deny"}}
	} else {
		for index, choice := range interaction.InteractionChoices {
			if index == 3 {
				break
			}
			content.Buttons = append(content.Buttons, push.Button{Label: models.PlainText(choice), ButtonAction: fmt.Sprintf("answer:%d", index+1)})
		}
		content.Buttons = append(content.Buttons, push.Button{Label: "Reply", ButtonAction: "reply"})
	}
	content.NotificationKind = notificationKind
	self.agent.notifyPhones(self.settings.Agent.ID, notificationKind, content)
}

// notifyAnswer tells the person's phones that an answer is ready, when
// nobody is looking at a dashboard or the app; see isAnswerForPhone for
// which answers.
func (self *AskRun) notifyAnswer(answer string) {
	if self.settings.Agent == nil || strings.TrimSpace(answer) == "" || !self.isAnswerForPhone() {
		return
	}
	if self.isWatched(time.Now()) {
		return
	}
	agentName := self.settings.Agent.Name
	if strings.TrimSpace(agentName) == "" {
		agentName = "TeaNode"
	}
	// A notification is read on a lock screen. The answer of a turn that
	// called a private tool may quote a note or a password, so the phone is
	// told only that there is one.
	content := &push.Content{
		NotificationKind: models.NotificationAnswer,
		ConversationID:   self.settings.Conversation.ID,
		RunID:            self.ID,
		Title:            agentName,
		Body:             PhoneBody(answer),
		ThreadID:         self.settings.Conversation.ID,
		Buttons:          []push.Button{{Label: "Reply", ButtonAction: "reply"}, {Label: "Open", ButtonAction: "open"}},
	}
	if self.hasCalledPrivateTool() {
		content.Body = phrasePrivateAnswer.English
		content.Wording = privateAnswerWording
	}
	self.agent.notifyPhones(self.settings.Agent.ID, models.NotificationAnswer, content)
}

func (self *AskRun) hasCalledPrivateTool() bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.hasMadePrivateCall
}

// isWatched says whether the person is looking at a dashboard or the app
// now, taking a turn they wrote themselves as their latest input.
func (self *AskRun) isWatched(now time.Time) bool {
	lastWroteAt := time.Time{}
	if !self.settings.isUnattended && !self.settings.Headless && self.settings.subagentDepth == 0 && !models.IsOwnTurn(self.settings.Message) {
		lastWroteAt = self.lastWroteTime()
	}
	return self.agent.isWatching(self.settings.Agent.UserID, lastWroteAt, now)
}

func (self *AskRun) lastWroteTime() time.Time {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.lastWroteAt
}

// isAnswerForPhone says whether the turn's answer is one a phone is told
// about: one to something asked from the app, in any conversation, and one
// in the main conversation to something asked on the dashboard, where the
// answer otherwise waits unread. The command line and the API wait for the
// answer and show it, the agent's own turns in the main conversation reach
// the phone through pushOwnTurns, an answer on a call is heard, and one
// asked from a linked chat or by mail is sent there.
func (self *AskRun) isAnswerForPhone() bool {
	if self.settings.isUnattended || self.settings.subagentDepth > 0 {
		return false
	}
	if isAppSurface(self.settings.Surface) {
		return true
	}
	if self.settings.Conversation == nil || self.settings.Conversation.Kind != models.AgentConversationMain {
		return false
	}
	if models.IsOwnTurn(self.settings.Message) {
		return false
	}
	switch self.settings.Surface {
	case "drawer", "extension", "page":
		return true
	}
	return false
}
