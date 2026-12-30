package agent

import (
	"context"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/memoryjobs"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

type dreamBudget = memoryjobs.DreamBudget

func (self *Agent) runDream(ctx context.Context, run *Run) error {
	ctx = withRecordingEvidenceSafety(ctx)
	return self.memory.Dream(ctx, self.dreamRun(run))
}

func (self *Agent) dreamRun(run *Run) *memoryjobs.DreamRun {
	return &memoryjobs.DreamRun{
		Run: self.memoryRun(run), Database: run.Database, CompletionTimeout: jobCompletionTimeout,
		WithRecordingEvidence: withRecordingEvidence,
		DigestParts: func(ctx context.Context, document *models.AgentDocument) []*digestPart {
			return self.digestPartsOf(ctx, run, document)
		},
		Request: func(ctx context.Context, documents []*models.AgentDocument, parts map[string]*digestPart, coarse bool) (*digestRequest, error) {
			material := self.retrieveDigestParts(ctx, run, documents, parts, coarse)
			return buildDigestRequest(run.Owner, KnowledgeLanguage(run.Agent, run.Owner), material, coarse)
		},
		Parse: func(ctx context.Context, budget *dreamBudget, text string) (*RememberAnswer, error) {
			return self.parseDigestResponse(ctx, run, budget, text)
		},
		Thought: func(ctx context.Context, budget *dreamBudget, title, prompt string, lookups bool) (*memoryjobs.Thought, error) {
			thinking, err := self.dreamThought(ctx, run, budget, title, prompt, lookups)
			if thinking == nil {
				return nil, err
			}
			return &memoryjobs.Thought{Conversation: thinking.Conversation, Text: thinking.Text}, err
		},
		Think: func(ctx context.Context, budget *dreamBudget, title, prompt string, lookups bool) (string, error) {
			return self.dreamThink(ctx, run, budget, title, prompt, lookups)
		},
		StopReason: func(ctx context.Context) string { return readingStopReason(self.budgetNow(ctx, run)) },
		NoteStall:  func(ctx context.Context) { self.noteDreamStall(ctx, run) },
		Ideas:      func(ctx context.Context, budget *dreamBudget) { self.dreamIdeas(ctx, run, budget) },
		ReadPicture: func(ctx context.Context, budget *dreamBudget, document *models.AgentDocument, why string) bool {
			return self.readPicture(ctx, run, budget, document, why)
		},
		Journal: func(ctx context.Context, record *models.AgentDream, budget *dreamBudget) {
			self.dreamJournal(ctx, run, record, budget)
		},
		Timeline: func(ctx context.Context, record *models.AgentDream, budget *dreamBudget) {
			self.dreamTimeline(ctx, run, record, budget)
		},
		Overviews: func(ctx context.Context, record *models.AgentDream, budget *dreamBudget) {
			self.dreamOverviews(ctx, run, record, budget)
		},
		Themes: func(ctx context.Context, record *models.AgentDream, budget *dreamBudget) {
			self.dreamThemes(ctx, run, record, budget)
		},
		Reflect: func(ctx context.Context, record *models.AgentDream, budget *dreamBudget) {
			self.dreamReflect(ctx, run, record, budget)
		},
	}
}

func dreamBookkeeping(ctx context.Context, run *Run, apply func(db.Transaction) error) error {
	return memoryjobs.DreamBookkeeping(ctx, &memoryjobs.DreamRun{Database: run.Database, CompletionTimeout: jobCompletionTimeout}, apply)
}

const (
	// timelineLeast is how much of the person's own record a month needs
	// before it is worth a page.
	timelineLeast = 5

	// guessedPattern is a PostgreSQL regular expression for a page that
	// guesses: the words a model reaches for when the record is a count
	// and the page is meant to be a story. A month page that matches is
	// written again from its record, which costs a model call and loses
	// nothing -- the record it was written from is still there.
	guessedPattern = `\m(suggests?|suggesting|likely|indicates?|indicating|probably|presumably|must have|seems? to)\M`
)

// ownerOf is whose agent this is.
func (self *Agent) ownerOf(ctx context.Context, agent *models.Agent) *models.User {
	var owner *models.User
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		owner, err = tx.GetUser(agent.UserID)
		return err
	}); err != nil {
		log.Debugf("cannot read the owner of agent %q: %s", agent.ID, err)
		return nil
	}
	return owner
}

// errNothingLeftToSpend is a call the night's allowance cannot pay for.
// Every caller already stops on an error from a call, which is what
// should happen here too; it is named so that the reading can tell it
// from a model that went quiet.
var errNothingLeftToSpend = errorprefix.New("agent: the night has spent what the day allows")

// readingStopReason is what to write on the night's row when the reading
// gives up.
//
// A turn the day's allowance stopped ends the same way as a model that
// went quiet: the loop notes why and returns without an error, so the
// batch comes back unanswered either way. Blaming the model sends the
// reader to a provider status page for something that is a number in the
// settings, so say what the budget says when the budget is the reason.
func readingStopReason(budget *Budget) string {
	if budget != nil {
		if spent := budget.exhaustedBy(); spent != "" {
			return spent + "; the reading stops here"
		}
	}
	return "the model did not answer; the reading stops here"
}

// budgetNow is the day's allowance as it stands, or nil if it cannot be
// read. Nil is not a failure worth ending a night over: it only means the
// row falls back to what it used to say.
func (self *Agent) budgetNow(ctx context.Context, run *Run) *Budget {
	var budget *Budget
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		budget, err = CheckBudget(tx, run.Configuration(), run.Agent, run.Owner, time.Now())
		return err
	}); err != nil {
		log.Debugf("cannot read the budget for a night that stopped reading: %s", err)
		return nil
	}
	return budget
}

func keepDreamPicture(ctx context.Context, run *Run, document *models.AgentDocument, description string) error {
	return dreamBookkeeping(ctx, run, func(transaction db.Transaction) error {
		return transaction.ReplaceAgentChunks(document, chunkText(description))
	})
}

// isPersonAuthor is whether an author is the mark a source gives the
// person.
func isPersonAuthor(author string) bool {
	return strings.EqualFold(strings.TrimSpace(author), computer.PersonAuthor)
}
