package agent

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"

	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// A conversation is named and summarized by the fast model, in a line each,
// once it has gone quiet: a title after the first exchange so the picker
// has something to show, and then again whenever something was said since
// the last description and a few minutes have passed without more. Not
// after every turn — a person mid-thought would pay for a description of
// every half-finished step — and not on a fixed count of turns, which
// leaves a conversation abandoned after three turns described as it was
// after none.

// The bounds of a description.
const (
	// describeQuiet is how long a conversation rests before it is described.
	describeQuiet = 3 * time.Minute

	// describeEvery is how often the worker looks for quiet conversations.
	describeEvery = time.Minute

	// describeBatch bounds one look.
	describeBatch = 20

	describeMessages   = 12
	describeCharacters = 6000
)

// describeAnswer is what the model says a conversation is.
type describeAnswer struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

// describeDue describes the conversations that have gone quiet, at most
// once a minute.
// describeInBackground runs describeDue beside the tick rather than in it:
// twenty model calls of thirty seconds each would otherwise hold the
// worker from claiming jobs. One at a time; a tick that finds the last
// still going leaves it.
func (self *Agent) describeInBackground(ctx context.Context, now time.Time) {
	if !self.describing.CompareAndSwap(false, true) {
		return
	}
	self.waitGroup.Add(1)
	go func() {
		defer deferutil.Recover()
		defer self.waitGroup.Done()
		defer self.describing.Store(false)
		self.describeDue(ctx, now)
	}()
}

func (self *Agent) describeDue(ctx context.Context, now time.Time) {
	if now.Sub(self.lastDescribe) < describeEvery || self.settings.Registry == nil {
		return
	}
	self.lastDescribe = now
	// The model that names them refuses without a request while it is held
	// back, and each refusal would be logged, and the conversation claimed
	// so that it is not asked about again for a while. Leave them all for
	// the first look after the reset.
	configuration := self.settings.Configuration()
	if self.isModelHeld(configuration.Agent.Models.ForWork(compactWork(configuration, config.AgentWorkAsk))) {
		return
	}
	var due []*models.AgentConversation
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		due, err = tx.ListAgentConversationsToDescribe(now.Add(-describeQuiet), describeBatch)
		return err
	}); err != nil {
		log.Warningf("cannot list the conversations to describe: %s", err)
		return
	}
	for _, conversation := range due {
		if ctx.Err() != nil {
			return
		}
		// Claimed by the conversation, in the database: every instance lists
		// the same quiet conversations, and each would pay a model call to
		// name the same one. A call that fails is not made again for as long
		// as a conversation rests before it is described.
		var isClaimed bool
		if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
			isClaimed, err = tx.TakeThrottle("describe:"+conversation.ID, describeQuiet, now)
			return err
		}); err != nil {
			log.Warningf("cannot claim conversation %q to describe: %s", conversation.ID, err)
			continue
		}
		if !isClaimed {
			continue
		}
		if _, err := self.describeConversation(ctx, conversation); err != nil {
			if limit, isLimit := llm.LimitOf(err); isLimit {
				// The rest would be refused the same way, and each would
				// be logged. They are due again a few minutes on, and
				// the look before that finds the model held.
				log.Noticef("not describing the conversations that are waiting, the model is out of allowance until %s", limit.BackAt().UTC().Format(time.RFC3339))
				return
			}
			log.Warningf("cannot describe conversation %q: %s", conversation.ID, err)
		}
	}
}

// describedAs is the title and the summary the model gave, as the picker
// and the list show them: plain text, with no Markdown or hidden line the
// model copied from the conversation, the title at most 80 characters and
// the summary 300.
func describedAs(answer describeAnswer) (title, summary string) {
	title = strings.Trim(strings.TrimSpace(strings.Split(models.PlainText(answer.Title), "\n")[0]), `"'. `)
	if len(title) > 80 {
		// By character. A title cut at the 80th byte can end in the middle
		// of one, and PostgreSQL refuses the whole statement rather than
		// storing half a character.
		title = cutRunes(title, 80)
	}
	summary = models.PlainText(answer.Summary)
	if len(summary) > 300 {
		summary = cutRunes(summary, 300)
	}
	return title, summary
}

// describeConversation writes a conversation's title and summary from the
// tail of what was said, and returns the title when it changed. The
// conversation is marked described whatever happened, so that one the
// model cannot make sense of is not asked about every minute; the next
// message makes it due again.
func (self *Agent) describeConversation(ctx context.Context, conversation *models.AgentConversation) (string, error) {
	if conversation.Kind == models.AgentConversationRun {
		return "", nil
	}
	now := time.Now()
	mark := func(title, summary string) (string, error) {
		titled := ""
		err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
			_, err := tx.UpdateAgentConversation(conversation.ID, func(conversation *models.AgentConversation) error {
				conversation.DescribedAt = &now
				if summary != "" {
					conversation.Summary = summary
				}
				if title != "" && conversation.Kind == models.AgentConversationNamed && conversation.TitledBy != "person" && conversation.TitledBy != "program" && conversation.Title != title {
					conversation.Title = title
					titled = title
				}
				return nil
			})
			return err
		})
		return titled, err
	}

	var messages []*models.AgentMessage
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		messages, err = tx.ListAgentMessages(conversation.ID, nil)
		return err
	}); err != nil {
		return "", err
	}
	history := make([]llm.ChatMessage, 0, len(messages))
	historyStarts := make([]int, 0, len(messages))
	for index, message := range messages {
		switch message.Role {
		case string(llm.RoleUser):
			history = append(history, llm.ChatMessage{Role: llm.RoleUser, Content: message.Content})
			historyStarts = append(historyStarts, index)
		case string(llm.RoleAssistant):
			// Without the hidden lines the dashboard reads, so that the
			// model has nothing of them to copy into a title.
			if content := models.StripHiddenMarkers(message.Content); strings.TrimSpace(content) != "" {
				history = append(history, llm.ChatMessage{Role: llm.RoleAssistant, Content: content})
				historyStarts = append(historyStarts, index)
			}
		}
	}
	if len(history) == 0 {
		return mark("", "")
	}
	if len(history) > describeMessages {
		history = history[len(history)-describeMessages:]
		historyStarts = historyStarts[len(historyStarts)-describeMessages:]
	}
	// What a turn that read the person's Health or a note in their Passwords
	// said is not put into a title or a summary, which the list and the
	// picker show to anybody looking over the person's shoulder and which
	// are not kept as those are. The conversation keeps the title and the
	// summary it has.
	if isPrivateRead(messages, historyStarts[0]) {
		return mark("", "")
	}
	transcript := renderHistory(history)
	if len(transcript) > describeCharacters {
		transcript = transcript[len(transcript)-describeCharacters:]
	}

	// Whose conversation it is: a run acts as the person, even one that
	// only names what they talked about.
	var agent *models.Agent
	var owner *models.User
	var deferral *Deferral
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if agent, err = tx.GetAgent(conversation.AgentID); err != nil || agent == nil {
			return err
		}
		if owner, err = tx.GetUser(agent.UserID); err != nil || owner == nil {
			return err
		}
		// A title is a model call like any other, and past the person's
		// daily limit or the server's monthly one it waits: nothing is
		// marked, and the next look tries again.
		if err := RequireBudget(tx, self.settings.Configuration(), agent, owner, time.Now()); !errors.As(err, &deferral) {
			return err
		}
		return nil
	}); err != nil {
		return "", err
	}
	if deferral != nil {
		return "", nil
	}
	if agent == nil || owner == nil {
		return mark("", "")
	}
	// A conversation that has a name keeps it unless what it is about has
	// changed: a named conversation of weeks was renamed after one message
	// on something else, because only its latest part is read here.
	keeping := ""
	if title := strings.TrimSpace(conversation.Title); title != "" {
		keeping = " It is called \"" + title + "\" now: keep that title unless the conversation as a whole has moved to something else, not because its latest message is about something else; answer the same title to keep it."
	}
	prompt := "This is the recent part of a conversation between a person and their assistant." + keeping + " Answer with JSON only: {\"title\": a name for the conversation of at most five words, no quotes and no full stop; \"summary\": one sentence on what it is about now}. Write both in the language the person writes in — English when they write English.\n\n" + transcript
	// Titled by the compact model when one is set, else by the model the
	// conversation itself is held with.
	thinking, err := self.oneShot(ctx, self.runFor(agent, owner, nil, conversation.ID), "Named a conversation", prompt, models.AgentJobDescribe, compactWork(self.settings.Configuration(), config.AgentWorkAsk))
	if err != nil {
		// The provider was not there: nothing is marked, and the next
		// look tries again.
		return "", errorprefix.Errorf("agent: asking the model: %w", err)
	}
	answer, err := llm.Extract[describeAnswer](thinking.Text)
	if err != nil {
		_, markErr := mark("", "")
		if markErr != nil {
			return "", markErr
		}
		return "", errorprefix.Errorf("agent: reading the answer: %w", err)
	}
	title, summary := describedAs(answer)
	return mark(title, summary)
}

// isPrivateRead says whether the messages from the turn that the message at
// index belongs to, to the end, include a call of a private tool: Health, or
// the Passwords tool reading a note or making up a password (see
// isPrivateToolCall and withoutPrivateTurns).
func isPrivateRead(messages []*models.AgentMessage, index int) bool {
	for index > 0 && !isTurnStart(messages, index) {
		index--
	}
	for _, message := range messages[index:] {
		for _, call := range message.ToolCalls {
			if isPrivateToolCall(call) {
				return true
			}
		}
	}
	return false
}
