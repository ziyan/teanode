package memoryjobs

import (
	"context"
	"fmt"

	"strings"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The bounds.
const (
	// rememberQuiet is how long a conversation rests before it is read.
	// Long enough that somebody thinking between messages is not filed
	// mid-thought; short enough that what they said this morning is on
	// the pages by lunch.
	rememberQuiet = 5 * time.Minute

	// rememberBatch is how many conversations one sweep queues.
	rememberBatch = 20

	// rememberEvery is how often the sweep looks.
	rememberEvery = time.Minute

	// rememberMessages is how many messages one run reads.
	rememberMessages = 60
)

// QueueRemembering queues a remember job for every conversation that has
// gone quiet with something in it nobody has filed.
//
// Queued from the sweep rather than at the end of a turn so that a burst
// of messages coalesces into one run, and so that a turn started from a
// terminal or the drawer is treated the same way.
func (self *Worker) QueueRemembering(ctx context.Context, now time.Time) {
	if now.Sub(self.lastRemember) < rememberEvery || !self.jobs.HasRegistry() {
		return
	}
	configuration := self.configuration()
	if !self.jobs.FeatureAllowed(configuration, "remember") || !self.jobs.FeatureAllowed(configuration, "ask") {
		return
	}
	self.lastRemember = now

	var due []*models.AgentConversation
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		due, err = tx.ListAgentConversationsToRemember(now.Add(-rememberQuiet), rememberBatch)
		return err
	}); err != nil {
		log.Warningf("cannot list the conversations to file: %s", err)
		return
	}
	for _, conversation := range due {
		if ctx.Err() != nil {
			return
		}
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
			_, err := self.jobs.Enqueue(tx, models.AgentJobRemember, conversation.AgentID, "", conversation.ID)
			return err
		}); err != nil {
			log.Warningf("cannot queue the filing of conversation %q: %s", conversation.ID, err)
		}
	}
}

// Remember is the handler for a remember job; its subject is the
// conversation.
func (self *Worker) Remember(ctx context.Context, run *Run) error {
	configuration := self.configuration()
	if !self.jobs.FeatureAllowed(configuration, "remember") {
		return nil
	}
	if !self.calls.CanThink(configuration) {
		return errorprefix.Errorf("memoryjobs: no way to act as the person")
	}

	var conversation *models.AgentConversation
	var messages []*models.AgentMessage
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		if err := self.calls.RequireBudget(tx, configuration, run.Agent, run.Owner, time.Now()); err != nil {
			return err
		}
		found, err := tx.GetAgentConversation(run.Job.SubjectID)
		if err != nil || found == nil {
			return err
		}
		if found.AgentID != run.Agent.ID {
			return nil
		}
		conversation = found
		messages, err = tx.ListAgentMessages(found.ID, nil)
		return err
	}); err != nil {
		return err
	}
	if conversation == nil {
		return nil // gone since it was queued
	}

	// Everything after the mark, which is where the last run stopped.
	unread := messages
	if conversation.RememberedThrough != "" {
		for index, message := range messages {
			if message.ID == conversation.RememberedThrough {
				unread = messages[index+1:]
				break
			}
		}
	}
	// A turn is judged by the whole conversation, not by the part after the
	// mark: the mark can fall between the private call and the answer that
	// quotes it, or a message steered into the turn can end a batch.
	unread = self.calls.WorthReading(messages, unread)
	if len(unread) == 0 {
		// Nothing to file, but the mark still moves: otherwise a
		// conversation of nothing but tool chatter comes round every
		// minute for ever.
		return self.markRemembered(ctx, conversation, messages)
	}
	// The oldest sixty, not the newest sixty. Cutting from the end and
	// then moving the mark to the last message of the whole list said
	// that everything in between had been filed, and nothing ever came
	// back for it: a conversation with two hundred unread messages had
	// its first hundred and forty marked read without being read. A
	// backlog is worked through oldest first, sixty at a time, over as
	// many runs as it takes.
	//
	// And no more than a call holds: messages are shown whole now, so a
	// run stops where they would pass digestBatchRunes, and the rest wait
	// for the next run as the rest of sixty do.
	backlog := 0
	if len(unread) > rememberMessages {
		backlog = len(unread) - rememberMessages
		unread = unread[:rememberMessages]
	}
	shownRunes := 0
	for index, message := range unread {
		shownRunes += utf8.RuneCountInString(self.calls.ShownText(message))
		if index > 0 && shownRunes > self.calls.BatchRunes {
			backlog += len(unread) - index
			unread = unread[:index]
			break
		}
	}

	// The same window again, with the commands run in it, for what the work
	// taught. Read before the filing, because the mark the filing moves is
	// the lessons' mark too: a window past it is never read again. When a
	// part of a long window was not answered, the filing stops where the
	// lessons stopped, and the rest of the window waits for the next run
	// as a backlog does.
	unread, read, backlog, err := self.readLessonsOf(ctx, run, conversation, messages, unread, backlog)
	if err != nil {
		return err
	}
	said, transcript, err := run.Ask(ctx, conversation, unread)
	if err != nil {
		return err
	}
	if !said.IsValid {
		if err := self.anUnreadableAnswer(ctx, run, conversation, transcript, read, len(unread), said.Problem); err != nil {
			return err
		}
		return self.deferTheBacklog(backlog)
	}
	answer := &said.Value
	theirWords := make(map[string]bool, len(unread))
	// What the run put in front of the model, which is the only thing a
	// fact from it may cite and the only words it may quote.
	shown := make(map[string]string, len(unread))
	for _, message := range unread {
		if message.Role == string(llm.RoleUser) {
			theirWords[message.ID] = true
		}
		shown[message.ID] = self.calls.ShownText(message)
	}
	// The mark moves in the same transaction as the writes it is a
	// promise about. It says that everything behind it has been filed,
	// and it was moved separately and unconditionally: a fact whose write
	// failed was logged and stepped over, the run reported success, and
	// the mark went past the whole window. Those messages were never read
	// again. A window now lands whole or not at all, and a run that
	// cannot write leaves the mark where it was for the next one -- the
	// job is queued again, and the deferral below drains what is left.
	//
	// The loop wrote the transcript as it went; what is left is to say
	// what the run turned out to be.
	filed, err := self.File(ctx, run, answer, theirWords, models.EvidenceConversation, shown, self.calls.SharedWords(messages),
		func(tx db.Transaction, filed Filing) error {
			note := "Filed nothing from this conversation"
			if filed.Filed > 0 {
				things := "things"
				if filed.Filed == 1 {
					things = "thing"
				}
				note = fmt.Sprintf("Filed %d %s from %s", filed.Filed, things, self.calls.ChatName(conversation))
			}
			// How much of what it filed could not be shown to have been
			// said. On the row rather than in a log line, because the
			// person reading the runs is the one who would want to know.
			if checked := filed.Describe(); checked != "" {
				note += ", " + checked
			}
			if transcript != nil {
				if _, err := tx.UpdateAgentConversation(transcript.ID, func(found *models.AgentConversation) error {
					found.Title = note
					return nil
				}); err != nil {
					return err
				}
			}
			return tx.MarkAgentConversationRemembered(conversation.ID, read.ID, time.Now())
		})
	if err != nil {
		return err
	}
	if filed.Filed > 0 {
		log.Debugf("filed %d fact(s) from conversation %s", filed.Filed, conversation.ID)
	}
	return self.deferTheBacklog(backlog)
}

// readLessonsOf reads the lessons of the window the filing is about to
// cover, and gives back the messages to file, the last of them and the
// backlog, cut back to what the lessons read when a part was not answered.
// When not even the first part was answered nothing is filed: the run
// fails and is tried again with the mark where it was, as it does when the
// filing's own call fails. Lessons a retry reads again are the same in
// meaning as those filed and are not filed twice.
func (self *Worker) readLessonsOf(ctx context.Context, run *Run, conversation *models.AgentConversation, messages, unread []*models.AgentMessage, backlog int) ([]*models.AgentMessage, *models.AgentMessage, int, error) {
	read := unread[len(unread)-1]
	window := self.calls.LessonWindow(messages, conversation.RememberedThrough, read)
	filedCount, readCount, err := run.ReadLessons(ctx, conversation, window)
	if filedCount > 0 {
		log.Debugf("filed %d lesson(s) from conversation %s", filedCount, conversation.ID)
	}
	if err == nil {
		return unread, read, backlog, nil
	}
	isRead := make(map[string]bool, readCount)
	for _, message := range window[:readCount] {
		isRead[message.ID] = true
	}
	keptCount := 0
	for keptCount < len(unread) && isRead[unread[keptCount].ID] {
		keptCount++
	}
	if keptCount > 0 {
		log.Warningf("cannot read the rest of the lessons from conversation %s, filing %d of %d messages and leaving the rest for the next run: %s",
			conversation.ID, keptCount, len(unread), err)
		return unread[:keptCount], unread[keptCount-1], backlog + len(unread) - keptCount, nil
	}
	return nil, nil, 0, errorprefix.Errorf("memoryjobs: reading the lessons: %w", err)
}

// deferTheBacklog puts the job straight back into the queue when there is
// more of the conversation to read, rather than waiting for the sweep to
// offer it again, which it does once a minute.
//
// A deferral and not another Enqueue: one job per agent, kind and subject
// is open at a time, and this job is the open one, so an Enqueue from
// inside it hands back the row it is already running and queues nothing
// at all.
func (self *Worker) deferTheBacklog(backlog int) error {
	if backlog <= 0 {
		return nil
	}
	return self.jobs.Defer(time.Now(), fmt.Sprintf("%d more message(s) of this conversation are unread", backlog))
}

// unreadableRememberAnswer begins the error a filing run fails with when
// its answer could not be read, which is how the next try knows it is
// the second.
const unreadableRememberAnswer = "the filing run's answer could not be read"

// anUnreadableAnswer is what a filing run does when the model's answer
// could not be read. The first time, the job fails and is tried again,
// and the mark stays where it was. The second time in a row the window is
// let go, because a window that blocks blocks the whole conversation --
// but said: the run's title names how many messages were skipped and
// why, where the person reading the runs will see it.
func (self *Worker) anUnreadableAnswer(ctx context.Context, run *Run, conversation, transcript *models.AgentConversation, read *models.AgentMessage, messageCount int, problem string) error {
	if !strings.HasPrefix(run.Job.Error, unreadableRememberAnswer) {
		run.Retitle(ctx, transcript, fmt.Sprintf("Filing %s: the answer could not be read, to be tried again", self.calls.ChatName(conversation)))
		return errorprefix.Errorf("memoryjobs: %s: %s", unreadableRememberAnswer, problem)
	}
	log.Warningf("skipping %d messages of conversation %s: the answer could not be read twice: %s", messageCount, conversation.ID, problem)
	run.Retitle(ctx, transcript, fmt.Sprintf("Skipped %d messages of %s: the answer could not be read twice (%s)",
		messageCount, self.calls.ChatName(conversation), self.calls.CutRunes(problem, 160)))
	return self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		return tx.MarkAgentConversationRemembered(conversation.ID, read.ID, time.Now())
	})
}

// markRemembered moves the mark without filing anything.
func (self *Worker) markRemembered(ctx context.Context, conversation *models.AgentConversation, messages []*models.AgentMessage) error {
	if len(messages) == 0 {
		return nil
	}
	last := messages[len(messages)-1]
	return self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		return tx.MarkAgentConversationRemembered(conversation.ID, last.ID, time.Now())
	})
}
