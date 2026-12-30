package memoryjobs

import (
	"context"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The bounds.
const (
	// dreamQuiet is how long the person must have been away, so that a
	// nightly run never happens mid-conversation.
	dreamQuiet = 30 * time.Minute

	// dreamApart is the least time between two runs.
	dreamApart = 6 * time.Hour

	// dreamEvery is how often the sweep looks: often enough that a night
	// bootstrapping starts again within the minute of the last one.
	dreamEvery = time.Minute

	// Bootstrapping -- a first ingest read as fast as the machine allows
	// -- shortens the wait after the person's last word.
	//
	// dreamSilences is how many batches in a row the model may leave
	// unanswered before the night's reading stops.
	dreamSilences       = 3
	dreamQuietBootstrap = 5 * time.Minute

	// dreamLongest is how long one night may run.
	dreamLongest = 45 * time.Minute

	// dreamBatch is how many items go into one call of the digest phase.
	dreamBatch = 20

	// digestSmallest is how much a document must hold to be read at all:
	// anything, by either measure (see markTinyRead). It was two short
	// lines, and a one-line journal entry or a commit that says "switched
	// the database to the new host" was marked read without being read;
	// a short document is exactly a fact, and twenty of them to a call
	// cost almost nothing to read.
	digestSmallest = 8

	// dormantAfter is how long a fact goes unused before it leaves the
	// index. It stays searchable; a preference or a decision never goes
	// dormant at all, because those are asked for by name.
	dormantAfter = 180 * 24 * time.Hour
)

// dreamDigestPage is how many waiting documents the reading lists at a time,
// so that the list of a large archive is never held whole. The reading asks
// for the next page until nothing is waiting. A variable so that a test can
// make it small.
var dreamDigestPage = 2000

// runDream is the handler for a dream job.
func (self *Agent) runDream(ctx context.Context, run *Run) error {
	ctx = withRecordingEvidenceSafety(ctx)
	configuration := run.Configuration()
	if !FeatureAllowed(configuration, "dreaming") {
		return nil
	}
	registry := run.Registry()
	if registry == nil {
		return errorprefix.Errorf("agent: no model registry")
	}

	// One dream at a time, at the moment of running as well as of
	// queueing: a restart hands every job back to the queue, and two
	// dream jobs queued before it -- one either side of midnight -- were
	// both claimed again and both ran, taking every worker slot between
	// them. The one that finds another running ends here; the queue
	// brings the next night when the running one is over.
	var another bool
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		open, err := tx.ListAgentJobs(&db.AgentJobFilter{
			AgentID:  run.Agent.ID,
			Kinds:    []models.AgentJobKind{models.AgentJobDream},
			Statuses: []models.AgentJobStatus{models.AgentJobRunning},
		}, &db.Options{Limit: 5})
		if err != nil {
			return err
		}
		for _, job := range open {
			if job.ID != run.Job.ID {
				another = true
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if another {
		log.Infof("agent %q is already dreaming under another job; this one ends", run.Agent.ID)
		return nil
	}

	record := &models.AgentDream{AgentID: run.Agent.ID, StartedAt: time.Now(), JobID: run.Job.ID}
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		record, err = tx.StartAgentDream(record)
		return err
	}); err != nil {
		return err
	}

	// A night is bounded by the person's daily limit like everything else:
	// what the day has already spent, in conversation and in earlier
	// nights, comes off what is left for this one. Read from the usage
	// rows, which the loop writes as it goes, so a night that was killed
	// still counts.
	var spentToday int64
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		spentToday, _, err = SumSpend(tx, configuration, run.Agent.ID, DayStart(run.Owner, time.Now()))
		return err
	}); err != nil {
		// The night goes ahead on the daily limit its calls check one by
		// one.
		log.Warningf("cannot read what today has spent for agent %q: %s", run.Agent.ID, err)
	}
	budget := newDreamBudget(configuration, run.Agent, spentToday)

	// A night in order. Read what arrived, write it up, tidy the pages it
	// touched, then the two halves proper: the arithmetic one that
	// reweights what was used together and lets the weak fall out of
	// reach, and the generative one that walks the graph looking for
	// relations nobody wrote down. Rehearsal last, because it is the only
	// phase that asks what the rest of the night left missing.
	//
	// Order matters three times. Reading comes before writing up because a
	// month's page should include tonight's facts. The quiet half comes
	// before the generative one because walking a graph whose weights are
	// a day stale wanders somewhere nothing has been wanted in months.
	// And the vectors come before rehearsal, which asks by meaning.
	// First, and before anything that asks a model: what an older build
	// of this program wrote, under the rules this one has. It costs no
	// calls and finishes in seconds, and put after the reading it never
	// ran -- a night has a deadline, four hundred chat days took all of
	// it, and the twenty-eight empty pages stood for another day.
	self.dreamRevise(ctx, run, record)
	// Ideas before the reading, at most once a day, and past the night's
	// share: after it, a night working through a backlog had spent
	// everything on the reading and never looked (see dreamIdeas).
	self.dreamIdeas(ctx, run, budget)
	// The journal's narratives before the reading too, for the same reason:
	// the reading goes on until nothing is waiting, a backlog of thousands
	// of documents takes the whole night, and every night after the reading
	// ended before a day was written. The days are written from the
	// person's records, not from what the reading files, so nothing is lost
	// by writing them first.
	self.dreamJournal(ctx, run, record, budget)
	// The reading has half of what is left of the night, and the rest at
	// its end. It goes on until nothing is waiting, so with a backlog of
	// thousands it took the whole night and the phases after it (the
	// timeline, the overviews, the themes, the reflections) never ran.
	reading, stopReading := shareOfNight(ctx, dreamReadingShare)
	self.dreamDigest(reading, run, record, budget)
	stopReading()
	// The other phases share the time the reading left, each an equal part
	// of what is left when it starts, so one that finishes early leaves its
	// time to the next. Several have no count of their own (the rewriting
	// goes over every page due), and given the whole of what was left the
	// first of them took it, and the overviews, the themes and the
	// reflections never ran. The two that ask no model run whatever is
	// left, in their places.
	phases := []dreamPhase{
		// The pictures after the words: what is decided here is not what
		// to read but what is worth opening at all. What it opens gets its
		// passages tonight and is read like anything else tomorrow.
		{run: func(ctx context.Context) { self.dreamAttachments(ctx, run, budget) }},
		// The timeline's month pages are written from the journal's
		// months, written above (see dreamTimeline).
		{run: func(ctx context.Context) { self.dreamTimeline(ctx, run, record, budget) }},
		{run: func(ctx context.Context) { self.dreamConsolidate(ctx, run, record, budget) }},
		{run: func(ctx context.Context) { self.dreamOrganize(ctx, run, record, budget) }},
		{run: func(ctx context.Context) { self.dreamSplit(ctx, run, record, budget) }},
		// Pages exist now, the new ones included, so the links from them
		// to the person's own records are made here (see dreamRecordLinks).
		{isWithoutModel: true, run: func(ctx context.Context) { self.dreamRecordLinks(ctx, run) }},
		// Overviews after the openings are rewritten and the crowded pages
		// divided, since both are what an overview is written from.
		{run: func(ctx context.Context) { self.dreamOverviews(ctx, run, record, budget) }},
		// Themes after the overviews, so a theme made tonight is written
		// up tomorrow from members whose overviews are as new as they get;
		// and reflections after the themes, over the overviews they have.
		{run: func(ctx context.Context) { self.dreamThemes(ctx, run, record, budget) }},
		{run: func(ctx context.Context) { self.dreamReflect(ctx, run, record, budget) }},
		{isWithoutModel: true, run: func(ctx context.Context) { self.dreamQuietHalf(ctx, run, record, time.Now()) }},
		{run: func(ctx context.Context) { self.dreamAssociate(ctx, run, record, budget) }},
		// Vectors before rehearsal, because rehearsal asks the graph by
		// meaning and everything filed tonight has no vector until this
		// runs. The other way round, a night's own work was invisible to
		// the phase whose whole job is to notice what the graph cannot
		// answer, and every question about it came back as a gap.
		{run: func(ctx context.Context) {
			embedding, stopEmbedding := graceAfter(ctx, dreamGrace)
			self.dreamEmbed(embedding, run, record)
			stopEmbedding()
			self.dreamRehearse(ctx, run, record, budget)
		}},
	}
	runDreamPhases(ctx, phases)
	// What is left of the night goes back to the reading, keeping the
	// vectors' grace for what it files.
	reading, stopReading = shareOfNight(ctx, 1)
	if deadline, hasDeadline := reading.Deadline(); hasDeadline {
		stopReading()
		reading, stopReading = context.WithDeadline(ctx, deadline.Add(-dreamGrace))
	}
	// A fault the first pass stopped on is cleared if this pass reads
	// again, so a night that recovered is not counted as stalled; if this
	// pass reads nothing, what the first said stands.
	firstStop, digestedBefore := record.LastError, record.Digested
	if strings.HasSuffix(firstStop, "the reading stops here") {
		record.LastError = ""
	}
	self.dreamDigest(reading, run, record, budget)
	stopReading()
	if record.LastError == "" && record.Digested == digestedBefore {
		record.LastError = firstStop
	}
	// Given time of its own when the night has run out: what was filed
	// tonight and has no vector cannot be found by meaning, and a run of
	// nights that each ran out before this point left a day of filing
	// unfindable.
	embedding, stopEmbedding := graceAfter(ctx, dreamGrace)
	self.dreamEmbed(embedding, run, record)
	stopEmbedding()

	// A night that stopped because the provider was out of allowance did not
	// finish its work, whichever phase it was in, and its row says so.
	limit := budget.limitReached()
	if limit != nil && record.LastError == "" {
		record.LastError = budget.whyItStopped()
	}
	finished := time.Now()
	record.FinishedAt = &finished
	record.Tokens = budget.spent
	if ctx.Err() != nil && record.LastError == "" {
		// Said as what it is. Left unwritten, the next night found this
		// one still marked as working and blamed a restart.
		record.LastError = dreamOutOfTime
	}
	// Written whatever is left of the night: the record of what it did is
	// worth more than the last minute of it.
	finishing, stopFinishing := graceAfter(ctx, time.Minute)
	defer stopFinishing()
	err := run.Database().TransactionContext(finishing, func(tx db.Transaction) error {
		if err := tx.FinishAgentDream(record); err != nil {
			return err
		}
		_, err := tx.UpdateAgent(run.Agent.ID, func(agent *models.Agent) error {
			// Not for a night the provider's limit cut short: it comes
			// back at the reset to carry on, and the six hours between
			// nights must not start before it has.
			if limit == nil {
				agent.DreamedAt = &finished
			}
			// Catching up ends by itself when the reading has caught up:
			// nothing left waiting, or nothing read tonight, which is the
			// same thing said by a night that could not.
			// A dream whose reading stopped on an error has not caught
			// up; it says so, and bootstrapping stays on for the next.
			if agent.DreamBootstrap && caughtUp(record) {
				agent.DreamBootstrap = false
				log.Noticef("agent %s has finished bootstrapping; dreaming is back to its hours", run.Agent.ID)
			}
			return nil
		})
		return err
	})
	if err != nil {
		return err
	}
	// Once the night's row is written, whether this and the nights before
	// it stopped reading is told in the feed (dream_stall.go).
	self.noteDreamStall(finishing, run)
	// The job waits for the reset and the reading goes on from the
	// documents not yet marked read. The person's window is only looked at
	// when a night is queued (dreamDue), not when it runs, so a job put back
	// past the end of the window still runs.
	if limit != nil {
		return limit
	}
	return nil
}

// dreamGrace is how long the vectors may take after the night has run
// out, and dreamOutOfTime what such a night says.
const (
	dreamGrace     = 5 * time.Minute
	dreamOutOfTime = "the night ran out of time before every phase had run; the next one carries on"
)

// dreamPhase is one phase of a night after the reading. One that asks no
// model is quick and runs on whatever is left of the night; the others
// share the time.
type dreamPhase struct {
	isWithoutModel bool
	run            func(ctx context.Context)
}

// runDreamPhases runs the phases in order, each that asks a model with an
// equal part of the night left when it starts, and each that asks none with
// a minute of grace once the night is out, so the arithmetic is never
// skipped.
func runDreamPhases(ctx context.Context, phases []dreamPhase) {
	modelPhasesLeft := 0
	for _, phase := range phases {
		if !phase.isWithoutModel {
			modelPhasesLeft++
		}
	}
	for _, phase := range phases {
		if phase.isWithoutModel {
			quick, stopQuick := graceAfter(ctx, time.Minute)
			phase.run(quick)
			stopQuick()
			continue
		}
		share, stopShare := shareOfNight(ctx, 1/float64(modelPhasesLeft))
		phase.run(share)
		stopShare()
		modelPhasesLeft--
	}
}

// dreamReadingShare is the part of the night the reading has before the
// other phases run; what they leave is read at the end.
const dreamReadingShare = 0.5

// shareOfNight is the night's context cut at a share of the time it has
// left: a night with no deadline is not cut.
func shareOfNight(ctx context.Context, share float64) (context.Context, context.CancelFunc) {
	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		return context.WithCancel(ctx)
	}
	left := time.Until(deadline)
	if left <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, time.Now().Add(time.Duration(float64(left)*share)))
}

// graceAfter is the night's own context while it has at least the grace
// left, and the grace of its own once it has not: for the work that must
// be done however the night went.
func graceAfter(ctx context.Context, grace time.Duration) (context.Context, context.CancelFunc) {
	deadline, hasDeadline := ctx.Deadline()
	if ctx.Err() == nil && (!hasDeadline || time.Until(deadline) >= grace) {
		return ctx, func() {}
	}
	return context.WithTimeout(context.WithoutCancel(ctx), grace)
}

// caughtUp says whether a finished night means there is nothing left to
// catch up on, which is when bootstrapping switches itself off.
//
// Nothing waiting, or nothing read, which is the same thing said by a
// night that had nothing to read. A night that says what went wrong is
// neither: it did not read because it could not, and the backlog it left
// is still there.
func caughtUp(record *models.AgentDream) bool {
	if record.LastError != "" {
		return false
	}
	return record.Backlog-record.Digested <= 0 || record.Digested == 0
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

// dreamOverviewSections is how many overview sections a dream embeds at
// most: a graph whose every overview was rewritten is caught up in a few
// dreams rather than one long call.
const dreamOverviewSections = 1000

// dreamEmbed gives vectors to what has none.
func (self *Agent) dreamEmbed(ctx context.Context, run *Run, record *models.AgentDream) {
	written, err := self.EmbedGraph(ctx, run.Agent, 200)
	if err != nil {
		log.Debugf("cannot embed the graph: %s", err)
	}
	record.Embedded += written
	sections, err := self.EmbedOverviewSections(ctx, run.Agent, dreamOverviewSections)
	if err != nil {
		log.Debugf("cannot embed the overview sections: %s", err)
	}
	record.Embedded += sections
	chunks, _, err := self.embedChunks(ctx, run.Agent, 0)
	if err != nil {
		log.Debugf("cannot embed what was indexed: %s", err)
	}
	record.Embedded += chunks
}
