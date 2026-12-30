package agent

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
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
	// limit, which the person's drawer and phone see as any turn
	// the agent began, through the marker.
	answerLaterSurface = "answer_later"

	// answerLaterSpread is how far past the provider's reset the job is
	// spread, so that every conversation waiting on the same reset does not
	// ask in the same second.
	answerLaterSpread = time.Minute
)

// answerLaterMessage is what the turn that answers after a limit is given.
// It begins with the restart marker so that the clients know the person did not write it.
const answerLaterMessage = models.RestartResumeMarker + " The model was out of allowance when the person wrote, and it takes requests again. This is not the person speaking; they may not be watching.\n\n" +
	"Answer the person's last message, and any they wrote after the first that is still unanswered, using what the transcript above shows."

// answerLaterInterruptedMessage is what the turn is given when the refused
// turn had already called tools: the calls and what they answered are in the
// transcript, and the turn goes on from there instead of asking for them again.
const answerLaterInterruptedMessage = models.RestartResumeMarker + " The model was out of allowance while you were answering the person's last message, and it takes requests again. This is not the person speaking; they may not be watching.\n\n" +
	"Carry on from where you were, using what the transcript above already shows. Do not repeat a tool call whose result is already there. " +
	"When you have what you need, answer the person's last message, and any they wrote after the first that is still unanswered."

// answerLaterJobDrainTime is how long a job that is being stopped waits for
// its turn to finish, so that the job it is put back as does not find the
// turn still running and take the conversation for answered.
const answerLaterJobDrainTime = 10 * time.Second

// limitWords says, for the person, when a limit ends. isCarriedOn says the
// message waits for it and is answered without being sent again.
func limitWords(limit *llm.LimitError, location *time.Location, now time.Time, isCarriedOn bool) string {
	moment := limit.BackAt().In(location)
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
	case !limit.ResetsAt.IsZero() && isCarriedOn:
		return fmt.Sprintf("The model's plan is used up until %s. I will answer then, or sooner if the plan is reset.", at)
	case !limit.ResetsAt.IsZero():
		return fmt.Sprintf("The model's plan is used up until %s, unless it is reset sooner. Ask again then.", at)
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
	// A turn that is itself the answer after a limit has no note to write
	// and no job to queue: its job returns the limit and is deferred again.
	if settings.Surface == answerLaterSurface {
		return limitWords(limit, tools.Location(settings.Owner), now, true)
	}
	// What the turn ran with is kept, for the job to hold the answer to the
	// same. Without it the answer would have to be given with more rights
	// than the person's request had, so it is not carried on: the person is
	// told to ask again.
	ranWith := self.answerLaterTurn()
	isCarriedOn := self.canAnswerLater() && ranWith != nil
	if !isCarriedOn && settings.Chat == nil {
		return ""
	}
	words := limitWords(limit, tools.Location(settings.Owner), now, isCarriedOn)
	if err := self.agent.settings.Database.Transaction(func(tx db.Transaction) error {
		// Prose, with no kind: every client shows a note without one as
		// written, so the time is told in the person's zone by the server.
		note := models.NewAgentNote(settings.Conversation.ID, "", words)
		if isCarriedOn {
			note.Usage = &models.AgentUsageNote{Model: ranWith.ModelName, AnswerLaterTurn: ranWith}
		}
		if _, err := tx.AppendAgentMessage(note); err != nil {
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

// answerLaterTurn is what restricts this turn, as the turn answering it
// later must be restricted: nil when it cannot be told, which is a turn whose
// model or permissions are not known.
func (self *AskRun) answerLaterTurn() *models.AnswerLaterTurn {
	settings := self.settings
	if self.modelName == "" || settings.Operations == nil || settings.Operations.Permissions() == nil {
		return nil
	}
	ranWith := &models.AnswerLaterTurn{
		ModelName:                self.modelName,
		Permissions:              settings.Operations.Permissions(),
		IsReadOnly:               settings.ReadOnly,
		IsOperatorActingAsPerson: settings.IsOperatorActingAsPerson,
	}
	if settings.Allow != nil {
		ranWith.IsLimitedToAllowedTools = true
		for name, isAllowed := range settings.Allow {
			if isAllowed {
				ranWith.AllowedToolNames = append(ranWith.AllowedToolNames, name)
			}
		}
		slices.Sort(ranWith.AllowedToolNames)
	}
	for name, isReadOnly := range settings.ReadOnlyTools {
		if isReadOnly {
			ranWith.ReadOnlyToolNames = append(ranWith.ReadOnlyToolNames, name)
		}
	}
	slices.Sort(ranWith.ReadOnlyToolNames)
	return ranWith
}

// runAnswerLater carries on a conversation whose last message was refused
// for want of allowance. A person who wrote again and was answered leaves
// nothing to do. A provider still held back returns its limit, which the
// queue reads as a time to come back at. The turn is held to what the
// refused one ran with, on the model it was refused on, and never on
// another: the person chose to wait.
func (self *Agent) runAnswerLater(ctx context.Context, run *Run) error {
	configuration := self.settings.Configuration()
	if self.settings.Registry == nil || self.operations == nil {
		return ErrUnavailable
	}
	now := time.Now()
	conversationId := run.Job.SubjectID
	runId := security.NewULID()
	var conversation *models.AgentConversation
	var waiting *waitingAnswer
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
		pending, err := findWaitingAnswer(tx, found)
		if err != nil || pending == nil {
			return err
		}
		// A message whose restrictions were not kept is not answered by
		// guessing them: the person is told to ask again.
		if pending.ranWith == nil {
			_, err := tx.AppendAgentMessage(models.NewAgentNote(found.ID, "", "The model is available again, but I cannot tell what this message was allowed to do, so I have not answered it. Please ask again."))
			return err
		}
		// Not started while the provider would refuse it again: the turn
		// would add its opening message to the conversation each time it
		// failed. The hold is the one on the model the message was refused
		// on, or on its provider.
		for _, held := range self.settings.Registry.ProviderLimits(now) {
			if held.HoldsModel(pending.ranWith.ModelName) {
				return held.LimitError()
			}
		}
		// Out of the local budget the job is deferred to its reset, as any
		// turn is, and a database error is the job's to try again.
		if err := RequireBudget(tx, configuration, run.Agent, run.Owner, now); err != nil {
			return err
		}
		conversation, waiting = found, pending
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
		return errorprefix.Errorf("agent: cannot act as %q to answer after a limit: %w", run.Owner.Username, err)
	}
	ranWith := waiting.ranWith
	message := answerLaterMessage
	if waiting.isInterrupted {
		message = answerLaterInterruptedMessage
	}
	settings := &AskSettings{
		Agent: run.Agent, Owner: run.Owner, Operations: narrowOperations(operations, ranWith.Permissions), Conversation: conversation,
		Message: message, Surface: answerLaterSurface, RunID: runId,
		Model: ranWith.ModelName, ReadOnly: ranWith.IsReadOnly, IsOperatorActingAsPerson: ranWith.IsOperatorActingAsPerson,
	}
	if ranWith.IsLimitedToAllowedTools {
		settings.Allow = map[string]bool{}
		for _, name := range ranWith.AllowedToolNames {
			settings.Allow[name] = true
		}
	}
	if len(ranWith.ReadOnlyToolNames) > 0 {
		settings.ReadOnlyTools = map[string]bool{}
		for _, name := range ranWith.ReadOnlyToolNames {
			settings.ReadOnlyTools[name] = true
		}
	}
	turn, err := self.Ask(settings)
	if err != nil {
		self.forgetTurnRecord(runId)
		return err
	}
	events, unsubscribe := turn.Subscribe()
	defer unsubscribe()
	var failure error
	for {
		select {
		case <-ctx.Done():
			// The server is going down or the job's time is up. The job is
			// put back rather than finished, so that the message is still
			// answered; the turn is given a moment to end first, so that
			// the job does not find it running and take the conversation
			// for answered.
			turn.Stop()
			drain := time.After(answerLaterJobDrainTime)
			for isOpen := true; isOpen; {
				select {
				case _, isOpen = <-events:
				case <-drain:
					isOpen = false
				}
			}
			return ctx.Err()
		case event, isOpen := <-events:
			if !isOpen {
				// Only a limit is the job's to wait out; any other failure is
				// in the transcript as a note and is not asked again by this job.
				if _, isLimit := llm.LimitOf(failure); isLimit {
					return failure
				}
				return nil
			}
			if event.Kind == EventError {
				failure = event.Err
			}
		}
	}
}

// waitingAnswer is a message of the person's that nothing has answered.
type waitingAnswer struct {
	askedAt time.Time

	// isInterrupted says the turn that was refused had already called
	// tools, so that the conversation ends in what they answered.
	isInterrupted bool

	// ranWith is what the refused turns ran with, the narrowest of them, on
	// the model of the last; nil when none of them kept it.
	ranWith *models.AnswerLaterTurn
}

// findWaitingAnswer says whether a conversation ends on a message of the
// person's that nothing has answered, or on a turn that was refused part way
// through it: past the notes a turn writes about itself, the opening messages
// of turns that already tried to answer it, and the calls and results of a
// turn that ran tools before it was refused, the last thing written is theirs.
// No window: the wait for a limit can be hours.
func findWaitingAnswer(tx db.Transaction, conversation *models.AgentConversation) (*waitingAnswer, error) {
	messages, err := tx.ListLatestAgentMessages(conversation.ID, resumeTailMessages)
	if err != nil {
		return nil, err
	}
	waiting := &waitingAnswer{}
	var kept []*models.AnswerLaterTurn
	asked := -1
	for index := len(messages) - 1; index >= 0 && asked < 0; index-- {
		message := messages[index]
		switch {
		case message.Role == models.AgentMessageNote:
			if message.Usage != nil && message.Usage.AnswerLaterTurn != nil {
				kept = append(kept, message.Usage.AnswerLaterTurn)
			}
		case message.Role == roleCompaction:
		case message.Role == "tool" || message.Role == "assistant" && len(message.ToolCalls) > 0:
			// What the turn did before it was refused. The calls are in the
			// transcript with their results, and are not made again.
			waiting.isInterrupted = true
		case message.Role != "user":
			return nil, nil
		case strings.HasPrefix(message.Content, models.RestartResumeMarker):
		case models.IsOwnTurn(message.Content) || strings.TrimSpace(message.Content) == "":
			return nil, nil
		default:
			asked = index
			waiting.askedAt = message.CreatedAt
		}
	}
	if asked < 0 {
		return nil, nil
	}
	// Messages written while the first was waiting were refused too, and
	// each kept what it ran with.
	for index := asked - 1; index >= 0; index-- {
		message := messages[index]
		if message.Role == models.AgentMessageNote {
			if message.Usage != nil && message.Usage.AnswerLaterTurn != nil {
				kept = append(kept, message.Usage.AnswerLaterTurn)
			}
			continue
		}
		if message.Role != "user" {
			break
		}
	}
	interactions, err := tx.ListOpenAgentInteractions(conversation.ID)
	if err != nil || len(interactions) > 0 {
		return nil, err
	}
	waiting.ranWith = narrowestAnswerLaterTurn(kept)
	return waiting, nil
}

// narrowestAnswerLaterTurn holds the answer to the most any of the refused
// turns was held to, on the model of the one refused last (the first of
// them, as they are read from the newest). Nil when none was kept.
func narrowestAnswerLaterTurn(kept []*models.AnswerLaterTurn) *models.AnswerLaterTurn {
	if len(kept) == 0 {
		return nil
	}
	narrowest := *kept[0]
	for _, other := range kept[1:] {
		narrowest.Permissions = narrowest.Permissions.Within(other.Permissions)
		narrowest.IsReadOnly = narrowest.IsReadOnly || other.IsReadOnly
		narrowest.IsOperatorActingAsPerson = narrowest.IsOperatorActingAsPerson || other.IsOperatorActingAsPerson
		if other.IsLimitedToAllowedTools {
			if narrowest.IsLimitedToAllowedTools {
				narrowest.AllowedToolNames = slices.DeleteFunc(slices.Clone(narrowest.AllowedToolNames), func(name string) bool {
					return !slices.Contains(other.AllowedToolNames, name)
				})
			} else {
				narrowest.IsLimitedToAllowedTools = true
				narrowest.AllowedToolNames = other.AllowedToolNames
			}
		}
		for _, name := range other.ReadOnlyToolNames {
			if !slices.Contains(narrowest.ReadOnlyToolNames, name) {
				narrowest.ReadOnlyToolNames = append(slices.Clone(narrowest.ReadOnlyToolNames), name)
			}
		}
	}
	return &narrowest
}
