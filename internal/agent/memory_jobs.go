package agent

import (
	"context"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/memoryjobs"
	"github.com/ziyan/teanode/internal/models"
)

type RememberAnswer = memoryjobs.RememberAnswer
type RememberedFact = memoryjobs.RememberedFact
type RememberedLink = memoryjobs.RememberedLink
type SupersededFact = memoryjobs.SupersededFact

func (self *Agent) newMemoryJobs() *memoryjobs.Worker {
	jobs := memoryjobs.Jobs{
		OwnerOf:        self.ownerOf,
		Location:       Location,
		HasRegistry:    func() bool { return self.settings.Registry != nil },
		FeatureAllowed: FeatureAllowed,
		Enqueue:        self.Enqueue,
		Defer:          func(until time.Time, reason string) error { return &Deferral{Until: until, Reason: reason} },
	}
	calls := memoryjobs.ModelCalls{
		RewriteConcurrency: dreamRewriteConcurrency,
		KnowledgeLanguage: func(agent *models.Agent, owner *models.User) string {
			return languageName(KnowledgeLanguage(agent, owner))
		},
		ReadConsolidation: func(said string) (memoryjobs.ConsolidateAnswer, bool, string) {
			read := readModelAnswer[memoryjobs.ConsolidateAnswer](said, "summary")
			return read.Value, read.IsValid, read.Problem
		},
		Unopenable:      unopenable,
		TextualToolCall: textualToolCall,
		AttachmentLine:  attachmentLine,
		DeciderFor:      self.deciderFor,
		SumSpend:        SumSpend,
		DayStart:        DayStart,
		ChatNamesOf:     chatNamesOf,
		ScanConcurrency: dreamScanConcurrency,
		PersonName:      personName,
		Render:          render,
		CanThink:        self.canThink,
		RequireBudget:   RequireBudget,
		BatchRunes:      digestBatchRunes,
		ShownText:       shownText,
		ChatName:        chatName,
		CutRunes:        cutRunes,
		WorthReading:    worthReadingIn,
		LessonWindow: func(messages []*models.AgentMessage, previousMark string, last *models.AgentMessage) []*models.AgentMessage {
			return withoutSharedRecordingTurnsIn(messages, withoutPrivateTurnsIn(messages, lessonWindowOf(messages, previousMark, last)))
		},
		SharedWords:       func(messages []*models.AgentMessage) memoryjobs.SharedCheck { return sharedWordsIn(messages).holds },
		SharedPageRefusal: sharedPageRefusal,
	}
	graph := memoryjobs.Graph{
		NewestFacts: func(tx db.Transaction, agentId, pageId string) ([]*models.AgentFact, error) {
			return newestFactsOf(tx, agentId, pageId, pageFactsRewritten)
		},
		MergeSaidTwice:        mergeSaidTwice,
		EmbedGraph:            self.EmbedGraph,
		EmbedOverviewSections: self.EmbedOverviewSections,
		EmbedChunks:           self.embedChunks,
		NearestInGraph:        self.nearestInGraph,
		StillStands:           stillStands,
		PageIdentity:          pageIdentity,
		MeaningOf:             self.meaningOf,
		FactText:              factText,
		ResolvePage:           self.resolvePage,
		AlreadySays:           whatThePageAlreadySays,
		TakeEvidence:          takeTheEvidenceOf,
		Fold:                  self.foldIntoWhatThePageSays,
	}
	return memoryjobs.New(self.settings.Database, self.settings.Configuration, jobs, calls, graph)
}

func (self *Agent) memoryRun(run *Run) *memoryjobs.Run {
	return &memoryjobs.Run{Job: run.Job, Agent: run.Agent, Owner: run.Owner,
		ReadLessons: func(ctx context.Context, conversation *models.AgentConversation, window []*models.AgentMessage) (int, int, error) {
			return self.readLessons(ctx, run, conversation, window)
		},
		Ask: func(ctx context.Context, conversation *models.AgentConversation, unread []*models.AgentMessage) (memoryjobs.Answer, *models.AgentConversation, error) {
			answer, transcript, err := self.askWhatWasLearned(ctx, run, conversation, unread)
			return memoryjobs.Answer(answer), transcript, err
		},
		Retitle: func(ctx context.Context, conversation *models.AgentConversation, title string) {
			self.retitle(ctx, run, conversation, title)
		},
		CheckRecordingEvidence: func(ctx context.Context, tx db.Transaction) error { return checkRecordingEvidence(ctx, tx, run) },
	}
}

func (self *Agent) runRemember(ctx context.Context, run *Run) error {
	return self.memory.Remember(ctx, self.memoryRun(run))
}

func atLeastAsWellEvidenced(fact, than *models.AgentFact) bool {
	return memoryjobs.AtLeastAsWellEvidenced(fact, than)
}
