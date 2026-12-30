package tools

import (
	"context"
	"fmt"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Operations is the API as the person, for a tool: every call runs in its
// own transaction with the person's permissions, and the audit trail
// names the person with the agent as the actor.
type Operations interface {
	// Execute runs one document of the API as the person and decodes the
	// data into result.
	Execute(ctx context.Context, document string, variables map[string]any, result any) error

	// Permissions is what the person may do.
	Permissions() *models.EffectivePermissions
}

// NarrowableOperations is Operations that can be held to fewer permissions
// than the person's: every call is refused what the limit does not allow,
// and Permissions says the narrower set.
type NarrowableOperations interface {
	Operations
	NarrowedTo(limit *models.EffectivePermissions) Operations
}

// Run is the turn a tool is called in, as a tool sees it: who it is for,
// what it may reach, and what has been loaded so far. The loop puts its
// run into the context with WithRun; a tool takes it out with RunFrom.
// What a family of tools needs beyond this — a browser, an attached tab,
// a question put to the person — is an interface of its own that the run
// may also satisfy.
type Run interface {
	Owner() *models.User
	Agent() *models.Agent
	Conversation() *models.AgentConversation
	Operations() Operations
	Database() db.Database
	Configuration() *config.Configuration

	// Surface is where the person is: drawer, cli, api, mail, phone, or
	// empty for a run with nobody present.
	Surface() string
	Headless() bool

	// CanAsk says a question card may be put to the person and waited on:
	// they are there, whether or not they started the turn.
	CanAsk() bool
	ReadOnly() bool

	// Offered is every tool this run may use; Loaded is which of the
	// deferred ones tool_search has loaded; Load marks one loaded.
	Offered() []*Tool
	Loaded() map[string]bool
	Load(name string)

	// Storage is where a file the agent makes is kept.
	Storage() storage.Storage

	// Recall keeps a line a memory search found, for the <recalled>
	// overlay; Recalled is what has been kept this turn.
	Recall(line string)
	Recalled() []string

	// Ask puts a question to the person and waits for the answer.
	Ask(ctx context.Context, callId, question string, choices []string) (string, error)

	// Enqueue queues a job of the agent's, in the transaction given.
	Enqueue(tx db.Transaction, kind models.AgentJobKind, mailboxId, subjectId string) error

	// DraftReply writes a reply the way the draft pipeline does; DiscardDraft
	// removes a draft the agent holds; MeaningSearch finds messages that say
	// the same thing in other words, or nothing where search by meaning is
	// off.
	DraftReply(ctx context.Context, request *models.AgentDraftRequest) (*models.AgentDraft, error)
	DiscardDraft(ctx context.Context, tx db.Transaction, itemId string) error
	MeaningSearch(ctx context.Context, mailboxId, query string, limit int) ([]string, error)
}

type runKey struct{}

// ResultBudgeting is a run that keeps less of a tool's result than
// ResultCharacters, such as one with nobody present; a tool that pages its
// answer fits a page to it rather than have the run cut the page short.
type ResultBudgeting interface {
	ResultCharacters() int
}

// PersonStarting is a run that can say whether the person started it: they
// typed or spoke the turn, or a schedule they wrote themselves woke it. A run
// that something else started (an inbound mail, a webhook, a goal,
// a dream, a command left running, a schedule the agent wrote) is not theirs,
// since what such a run does is steered by content the person did not write.
type PersonStarting interface {
	IsStartedByPerson() bool
}

// IsStartedByPerson says whether the person started the run. A run that cannot
// say is taken not to be theirs.
func IsStartedByPerson(run Run) bool {
	starting, ok := run.(PersonStarting)
	return ok && starting.IsStartedByPerson()
}

// ProgramCalling is a run that can say whether a program the person
// connected over the Model Context Protocol called it, with a credential only
// they could have given it: a token they made, or an app they approved. Such
// a program acts for them, as they would at a screen, though it is not their
// tap.
type ProgramCalling interface {
	IsCalledByPersonsProgram() bool
}

// IsStartedByPersonOrProgram says the person started the run, or a program
// they connected over MCP called it. A run that cannot say is neither.
func IsStartedByPersonOrProgram(run Run) bool {
	if IsStartedByPerson(run) {
		return true
	}
	calling, ok := run.(ProgramCalling)
	return ok && calling.IsCalledByPersonsProgram()
}

// ResultCharactersOf is how much of a tool's result a run keeps, in bytes,
// as the run measures it.
func ResultCharactersOf(run Run) int {
	if budgeting, ok := run.(ResultBudgeting); ok && budgeting.ResultCharacters() > 0 {
		return budgeting.ResultCharacters()
	}
	return ResultCharacters
}

// ReactionTelling is a run that can tell whoever watches a conversation
// that a reaction on one of its messages changed, as the API does when the
// person reacts, so a drawer open on it shows the agent's reaction at once.
type ReactionTelling interface {
	TellReaction(conversationId, messageId, reactionEmoji string, reactorKind models.AgentReactorKind)
}

// TellReaction tells the watchers of a conversation about a reaction, when
// the run can; a run in a test cannot, and nothing is told.
func TellReaction(run Run, conversationId, messageId, reactionEmoji string, reactorKind models.AgentReactorKind) {
	if telling, ok := run.(ReactionTelling); ok {
		telling.TellReaction(conversationId, messageId, reactionEmoji, reactorKind)
	}
}

// ChatHolding is a run held to what everybody in one chat may see: a turn the
// owner of an agent allowed somebody else in a chat to start. It names the one
// conversation the conversation tool may read, which it reads as the people of
// the chat said it, without what the owner's own agent did there.
type ChatHolding interface {
	HeldToChatConversation() string
}

// ChatAnswering is a run whose words are posted to the people of a chat: any
// turn in a chat, the owner's own as well as one somebody else started.
type ChatAnswering interface {
	IsAnsweringInChat() bool
}

// IsAnsweringInChat says the run's words go to the room of a chat, so that a
// tool does not tell it to say in them what is for the person alone.
func IsAnsweringInChat(run Run) bool {
	answering, ok := run.(ChatAnswering)
	return ok && answering.IsAnsweringInChat()
}

// HeldToChat is the id of the only conversation the run may read, or empty
// when the run is not held to a chat.
func HeldToChat(run Run) string {
	if holding, ok := run.(ChatHolding); ok {
		return holding.HeldToChatConversation()
	}
	return ""
}

// WithRun puts the run into the context for the tools called in it.
func WithRun(ctx context.Context, run Run) context.Context {
	return context.WithValue(ctx, runKey{}, run)
}

// ErrLeftOpen is what Run.Ask answers when the person did not answer
// while the turn waited: the question card stays open for them, and a
// late answer starts a new turn with it.
var ErrLeftOpen = errorprefix.New("tools: the person has not answered yet; the card stays open")

// RunFrom is the run a tool was called in. A tool called with none is a
// programming error, said plainly rather than dereferenced.
func RunFrom(ctx context.Context) (Run, error) {
	run, ok := ctx.Value(runKey{}).(Run)
	if !ok || run == nil {
		return nil, fmt.Errorf("tools: no run in the context")
	}
	return run, nil
}

// MustRun is the run a tool was called in, for a tool the loop calls —
// the loop always puts one in. A test that calls a tool directly puts one
// in with WithRun; a call without one is a programming error and panics
// with RunFrom's message.
func MustRun(ctx context.Context) Run {
	run, err := RunFrom(ctx)
	if err != nil {
		panic(err)
	}
	return run
}

// ConversationIDOf is the conversation a run is part of, or empty when it is
// part of none: the night, and a call from a harness over the protocol.
//
// Every tool reads it through here rather than as Conversation().ID. That
// form dereferenced a nil conversation, and through the protocol it took
// down the request: the harness saw its connection dropped, with no answer
// and no error.
func ConversationIDOf(run Run) string {
	if conversation := run.Conversation(); conversation != nil {
		return conversation.ID
	}
	return ""
}
