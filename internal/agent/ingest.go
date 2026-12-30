package agent

import (
	"context"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/ingest"
	"github.com/ziyan/teanode/internal/models"
)

const (
	// ingestEvery is how often the sweep looks for sources that are due.
	ingestEvery = 15 * time.Second

	ingestLongest       = ingest.Longest
	ingestChunksPerRun  = ingest.ChunksPerRun
	ingestRecordEntries = ingest.RecordEntries
)

// queueIngestion queues the sources whose time has come.
func (self *Agent) queueIngestion(ctx context.Context, now time.Time) {
	if now.Sub(self.lastIngest) < ingestEvery {
		return
	}
	configuration := self.settings.Configuration()
	self.lastIngest = now

	// Finance sources are listed on their own: they do not wait on the
	// knowledge feature, and a backlog of document sources with more to
	// read, which the listing puts first, must not keep a sync from
	// starting.
	var due []*models.AgentKnowledgeSource
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if FeatureAllowed(configuration, "knowledge") {
			if due, err = tx.ListDueAgentSources(now, 20); err != nil {
				return err
			}
		}
		financeSources, err := tx.ListDueAgentSourcesOfKinds(now, []models.AgentKnowledgeKind{models.SourceFinance}, 20)
		if err != nil {
			return err
		}
		for _, source := range financeSources {
			isListed := false
			for _, listed := range due {
				isListed = isListed || listed.ID == source.ID
			}
			if !isListed {
				due = append(due, source)
			}
		}
		return nil
	}); err != nil {
		log.Warningf("cannot list the sources that are due: %s", err)
		return
	}
	for _, source := range due {
		if source.Specification.MailboxID != "" && !configuration.Services.IsEnabled(models.ServiceMailboxes) {
			continue
		}
		// A source that reads a device is claimed only on the instance
		// holding that device's socket. Any instance may claim any job,
		// but only one of them can reach the computer.
		if source.Instance != "" && source.Instance != self.settings.Instance {
			continue
		}
		if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
			_, err := self.Enqueue(tx, models.AgentJobIngest, source.AgentID, "", source.ID)
			return err
		}); err != nil {
			log.Warningf("cannot queue the reading of source %q: %s", source.ID, err)
		}
	}
}

// runIngest is the handler for an ingest job; its subject is the source.
func (self *Agent) runIngest(ctx context.Context, run *Run) error {
	configuration := run.Configuration()
	var source *models.AgentKnowledgeSource
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		source, err = tx.GetAgentSource(run.Agent.ID, run.Job.SubjectID)
		return err
	}); err != nil {
		return err
	}
	if source == nil || !source.Enabled {
		return nil
	}
	if source.Specification.MailboxID != "" && !configuration.Services.IsEnabled(models.ServiceMailboxes) {
		return &Deferral{Until: time.Now().Add(time.Minute), Reason: "mailbox knowledge sources are disabled"}
	}
	// A finance source is synced, not read: no passes, no sweep, nothing
	// to embed, and no wait on the knowledge feature (financejobs).
	if source.Kind == models.SourceFinance {
		return self.runFinanceSync(ctx, run, source)
	}
	if !FeatureAllowed(configuration, "knowledge") {
		return nil
	}
	if source.Kind == models.SourceRecording {
		return self.runRecordingIngest(ctx, run, source)
	}
	// A computer attached to another instance is that instance's to read,
	// which claims the job when it next asks. The source is not marked as
	// waiting for a computer that is there.
	if source.Kind == models.SourceComputer || source.Kind == models.SourceArchive {
		if self.computerNamed(source.AgentID, source.Specification.Computer) == nil {
			if instance := self.computerElsewhere(ctx, source.AgentID, source.Specification.Computer); instance != "" {
				return elsewhereDeferral(instance)
			}
		}
	}

	return self.ingestJobs().Read(ctx, self.ingestRun(run), source)
}

// nextRunOf is when a source is due again, from its own cron line.
func (self *Agent) nextRunOf(source *models.AgentKnowledgeSource, owner *models.User) time.Time {
	if strings.TrimSpace(source.Cron) == "" {
		return time.Time{}
	}
	next, err := nextCron(source.Cron, time.Now(), Location(owner))
	if err != nil {
		log.Warningf("source %q has a schedule that cannot be read: %s", source.ID, err)
		return time.Time{}
	}
	return next
}

// computerNamed is one of a person's attached computers, or the only one
// where the source did not say which.
func (self *Agent) computerNamed(agentId, name string) *attachedComputer {
	computers := self.computersFor(agentId)
	for _, candidate := range computers {
		if candidate.name == name {
			return candidate
		}
	}
	if name == "" && len(computers) == 1 {
		return computers[0]
	}
	return nil
}

// computerWait is one source waiting for a computer: since when, and when
// it last asked.
type computerWait struct {
	since, asked time.Time

	// isRequested is a source somebody asked to read now, which goes
	// before every source that was not.
	isRequested bool
}

// goesBefore says whether this wait has the computer before another.
func (self computerWait) goesBefore(other computerWait) bool {
	if self.isRequested != other.isRequested {
		return self.isRequested
	}
	return self.since.Before(other.since)
}

const (
	// computerWaitAsking is how long a waiting source keeps its place
	// after it last asked. Long enough for its job to come round the
	// queue again: a source asks for thirty seconds and then goes back
	// in line, and a computer reading pages that take minutes each was
	// never free in those thirty seconds, so at a minute the place was
	// lost before the job came back and it waited behind the sources
	// partway through a pass all day. Short enough that a source that
	// does not come back does not leave the computer standing idle long.
	computerWaitAsking = 5 * time.Minute

	// computerWaitForgotten is how long a source may go without asking
	// before its place is forgotten, and it waits from the start again.
	computerWaitForgotten = 30 * time.Minute
)

// computerTurn is the answer to a source asking for a computer.
type computerTurn struct {
	// isFree is whether it has the computer now.
	isFree bool

	// other is the source that has it, or that goes first, and isReading
	// whether that one has it now rather than having waited longer.
	other     string
	isReading bool
}

// claimComputer gives this source the computer, or says which source has
// it or goes first.
//
// The one that has waited longest goes first. Taking turns by who asked
// first after the computer came free let a source partway through a pass,
// which asks again within seconds, have the computer every time, while one
// starting a pass asked every few minutes and waited behind them all
// evening.
//
// A source asked to read now (requestedAt set) goes ahead of every source
// that was not, though never ahead of the one reading now; two that were
// go in the order they were asked.
func (self *Agent) claimComputer(computer, sourceId string, requestedAt *time.Time) computerTurn {
	return self.claimComputerAt(computer, sourceId, time.Now(), requestedAt)
}

func (self *Agent) claimComputerAt(computer, sourceId string, now time.Time, requestedAt *time.Time) computerTurn {
	self.readingMutex.Lock()
	defer self.readingMutex.Unlock()
	if self.computersBusy == nil {
		self.computersBusy = map[string]string{}
	}
	if self.computersWanted == nil {
		self.computersWanted = map[string]map[string]computerWait{}
	}
	waiting := self.computersWanted[computer]
	if waiting == nil {
		waiting = map[string]computerWait{}
		self.computersWanted[computer] = waiting
	}
	mine, found := waiting[sourceId]
	if !found || now.Sub(mine.asked) > computerWaitForgotten {
		mine.since = now
	}
	mine.isRequested = requestedAt != nil
	if mine.isRequested {
		mine.since = *requestedAt
	}
	mine.asked = now
	waiting[sourceId] = mine

	if other, busy := self.computersBusy[computer]; busy && other != sourceId {
		return computerTurn{other: other, isReading: true}
	}
	for other, wait := range waiting {
		if other != sourceId && now.Sub(wait.asked) <= computerWaitAsking && wait.goesBefore(mine) {
			return computerTurn{other: other}
		}
	}
	self.computersBusy[computer] = sourceId
	delete(waiting, sourceId)
	return computerTurn{isFree: true}
}

func (self *Agent) releaseComputer(computer, sourceId string) {
	self.readingMutex.Lock()
	defer self.readingMutex.Unlock()
	if self.computersBusy[computer] == sourceId {
		delete(self.computersBusy, computer)
	}
}

// ownAddresses is every address that is the person: the card that is them
// says so, and their account's own address besides.
func (self *Agent) ownAddresses(ctx context.Context, owner *models.User) map[string]bool {
	addresses := map[string]bool{}
	if owner == nil {
		return addresses
	}
	if owner.Email != "" {
		addresses[strings.ToLower(owner.Email)] = true
	}
	if owner.ContactID == "" {
		return addresses
	}
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		contact, err := self.contactOf(tx, owner)
		if err != nil || contact == nil {
			return err
		}
		for _, address := range contact.Emails {
			addresses[strings.ToLower(strings.TrimSpace(address))] = true
		}
		return nil
	}); err != nil {
		log.Debugf("cannot read the addresses of %q: %s", owner.Username, err)
	}
	return addresses
}
