package agent

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/security"
)

// A person writes while the model's provider is out of allowance. The
// provider says when it takes requests again, and the person chose to wait
// for that rather than have another model answer. So the turn that was
// refused writes a note saying when the answer will come, and queues an
// answer_later job for that time. The job carries the conversation on as a
// turn the agent starts for itself, the way a turn cut by a restart is
// carried on (resume.go), unless the person was answered in the meantime.

const (
	// answerLaterSurface is the surface of the turn that answers after a
	// limit, which the person's drawer, phone and chat app see as any turn
	// the agent began, through the marker.
	answerLaterSurface = "answer_later"

	// answerLaterSpread is how far past the provider's reset the job is
	// spread, so that every conversation waiting on the same reset does not
	// ask in the same second.
	answerLaterSpread = time.Minute
)

// answerLaterMessage is what the turn that answers after a limit is given.
// It begins with the restart marker so that the transcripts, the clients and
// the chat relay all know the person did not write it and send its answer on.
const answerLaterMessage = models.RestartResumeMarker + " The model was out of allowance when the person wrote, and it takes requests again. This is not the person speaking; they may not be watching.\n\n" +
	"Answer the person's last message, and any they wrote after the first that is still unanswered, using what the transcript above shows."

// limitWords says, for the person, when a limit ends. isCarriedOn says the
// message waits for it and is answered without being sent again.
func limitWords(limit *llm.LimitError, location *time.Location, now time.Time, isCarriedOn bool) string {
	moment := limit.Until.In(location)
	local := now.In(location)
	layout := "3:04 PM"
	if moment.Year() != local.Year() || moment.YearDay() != local.YearDay() {
		layout = "Mon, Jan 2 at 3:04 PM"
	}
	at := moment.Format(layout)
	switch {
	case limit.IsOutOfCredit && isCarriedOn:
		return fmt.Sprintf("The model's account is out of credit. I will try again at %s.", at)
	case limit.IsOutOfCredit:
		return fmt.Sprintf("The model's account is out of credit. Try again at %s.", at)
	case isCarriedOn:
		return fmt.Sprintf("The model is out of allowance until %s. I will answer then.", at)
	default:
		return fmt.Sprintf("The model is out of allowance until %s. Ask again then.", at)
	}
}

// canAnswerLater says a turn that failed on a limit is one the agent answers
// after it: a person's message in their main or a named conversation, which
// is what resume.go carries on. A chat's turn is not (it has no conversation
// of the person's own to carry on), and neither is a turn the agent started
// itself, whose work waits through its own job or goal.
func (self *AskRun) canAnswerLater() bool {
	settings := self.settings
	if settings.Chat != nil || settings.Headless || settings.isUnattended || settings.subagentDepth > 0 || settings.Conversation == nil {
		return false
	}
	if settings.Conversation.Kind != models.AgentConversationMain && settings.Conversation.Kind != models.AgentConversationNamed {
		return false
	}
	return !models.IsOwnTurn(settings.Message)
}

// failOnLimit is how a turn ends when the model's provider is out of
// allowance: the person is told when it will be answered, in their own time
// zone, instead of being shown the provider's error, and the answer is
// queued for then. It returns the words, or "" when the turn is left to fail
// as any other would.
func (self *AskRun) failOnLimit(limit *llm.LimitError) string {
	settings := self.settings
	now := time.Now()
	isCarriedOn := self.canAnswerLater()
	// A turn that is itself the answer after a limit has no note to write
	// and no job to queue: its job returns the limit and is deferred again.
	if settings.Surface == answerLaterSurface {
		return limitWords(limit, tools.Location(settings.Owner), now, true)
	}
	if !isCarriedOn && settings.Chat == nil {
		return ""
	}
	words := limitWords(limit, tools.Location(settings.Owner), now, isCarriedOn)
	if err := self.agent.settings.Database.Transaction(func(tx db.Transaction) error {
		// Prose, with no kind: every client shows a note without one as
		// written, so the time is told in the person's zone by the server.
		if _, err := tx.AppendAgentMessage(models.NewAgentNote(settings.Conversation.ID, "", words)); err != nil {
			return err
		}
		if !isCarriedOn {
			return nil
		}
		notBefore := limit.Until.Add(time.Duration(rand.Int64N(int64(answerLaterSpread))))
		_, err := tx.EnqueueAgentJob(&models.AgentJob{
			AgentID: settings.Agent.ID, Kind: models.AgentJobAnswerLater, SubjectID: settings.Conversation.ID, NotBefore: &notBefore,
		})
		return err
	}); err != nil {
		log.Warningf("cannot note that the model is out of allowance in conversation %q: %s", settings.Conversation.ID, err)
		return ""
	}
	return words
}

// runAnswerLater carries on a conversation whose last message was refused
// for want of allowance. A person who wrote again and was answered leaves
// nothing to do. A provider still held back returns its limit, which the
// queue reads as a time to come back at.
func (self *Agent) runAnswerLater(ctx context.Context, run *Run) error {
	configuration := self.settings.Configuration()
	if self.settings.Registry == nil || self.operations == nil {
		return ErrUnavailable
	}
	now := time.Now()
	// Not started while the provider would refuse it again: the turn would
	// add its opening message to the conversation each time it failed.
	askProvider, _, _ := strings.Cut(configuration.Agent.Models.ForWork(config.AgentWorkAsk), ":")
	for _, held := range self.settings.Registry.ProviderLimits(now) {
		if held.Provider == askProvider {
			return &llm.LimitError{Provider: held.Provider, Until: held.Until, IsOutOfCredit: held.IsOutOfCredit, Err: errors.New(held.ErrorMessage)}
		}
	}
	conversationId := run.Job.SubjectID
	runId := security.NewULID()
	var conversation *models.AgentConversation
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		isLocked, err := tx.TryAdvisoryLock(db.LockKey("agent:resume:" + conversationId))
		if err != nil || !isLocked {
			return err
		}
		// A turn already in the conversation answers every message in it.
		live, err := tx.ListLiveAgentTurns(conversationId, now.Add(-turnStaleAfter))
		if err != nil || len(live) > 0 {
			return err
		}
		found, err := tx.GetAgentConversation(conversationId)
		if err != nil || found == nil || found.AgentID != run.Agent.ID || found.ArchivedAt != nil {
			return err
		}
		if found.Kind != models.AgentConversationMain && found.Kind != models.AgentConversationNamed {
			return nil
		}
		if !run.Agent.Active() {
			return nil
		}
		if err := RequireBudget(tx, configuration, run.Agent, run.Owner, now); err != nil {
			return nil
		}
		isWaiting, err := isMessageWaitingForAnswer(tx, found)
		if err != nil || !isWaiting {
			return err
		}
		conversation = found
		return tx.PutAgentTurn(&models.AgentTurn{
			RunID: runId, ConversationID: conversationId, Instance: self.settings.Instance,
			StartedAt: now, HeartbeatAt: now,
		})
	}); err != nil {
		return err
	}
	if conversation == nil {
		return nil
	}
	operations, err := self.operations(ctx, run.Owner)
	if err != nil {
		self.forgetTurnRecord(runId)
		return fmt.Errorf("cannot act as %q to answer after a limit: %w", run.Owner.Username, err)
	}
	turn, err := self.Ask(&AskSettings{
		Agent: run.Agent, Owner: run.Owner, Operations: operations, Conversation: conversation,
		Message: answerLaterMessage, Surface: answerLaterSurface, RunID: runId,
	})
	if err != nil {
		self.forgetTurnRecord(runId)
		return err
	}
	events, unsubscribe := turn.Subscribe()
	defer unsubscribe()
	var failure error
	for event := range events {
		if ctx.Err() != nil {
			turn.Stop()
			break
		}
		if event.Kind == EventError {
			failure = event.Err
		}
	}
	// Only a limit is the job's to wait out; any other failure is in the
	// transcript as a note and is not asked again by this job.
	if _, isLimit := llm.LimitOf(failure); isLimit {
		return failure
	}
	return nil
}

// isMessageWaitingForAnswer says a conversation ends on a message of the
// person's that nothing has answered: past the notes a turn writes about
// itself and the opening messages of turns that already tried to answer it,
// the last thing written is theirs. No window: the wait for a limit can be
// hours.
func isMessageWaitingForAnswer(tx db.Transaction, conversation *models.AgentConversation) (bool, error) {
	messages, err := tx.ListLatestAgentMessages(conversation.ID, resumeTailMessages)
	if err != nil {
		return false, err
	}
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		if message.Role == models.AgentMessageNote || message.Role == roleCompaction {
			continue
		}
		if message.Role != "user" {
			return false, nil
		}
		if strings.HasPrefix(message.Content, models.RestartResumeMarker) {
			continue
		}
		if models.IsOwnTurn(message.Content) || strings.TrimSpace(message.Content) == "" {
			return false, nil
		}
		interactions, err := tx.ListOpenAgentInteractions(conversation.ID)
		if err != nil {
			return false, err
		}
		return len(interactions) == 0, nil
	}
	return false, nil
}
