// Package agent is a person's agent: the worker that does its processing
// with nobody present, and — in later milestones — the conversation it
// holds with the person and the tools it reaches everything through.
//
// It knows mail and the database; it knows nothing about HTTP. Everything
// it does for a person is measured against the person and recorded with
// the source beside it. Nothing here is constructed while the agent is off:
// the server passes a nil registry and builds no worker.
package agent

import (
	"context"
	"fmt"
	"github.com/ziyan/teanode/internal/agent/tools"
	_ "github.com/ziyan/teanode/internal/agent/tools/all"
	"github.com/ziyan/teanode/internal/call"
	"sync"
	"sync/atomic"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/browser"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance/rates"
	"github.com/ziyan/teanode/internal/journal"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/mailer"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/mx"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/periodic"

	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

var log = logging.MustGetLogger("agent")

// Settings is what the agent needs.
type Settings struct {
	Database db.Database
	Storage  storage.Storage
	Registry *llm.Registry

	// Exchange runs the rules that wait for an insight, and climbs the
	// out-of-office ladder for the agent. Nil in tests that have no mail
	// path.
	Exchange mx.Exchange

	// Mailer composes and sends what the agent writes. Set after the
	// mailer exists, which is after the worker does; nil until then.
	Mailer mailer.Mailer

	// Configuration is read at the start of every tick, so an operator's
	// change to a limit or a feature applies without a restart.
	Configuration func() *config.Configuration

	// UpdateConfiguration changes the stored configuration, as the
	// configuration store's Update does. The daily check of model prices
	// against the provider's bill sets prices through it. Nil in tests
	// that never change a price, which then cannot.
	UpdateConfiguration func(change func(*config.Configuration) error) error

	// Instance names this server instance on the jobs it claims.
	Instance string

	// Presence is who has a dashboard or the app open. The server hands the
	// same one to the chat hub, which has no agent to ask; nil makes the
	// agent its own, as tests do.
	Presence *Presence

	// Phones sends a notification to a person's phones. The server hands the
	// chat hub the same one; nil makes the agent its own, as tests do.
	Phones *PhoneNotifier

	// ChatEvents is where the events of a chat go when the agent has one to
	// tell: its answer posted in a chat, its typing. It is the chat hub,
	// which exists whether or not an agent does. Nil in tests that have no
	// chats.
	ChatEvents ChatPublisher

	// CallRecorder keeps the microphones of the people on a call who agreed
	// to its transcript, on the instance whose media server holds the call;
	// nil when calls are off.
	CallRecorder *call.Recorder

	// Tick is how often the worker looks for work. Zero means five seconds.
	Tick time.Duration

	// JobClaimRenewedEvery is how often a job that renews its claim does so
	// (see isJobClaimRenewed). Zero means a minute.
	JobClaimRenewedEvery time.Duration
}

// Agent is the worker and, for the rest of the server, the way to hand it
// work.
type Agent struct {
	settings *Settings

	// promptSnapshots are what each recent conversation's prompt read of
	// the person, by conversation id (personSnapshot).
	promptSnapshots sync.Map

	ctx       context.Context
	cancel    context.CancelFunc
	waitGroup sync.WaitGroup

	// feedPictures is the fetching of cards' pictures under way.
	feedPictures sync.WaitGroup

	// describedHeads is which checkout heads this process has already
	// asked a model to describe, by source id and head. A describe whose
	// answer files nothing leaves no mark on the page, and the profile
	// entry rides on every page of a pass, so one such answer was asked
	// again on every page of the pass: a hundred calls in ten minutes
	// with a model that answered empty. Asked once a head per process;
	// a restart asks again, which is the retry.
	describedHeads sync.Map
	worker         periodic.Periodic

	// exchangeRates converts the amounts budgets are measured in: the
	// process's shared fetcher unless a test hands in one over a fake
	// central bank (exchangeRateFetcher).
	exchangeRates *rates.Fetcher

	handlersMutex sync.RWMutex
	handlers      map[models.AgentJobKind]Handler

	// claimMutex keeps two passes that claim jobs, the tick and a wake, from
	// each counting the same free slots.
	claimMutex sync.Mutex

	// slots bounds how many runs execute at once on this instance.
	slots chan struct{}

	// catalog is every tool; runs are the Ask turns in flight, and latest
	// the newest turn of each conversation, which the next one waits for.
	catalog   *Catalog
	runsMutex sync.Mutex
	runs      map[string]*AskRun
	latest    map[string]*AskRun

	// operations makes the API as a person, for runs nobody started from
	// a request; lastScavenge is when old rows were last swept.
	operations                           OperationsFactory
	lastScavenge                         time.Time
	lastRecordingSummaryId               string
	lastRecordingMediaId                 string
	lastRecordingReferenceReconciliation time.Time
	lastDescribe                         time.Time
	lastQuietCompaction                  time.Time
	lastPriceCheck                       time.Time
	lastStorageSample                    time.Time
	lastPlaceNaming                      time.Time
	lastRemember                         time.Time
	lastIngest                           time.Time
	lastDream                            time.Time
	lastSpeak                            time.Time
	tripLooks                            map[string]*tripLook
	tripLooksMutex                       sync.Mutex
	lastWatch                            time.Time
	lastFollowUpSweep                    time.Time
	lastFollowUpBackfill                 time.Time
	lastLocationJournal                  time.Time
	lastPhotoReading                     time.Time
	lastPhotoDocumentBackfill            time.Time
	photoDocumentBackfills               map[string]*photoDocumentBackfillProgress
	lastJournalRefresh                   time.Time
	lastJournalEveningQuestion           time.Time
	lastVoiceMessageSweep                time.Time
	lastVoiceMessageHold                 time.Time
	lastCatchUpSweep                     time.Time

	// journalWeather asks the weather service for a day's weather: Open-Meteo,
	// through the server's safe outbound client. A test hands in its own.
	journalWeather journal.WeatherFetcher

	// watchesQueuedAt is when a look was last queued for each person's
	// watch, by agent and skill/watch; see queueWatching.
	watchMutex      sync.Mutex
	watchesQueuedAt map[string]time.Time

	// watchJudgements are the judgements of the commands watches run, by
	// the call as the judge saw it; see judgedWatchCall.
	watchJudgements map[string]string
	lastEvaluate    time.Time
	describing      atomic.Bool
	checkingPrices  atomic.Bool
	samplingStorage atomic.Bool
	namingPlaces    atomic.Bool

	// compactingQuietly is set while the sweep of quiet conversations
	// compacts them, so that a slow one is not begun twice.
	compactingQuietly atomic.Bool

	// transcribingVoiceMessages is set while the sweep is writing the words
	// of voice messages, so that a slow provider is not asked by two sweeps.
	transcribingVoiceMessages atomic.Bool

	// hasTriedVoiceMessages is set once this instance has tried the voice
	// messages that were waiting, or found none: until then the sweep does
	// not give up on one for its age, because after a restart nothing
	// remembers that the provider was held.
	hasTriedVoiceMessages atomic.Bool

	// fillingPhotoVectors is set while photo vectors are being made beside
	// the tick.
	fillingPhotoVectors atomic.Bool

	// refreshingJournals is set while the journals' numbers are brought up
	// to date in the background.
	refreshingJournals atomic.Bool

	// presence is who has a dashboard open; see presence.go.
	presence *Presence

	// phones is what sends notifications to the person's phones.
	phones *PhoneNotifier

	// connections are the sessions with connected servers, per server and
	// person.
	connectionsMutex sync.Mutex
	connections      map[string]*connectedServer

	// skills are the installed skills read as tools, kept because they
	// belong to the server and change only when one is installed.
	skills skillCatalog

	// tabs are the browser tabs people attached; contextsOpen counts the
	// headless browser contexts in use under the operator's cap.
	tabsMutex sync.Mutex
	tabs      map[string]*attachedTab
	// filledByAgent is what the agent's sign-ins put into each person's
	// browser, by agent: kept across the browser's connections, so that a
	// connection that drops and comes back is not a way to unlock a page.
	filledByAgent map[string]*browser.FilledValues
	// tabsConnected is closed, and made anew, each time a browser
	// connects, for whoever waits on one coming back.
	tabsConnected chan struct{}
	// tabRooms are the people watching their browser from the dashboard,
	// and who holds each person's tab (tab_viewer.go).
	tabRooms map[string]*tabRoom

	// computersBusy is which source each attached computer is reading
	// for right now, by computer name. One at a time: two big scans at
	// once on one laptop took it down every hundred seconds.
	readingMutex  sync.Mutex
	computersBusy map[string]string

	// computersWanted is, for each computer, the sources waiting for it
	// and since when, so the one that has waited longest has it next.
	computersWanted map[string]map[string]computerWait
	// feeds are the subscribers to each conversation's events, by
	// conversation; the relay queue is what this instance's runs emitted
	// and the others have not heard yet.
	feedsMutex sync.Mutex
	feeds      map[string]map[int]chan Event
	nextFeed   int
	relayMutex sync.Mutex
	relaying   bool
	relayQueue []Event
	relayWake  chan struct{}
	// foreignRuns are the runs heard of through the feed that other
	// instances run, by run id.
	foreignMutex sync.Mutex
	foreignRuns  map[string]*foreignRun

	// computers are the computers people attached with `teanode computer`.
	computersMutex sync.Mutex
	computers      map[string]map[string]*attachedComputer

	// teamReports is what each computer last said of its coding sessions,
	// teamWork the open work of each repository, both by agent, and
	// tendingTeams says the tick's look at them is under way.
	teamMutex     sync.Mutex
	teamReports   map[string]*keptTeamReport
	teamWork      map[string]*keptTeamWork
	tendingTeams  atomic.Bool
	lastLeadLook  time.Time
	lastWatchLook time.Time
	// computerSamples is the last hour of each computer's processor, by the
	// keys of teamReports, teamWorkRefreshedAt when the work of an agent's
	// projects was last read behind a page, both under teamMutex, and
	// lastProjectSamples when an agent's projects were last noted, which only
	// the tick touches.
	computerSamples     map[string][]*ComputerSample
	teamWorkRefreshedAt map[string]time.Time
	lastProjectSamples  map[string]time.Time

	// assignMutex is held while work is typed into sessions, so that no line is
	// typed twice.
	assignMutex sync.Mutex

	// The background commands and work that ended and have a turn still
	// to come, by id, and what each conversation has waiting to wake it.
	// How many turns they have woken since the person last wrote is on
	// the conversation's row, where every instance reads it.
	//
	// The same lock holds the cancel of each piece of background work
	// running on this instance, by id, for a stop; and lastBackgroundSweep
	// is when lost background work was last looked for.
	backgroundMutex    sync.Mutex
	backgroundInFlight map[string]bool
	// wakeGather is backgroundWakeGather, but for a test that wakes often.
	wakeGather          time.Duration
	backgroundWakes     map[string]*backgroundWake
	runningWork         map[string]context.CancelCauseFunc
	lastBackgroundSweep time.Time
	// lastSkillShareSweep is when the calls of shared skills that waited
	// out their day were last looked for.
	lastSkillShareSweep time.Time
	// herdrTold is when each herdr question was told to the person's
	// phones, by computer, pane and fingerprint, so a question said again
	// after a reconnect is told once. Under the background lock.
	herdrTold map[string]time.Time

	contextsMutex sync.Mutex
	contextsOpen  int
}

// Catalog is every tool the server knows.
func (self *Agent) Catalog() *Catalog {
	return self.catalog
}

// PlanUsage is what the named provider's plan last said of its allowance, or
// nil for a provider paid by the token, or one whose plan has never answered.
func (self *Agent) PlanUsage(provider string) *llm.PlanUsage {
	return self.settings.Registry.PlanUsage(provider)
}

// ReportedContextLengths is the window each model of the named provider was
// last listed with, from what the registry kept; see
// llm.Registry.ReportedContextLengths.
func (self *Agent) ReportedContextLengths(provider string) map[string]int {
	return self.settings.Registry.ReportedContextLengths(provider)
}

// Handler runs one kind of job. It returns nil when the job is done, a
// Deferral to wait for a budget, or an error to retry.
type Handler func(ctx context.Context, run *Run) error

// Run is one job with what every handler needs resolved: the agent, its
// owner, and the mailbox the job is about.
type Run struct {
	Job     *models.AgentJob
	Agent   *models.Agent
	Owner   *models.User
	Mailbox *models.Mailbox
	Source  *models.AgentMailbox

	// Now is the moment the tick that claimed the job ran as of, so that a
	// hold or a deferral is judged against the same clock that claimed it.
	Now time.Time

	// Subject is what a run no job queued is about -- the message a draft
	// answers, the conversation being titled or compacted -- so that its
	// transcript names it as a job's would.
	Subject string

	settings *Settings
}

// Database is the run's database.
func (self *Run) Database() db.Database { return self.settings.Database }

// Storage is the run's message store.
func (self *Run) Storage() storage.Storage { return self.settings.Storage }

// Registry is the run's models.
func (self *Run) Registry() *llm.Registry { return self.settings.Registry }

// Configuration is the operator's configuration as of this tick.
func (self *Run) Configuration() *config.Configuration { return self.settings.Configuration() }

// New builds the agent. Register handlers, then Start.
func New(settings *Settings) *Agent {
	if settings.Tick <= 0 {
		settings.Tick = 5 * time.Second
	}
	if settings.JobClaimRenewedEvery <= 0 {
		settings.JobClaimRenewedEvery = time.Minute
	}
	self := &Agent{settings: settings, handlers: map[models.AgentJobKind]Handler{}, presence: settings.Presence, wakeGather: backgroundWakeGather}
	self.journalWeather = journal.NewWeatherFetcher(nil, journal.DefaultWeatherURLs)
	if self.presence == nil {
		self.presence = NewPresence()
	}
	self.ctx, self.cancel = context.WithCancel(context.Background())
	if self.phones = settings.Phones; self.phones == nil {
		self.phones = NewPhoneNotifier(&PhoneNotifierSettings{
			Database:      settings.Database,
			Configuration: settings.Configuration,
			Context:       self.ctx,
			WaitGroup:     &self.waitGroup,
		})
	}
	self.slots = make(chan struct{}, config.WorkerConcurrency)
	self.Register(models.AgentJobNoop, func(ctx context.Context, run *Run) error {
		log.Debugf("noop job %s ran for agent %s", run.Job.ID, run.Agent.ID)
		return nil
	})
	self.Register(models.AgentJobTriage, self.runTriage)
	self.Register(models.AgentJobAnswerLater, self.runAnswerLater)
	self.Register(models.AgentJobBackfill, self.runBackfill)
	self.Register(models.AgentJobSummarize, self.runSummarize)
	self.Register(models.AgentJobReply, self.runReply)
	self.Register(models.AgentJobSend, self.runSend)
	self.Register(models.AgentJobEmbed, self.runEmbed)
	self.Register(models.AgentJobGoal, self.runGoal)
	self.Register(models.AgentJobResearch, self.runResearch)
	self.Register(models.AgentJobExtract, self.runExtract)
	self.Register(models.AgentJobRemember, self.runRemember)
	self.Register(models.AgentJobIngest, self.runIngest)
	self.Register(models.AgentJobRecording, self.runRecording)
	self.Register(models.AgentJobRecordingSummary, self.runRecordingSummary)
	self.Register(models.AgentJobRecordingTerms, self.runRecordingTerms)
	self.Register(models.AgentJobRecordingKnowledge, self.runRecordingKnowledge)
	self.Register(models.AgentJobDream, self.runDream)
	self.Register(models.AgentJobSpeakFirst, self.runSpeakFirst)
	self.Register(models.AgentJobEvaluate, self.runEvaluation)
	self.Register(models.AgentJobBackground, self.runBackgroundWork)
	self.Register(models.AgentJobAlert, self.runAlert)
	self.Register(models.AgentJobCategorize, self.runCategorize)
	self.Register(models.AgentJobStatementImport, self.runStatementImport)
	self.Register(models.AgentJobReadReceipt, self.runReadReceipt)
	self.Register(models.AgentJobMatchShopping, self.runMatchShopping)
	self.Register(models.AgentJobShoppingPicture, self.runShoppingPicture)
	self.Register(models.AgentJobDescribePhoto, self.runDescribePhoto)
	self.Register(models.AgentJobTranscribePhotoDocument, self.runTranscribePhotoDocument)
	self.Register(models.AgentJobTaxDocument, self.runReadTaxDocument)
	self.Register(models.AgentJobStatementPhoto, self.runReadStatementPhoto)
	self.Register(models.AgentJobTaxMail, self.runTaxMail)
	self.Register(models.AgentJobWatch, self.runWatch)
	self.Register(models.AgentJobFollowUpSweep, self.runFollowUpSweep)
	self.Register(models.AgentJobJournal, self.runJournal)
	self.catalog = FullCatalog()
	return self
}

// FullCatalog is every tool the agent can be given, before permissions and
// policy narrow it: what the worker runs with, and what the operator's
// tool policy lists.
func FullCatalog() *Catalog {
	return tools.Build()
}

// OperationsFor is what a run outside a request may do as the person.
func (self *Agent) OperationsFor(ctx context.Context, owner *models.User) (Operations, error) {
	if self.operations == nil {
		return nil, fmt.Errorf("agent: no way to act as the person")
	}
	return self.operations(ctx, owner)
}

// SetMailer hands the worker the mailer, once there is one.
func (self *Agent) SetMailer(sender mailer.Mailer) {
	self.settings.Mailer = sender
}

// Register sets the handler for a kind of job.
func (self *Agent) Register(kind models.AgentJobKind, handler Handler) {
	self.handlersMutex.Lock()
	defer self.handlersMutex.Unlock()
	self.handlers[kind] = handler
}

// Start begins claiming work.
func (self *Agent) Start() {
	// The vector indexes before anything else writes a vector. Building
	// one over a corpus that has already arrived wants more memory than a
	// small server has; maintaining one as the rows come in costs a tenth
	// of a millisecond each. So the order matters, and this is where it
	// is settled.
	//
	// One instance builds them: an index built twice at once costs the
	// memory twice, and the instance that finds another building leaves it
	// to that one.
	if isBuilding, err := self.settings.Database.WhileLocked(self.ctx, db.LockKey("vector-indexes"), self.EnsureVectorIndexes); err != nil {
		log.Warningf("cannot build the vector indexes: %s", err)
	} else if !isBuilding {
		log.Noticef("another instance is building the vector indexes")
	}
	// What this instance held when it last stopped is not running now.
	// Left to the stale-claim rule it would sit a quarter of an hour,
	// which every deployment paid: two reading passes stood still while
	// their sources showed "reading".
	if err := self.settings.Database.TransactionContext(self.ctx, func(tx db.Transaction) error {
		released, err := tx.ReleaseAgentJobsClaimedBy(self.settings.Instance)
		if released > 0 {
			log.Noticef("put back %d job(s) this instance held before it restarted", released)
		}
		return err
	}); err != nil {
		log.Warningf("cannot put back the jobs held before the restart: %s", err)
	}
	self.worker = periodic.New(self.ctx, &self.waitGroup, self.tick, &periodic.Settings{
		Interval: self.settings.Tick,
		Name:     "agent:worker",
	})
	self.worker.Start()
	self.startFeed()
	self.startPhonePushes()
}

// Stop ends the worker and waits for the runs in flight. A turn a person is
// reading gets stopGrace first to give its answer, so that a deploy does not
// cut it off; whatever is left is cancelled then.
func (self *Agent) Stop() {
	self.waitForInteractiveTurns(stopGrace)
	self.cancel()
	if self.worker != nil {
		self.worker.Stop()
	}
	self.waitGroup.Wait()
}

// Enqueue adds a job inside the caller's transaction. A job for the same
// agent, kind and subject that is already queued or running is returned
// instead of a second one.
func (self *Agent) Enqueue(tx db.Transaction, kind models.AgentJobKind, agentId, mailboxId, subjectId string) (*models.AgentJob, error) {
	return tx.EnqueueAgentJob(&models.AgentJob{AgentID: agentId, MailboxID: mailboxId, Kind: kind, SubjectID: subjectId})
}

// OnMailboxDelivery is the delivery hook: a message has just been placed in
// a mailbox, inside the delivery transaction. If the mailbox is a granted
// source of an active agent, the processing jobs are queued in the same
// transaction — and nothing else happens here, because a model call inside
// the SMTP transaction would be a model outage bouncing mail.
func (self *Agent) OnMailboxDelivery(tx db.Transaction, mailbox *models.Mailbox, item *models.MailboxItem, mail *models.Mail) {
	if !self.settings.Configuration().Services.IsEnabled(models.ServiceMailboxes) || mailbox == nil || mailbox.Agent == nil || !mailbox.Agent.Granted {
		return
	}
	configuration := self.settings.Configuration()
	if !configuration.Agent.Enabled {
		return
	}
	agent, err := tx.GetAgentByUser(mailbox.UserID)
	if err != nil {
		log.Warningf("cannot find the agent for mailbox %q: %s", mailbox.ID, err)
		return
	}
	if !agent.Active() {
		return
	}
	self.noteMailForGoals(tx, agent, mailbox, item, mail)
	source := mailbox.Agent
	if source.Triage != nil && source.Triage.Enabled && configuration.Agent.FeatureOn("triage") {
		if _, err := self.Enqueue(tx, models.AgentJobTriage, agent.ID, mailbox.ID, mail.ID); err != nil {
			log.Warningf("cannot queue triage for message %q: %s", mail.ID, err)
		}
	}
	if source.Summaries != nil && source.Summaries.Enabled && configuration.Agent.FeatureOn("summaries") {
		// A conversation is summarized unasked once it is long enough to
		// need it; a shorter one waits to be opened.
		threadId := mail.ThreadID
		if threadId == "" {
			threadId = mail.ID
		}
		minimum := MinimumMessages(source)
		items, err := tx.ListItems("", &db.ItemOptions{MailboxID: mailbox.ID, ThreadID: threadId, Limit: summaryThreadLimit})
		if err != nil {
			log.Warningf("cannot count the conversation of message %q: %s", mail.ID, err)
		} else if CountMessages(items) >= minimum {
			if _, err := self.Enqueue(tx, models.AgentJobSummarize, agent.ID, mailbox.ID, threadId); err != nil {
				log.Warningf("cannot queue a summary for conversation %q: %s", threadId, err)
			}
		}
	}
	if source.Search && configuration.Agent.FeatureOn("search") && configuration.Agent.Models.Embedding != "" {
		if _, err := self.Enqueue(tx, models.AgentJobEmbed, agent.ID, mailbox.ID, mail.ID); err != nil {
			log.Warningf("cannot queue embedding for message %q: %s", mail.ID, err)
		}
	}
}

// Tick releases stale claims, claims what is due, and runs it. The worker
// calls it on its interval; a test calls it by hand.
func (self *Agent) Tick(ctx context.Context) error {
	return self.tickAt(ctx, time.Now())
}

// TickAt is Tick as of a moment, for a test that cannot wait for a hold to
// end.
func (self *Agent) TickAt(ctx context.Context, now time.Time) error {
	return self.tickAt(ctx, now)
}

// Wait blocks until every run in flight has finished. For tests and for
// Stop.
func (self *Agent) Wait() {
	self.waitGroup.Wait()
}

// tick releases stale claims, claims what is due, and runs it.
func (self *Agent) tick(ctx context.Context) error {
	return self.tickAt(ctx, time.Now())
}

func (self *Agent) tickAt(ctx context.Context, now time.Time) error {
	configuration := self.settings.Configuration()
	self.reconcileRecordingReferences(ctx, now)
	// Places are named whether or not the agent is on: they are the
	// person's, and naming them asks a provider, not a model.
	self.namePlacesInBackground(ctx, now)
	self.sweepVoiceMessages(ctx, now)
	// The storage sample and its warning are the operator's, and need no model.
	self.sampleStorageInBackground(ctx, now)
	if !configuration.Agent.Enabled {
		return nil
	}
	self.resumeCutTurnsOnce(ctx)
	// Queueing first, and whether or not there is a slot free.
	//
	// These write rows; they do not take a slot. Returning early when
	// every slot was busy meant a worker with a long backlog stopped
	// noticing that anything else was due at all -- no conversation was
	// filed, no goal took its turn and no night happened for as long as the
	// backlog lasted, which on a first ingest is days. The queue is what
	// decides the order; a full queue is not a reason to stop looking.
	if err := self.dueGoals(ctx, now); err != nil {
		log.Warningf("cannot queue the goals that are due: %s", err)
	}
	self.surfaceGoals(ctx)
	self.postWaitingFiles(ctx)
	self.scavenge(ctx, now)
	self.describeInBackground(ctx, now)
	self.compactQuietConversationsInBackground(ctx, now)
	self.checkPricesInBackground(ctx, now)
	self.queueRemembering(ctx, now)
	self.queueIngestion(ctx, now)
	self.queueRecordings(ctx)
	self.queueRecordingSummaries(ctx)
	self.queueRecordingSpeakerCuration(ctx)
	self.queueRecordingKnowledgeSync(ctx)
	self.queueDreaming(ctx, now)
	self.queueSpeakingFirst(ctx, now)
	self.queueWatching(ctx, now)
	self.queueFollowUpSweeps(ctx, now)
	self.queueFollowUpBackfills(ctx, now)
	self.queueLocationJournals(ctx, now)
	self.queuePhotoReading(ctx, now)
	self.queueCatchUp(ctx, now)
	self.queuePhotoDocumentBackfills(ctx, now)
	self.refreshJournals(ctx, now)
	self.askJournalEveningQuestions(ctx, now)
	self.tendCodingTeams(ctx, now)
	self.queueEvaluating(ctx, now)
	self.sweepBackgroundWork(ctx, now)
	self.sweepSkillShareCalls(ctx, now)
	self.sweepBrowsers()
	self.sweepSessions()

	return self.claimJobs(ctx, now)
}

// claimJobs takes the jobs that are due, up to the slots that are free, and
// starts them.
func (self *Agent) claimJobs(ctx context.Context, now time.Time) error {
	configuration := self.settings.Configuration()
	self.claimMutex.Lock()
	defer self.claimMutex.Unlock()
	free := cap(self.slots) - len(self.slots)
	if free <= 0 {
		return nil
	}
	var jobs []*models.AgentJob
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		// The night has its own bound (see jobTimeout): released at the
		// general fifteen minutes it was started a second time beside
		// itself.
		if released, err := tx.ReleaseStaleAgentJobsOfKind(models.AgentJobDream, now.Add(-jobClaimLifetime(models.AgentJobDream))); err != nil {
			log.Warningf("cannot put back a dream that died: %s", err)
		} else if released > 0 {
			log.Noticef("put back %d dream(s) that died", released)
		}
		if released, err := tx.ReleaseStaleAgentJobsOfKind(models.AgentJobIngest, now.Add(-jobClaimLifetime(models.AgentJobIngest))); err != nil {
			log.Warningf("cannot put back an ingest that died: %s", err)
		} else if released > 0 {
			log.Noticef("put back %d ingest(s) that died", released)
		}
		if _, err := tx.ReleaseStaleAgentJobsOfKind(models.AgentJobRecording, now.Add(-jobClaimLifetime(models.AgentJobRecording))); err != nil {
			return err
		}
		if released, err := tx.ReleaseStaleAgentJobsOfKind(models.AgentJobBackground, now.Add(-jobClaimLifetime(models.AgentJobBackground))); err != nil {
			log.Warningf("cannot put back background work that died: %s", err)
		} else if released > 0 {
			log.Noticef("put back %d piece(s) of background work that died", released)
		}
		if released, err := tx.ReleaseStaleAgentJobs(now.Add(-jobClaimLifetime(models.AgentJobNoop))); err != nil {
			return err
		} else if released > 0 {
			log.Warningf("put back %d job(s) whose instance never finished them", released)
		}
		// One slot is kept from the long reading, for whatever a person
		// is waiting on: a turn, a triage, a check they asked for.
		claimed, err := tx.ClaimAgentJobsKeepingRoom(self.settings.Instance, free, max(cap(self.slots)-1, 1), now, !configuration.Services.IsEnabled(models.ServiceMailboxes))
		jobs = claimed
		return err
	}); err != nil {
		return errorprefix.Errorf("agent: claiming agent jobs: %w", err)
	}
	for _, job := range jobs {
		self.slots <- struct{}{}
		self.waitGroup.Add(1)
		go func(job *models.AgentJob) {
			defer deferutil.Recover()
			defer self.waitGroup.Done()
			defer func() { <-self.slots }()
			self.execute(job, now)
		}(job)
	}
	return nil
}

// claimSoon claims what is due without waiting for the next tick, for a job
// that has just been made due: a piece of a recording waiting for the piece
// before it should start when that one is published, not up to a tick later.
func (self *Agent) claimSoon() {
	if self.ctx == nil || self.ctx.Err() != nil || !self.settings.Configuration().Agent.Enabled {
		return
	}
	self.waitGroup.Add(1)
	go func() {
		defer deferutil.Recover()
		defer self.waitGroup.Done()
		if err := self.claimJobs(self.ctx, time.Now()); err != nil && self.ctx.Err() == nil {
			log.Warningf("cannot claim the jobs that just became due: %s", err)
		}
	}()
}

// Deferral is what a handler returns when a run must wait — for a budget,
// for a hold window — rather than fail.
type Deferral struct {
	Until  time.Time
	Reason string
}

func (self *Deferral) Error() string {
	return fmt.Sprintf("deferred until %s: %s", self.Until.Format(time.RFC3339), self.Reason)
}

// keepJobClaimed renews the claim of a job each time so long has passed, until
// its context ends, so that the job is not taken for a lost one.
func (self *Agent) keepJobClaimed(ctx context.Context, job *models.AgentJob, every time.Duration) {
	defer deferutil.Recover()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := deferutil.Protect(func() error {
			return self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
				_, err := tx.RenewAgentJobClaim(job.ID, job.ClaimID, time.Now())
				return err
			})
		}); err != nil && ctx.Err() == nil {
			log.Warningf("cannot renew the claim on %s job %s: %s", job.Kind, job.ID, err)
		}
	}
}

// execute runs one claimed job and records how it ended.
func (self *Agent) execute(job *models.AgentJob, now time.Time) {
	startedAt := time.Now()
	var ctx context.Context
	var cancel context.CancelFunc
	if jobHasNoDeadline(job.Kind) {
		ctx, cancel = context.WithCancel(self.ctx)
	} else {
		ctx, cancel = context.WithTimeout(self.ctx, jobTimeout(job.Kind))
	}
	defer cancel()
	if isJobClaimRenewed(job.Kind) {
		// Until the work returns, which may be after its deadline.
		working, stopRenewing := context.WithCancel(self.ctx)
		defer stopRenewing()
		go self.keepJobClaimed(working, job, self.settings.JobClaimRenewedEvery)
	}

	run, err := self.resolve(ctx, job)
	if job.MailboxID != "" && !self.settings.Configuration().Services.IsEnabled(models.ServiceMailboxes) {
		err = &Deferral{Until: time.Now().Add(time.Minute), Reason: "mailboxes are disabled"}
	}
	if run != nil {
		run.Now = now
	}
	if err == nil {
		handler := self.handlerFor(job.Kind)
		if handler == nil {
			err = errorprefix.Errorf("agent: no handler for a %s job", job.Kind)
		} else {
			err = handler(ctx, run)
		}
	}

	outcome := outcomeForJob(job, err, now.Add(time.Since(startedAt)))
	if outcome.JobStatus == models.AgentJobDead {
		log.Errorf("%s job %s gave up after %d failures: %s", job.Kind, job.ID, outcome.FailureCount, outcome.ErrorMessage)
	} else if _, isLimit := llm.LimitOf(err); isLimit && outcome.FailureCount == job.FailureCount {
		// Info, not Notice: every job waiting on the same provider reports
		// it, and the registry already said once that the provider is held.
		log.Infof("%s job %s waits until %s for a provider's allowance: %s", job.Kind, job.ID, outcome.NotBefore.UTC().Format(time.RFC3339), outcome.ErrorMessage)
	} else if err != nil && !isQuietDeferral(err) {
		log.Noticef("%s job %s returned to the queue after %d failures: %s", job.Kind, job.ID, outcome.FailureCount, outcome.ErrorMessage)
	}
	completionContext, cancelCompletion := context.WithTimeout(context.WithoutCancel(ctx), jobCompletionTimeout)
	defer cancelCompletion()
	if err := self.settings.Database.TransactionContext(completionContext, func(transaction db.Transaction) error {
		hasFinished, err := transaction.FinishAgentJob(job.ID, job.ClaimID, outcome)
		if err == nil && !hasFinished {
			log.Noticef("ignored completion of an expired claim for job %s", job.ID)
		}
		return err
	}); err != nil {
		log.Errorf("cannot record how job %s ended: %s", job.ID, err)
	}

}

// handlerFor is what runs a kind of job, or nil.
func (self *Agent) handlerFor(kind models.AgentJobKind) Handler {
	self.handlersMutex.RLock()
	defer self.handlersMutex.RUnlock()
	return self.handlers[kind]
}

// resolve loads what every handler needs. A job whose agent has been turned
// off or whose source has been revoked since it was queued is done with
// nothing to do, not an error.
func (self *Agent) resolve(ctx context.Context, job *models.AgentJob) (*Run, error) {
	run := &Run{Job: job, settings: self.settings}
	err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		agent, err := tx.GetAgent(job.AgentID)
		if err != nil {
			return err
		}
		if agent == nil {
			return errorprefix.Errorf("agent: agent %s no longer exists", job.AgentID)
		}
		run.Agent = agent
		if run.Owner, err = tx.GetUser(agent.UserID); err != nil {
			return err
		}
		if job.MailboxID != "" {
			if run.Mailbox, err = tx.GetMailbox(job.MailboxID); err != nil {
				return err
			}
			if run.Mailbox != nil {
				run.Source = run.Mailbox.Agent
			}
		}
		return nil
	})
	return run, err
}

// CountMessages is how many messages a set of items is, which is not how
// many items it is: one message can be filed twice.
//
// A message somebody sends to themselves is the plain case -- a copy in
// Sent and a copy in the Inbox, one message, two items -- and so is a
// message filed in two folders by two rules. Anything asking "is this a
// conversation yet" has to count messages, or a note to oneself is two.
func CountMessages(items []*models.MailboxItem) int {
	seen := map[string]bool{}
	for _, item := range items {
		seen[item.MailID] = true
	}
	return len(seen)
}

// scavenge sweeps what retention says is old, once an hour: run
// transcripts, corrections, finished jobs, and replies that are over.
func (self *Agent) scavenge(ctx context.Context, now time.Time) {
	if now.Sub(self.lastScavenge) < time.Hour {
		return
	}
	self.lastScavenge = now
	runs := config.AgentRunRetention
	corrections := config.AgentCorrectionRetention
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		// Once an hour for the whole server, not once an hour for each
		// instance: the sweep deletes uploads from storage, which two
		// instances at once would do twice.
		isFree, err := takeSweep(tx, "scavenge", time.Hour, now)
		if err != nil || !isFree {
			// Another instance swept lately: look again in a few minutes
			// rather than an hour, or an instance restarted more often
			// than that would never be the one to sweep.
			self.lastScavenge = now.Add(-time.Hour + sweepRetry)
			return err
		}
		if _, err := tx.ScavengeAgentConversations(models.AgentConversationRun, now.Add(-runs)); err != nil {
			return err
		}
		if _, err := tx.ScavengeAgentFeedback(now.Add(-corrections)); err != nil {
			return err
		}
		if _, err := tx.ScavengeAgentJobs(now.Add(-runs)); err != nil {
			return err
		}
		if _, err := tx.ScavengeAgentReplies(now.Add(-runs)); err != nil {
			return err
		}
		if _, err := tx.ScavengeAgentBackgroundWork(now.Add(-runs)); err != nil {
			return err
		}
		return self.scavengeAttachments(ctx, tx, now)
	}); err != nil {
		log.Warningf("cannot sweep the agent's old rows: %s", err)
	}
}
