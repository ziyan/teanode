package computer

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/security"
)

// The person's herdr sessions: the Claude Code and Codex sessions they keep
// open in herdr's panes, which their agent works in beside them.
//
// The agent reads what a session said and did, looks at its screen, types
// an instruction into it in view of the person, and answers the question a
// session waits on with the option the person chose, from wherever they
// are. Nothing here starts a coding agent of its own: there is one process,
// one history and one screen, which the person and their agent share.
//
// What state a session is in is decided here, not taken from herdr: herdr
// reads mostly the window title and called a Claude Code question form
// idle. In order, a question recognized on the screen (or, for Codex, one
// waiting in its history file), TeaNode's own hooks when the person
// installed them, Codex's history file, the screen's own "esc to
// interrupt", and herdr's state last.
//
// The program watches every pane, and says without being asked when a
// question comes and goes, and when a session someone watches finishes.
// What it has said is said again after a reconnect until the server
// acknowledges it, as background commands' endings are. A person runs herdr
// on each of their computers, and each computer's program speaks for its
// own.

// FeatureHerdr is the person's herdr sessions on this computer: the herdr_*
// actions, and the herdr messages the program sends unasked.
const FeatureHerdr = "herdr"

// FeatureHerdrFiles is files sent with a herdr_send: written on this
// computer, and their paths typed before the text. A program that predates
// it would type the text alone.
const FeatureHerdrFiles = "herdr_files"

// FeatureHerdrOpenBeside is a herdr_open given a pane: the new tab opens in
// that pane's workspace, in its directory, with its agent. A program that
// predates it would open a workspace of its own.
const FeatureHerdrOpenBeside = "herdr_open_beside"

// FeatureHerdrSubagents is the agents a session started, as a tree: the
// herdr_subagents action. A program that predates it would not know the
// action.
const FeatureHerdrSubagents = "herdr_subagents"

// FeatureHerdrHistoryPages advertises filtered reads and stable page boundaries.
const FeatureHerdrHistoryPages = "herdr_history_pages"

// The states of a herdr session, as this program decides them.
const (
	HerdrSessionStateIdle    = "idle"
	HerdrSessionStateWorking = "working"
	HerdrSessionStateAsking  = "asking"
	HerdrSessionStateUnknown = "unknown"
)

// The events the program says unasked.
const (
	HerdrEventKindAsking   = "asking"
	HerdrEventKindAnswered = "answered"
	HerdrEventKindSettled  = "settled"
)

// The bounds of watching herdr.
const (
	// herdrPollEvery is how often the panes are looked at. Herdr's list
	// costs little; a pane's screen is read again only as
	// herdrScreenKeptIdle and herdrScreenKeptWorking allow.
	herdrPollEvery = 3 * time.Second
	// herdrScreenKeptIdle is how long the screen of a pane that sits idle
	// is kept, and herdrScreenKeptWorking that of one at work, which comes
	// to a question sooner, when nothing else says the pane changed: herdr's
	// status, the agent's hooks, Codex's history or keys typed into it. A
	// pane showing a question is read every look, so its answer is seen.
	// Reading all of them every look kept herdr busy on a core.
	herdrScreenKeptIdle    = 30 * time.Second
	herdrScreenKeptWorking = 9 * time.Second
	// herdrAnswerSettle is how long a form is given to go away once its
	// answer is pressed.
	herdrAnswerSettle = 1500 * time.Millisecond
	// herdrKeyGap is the pause between keys pressed into a form, which
	// redraws after each.
	herdrKeyGap = 250 * time.Millisecond
	// herdrWaitMost bounds a wait, herdrWaitEvery is how often it looks,
	// and herdrWaitUnseen is how long it waits for a turn to show before it
	// takes a session that never looked busy as finished.
	herdrWaitMost   = 600 * time.Second
	herdrWaitEvery  = 2 * time.Second
	herdrWaitUnseen = 10 * time.Second
	// herdrOpenSettle is how long open waits for herdr to recognize the
	// coding agent it started.
	herdrOpenSettle = 15 * time.Second
	// herdrStartWait is how long open retries starting the coding agent
	// while the new pane's shell is still starting.
	herdrStartWait = 10 * time.Second
	// herdrWatchUnseen is how long a watched session that was never seen
	// working is given before it is said to have finished: a turn shorter
	// than a poll is not seen at all.
	herdrWatchUnseen = 30 * time.Second
	// mostHerdrEventsKept bounds what waits for the server's
	// acknowledgement.
	mostHerdrEventsKept = 128
	// How many turns read gives when none are asked for, and the most
	// lines screen gives.
	herdrDefaultTurnCount = 10
	herdrMostLineCount    = 2000
)

// HerdrSession is one coding session in one of herdr's panes.
type HerdrSession struct {
	PaneID string `json:"paneId"`
	// PaneName is the pane as the person finds it in herdr: its
	// workspace's label, its tab's when the workspace has several, and the
	// agent's name, or which agent it is, when a tab holds more than one.
	// The id says nothing to a person; this is what is shown, and either
	// names a pane to every action.
	PaneName string `json:"paneName"`
	// OpenPlacement explains why open chose this workspace.
	OpenPlacement string `json:"openPlacement,omitempty"`
	// The workspace and tab the pane is in, as herdr numbers and labels
	// them; empty when herdr's lists could not be read.
	WorkspaceID     string `json:"workspaceId"`
	WorkspaceLabel  string `json:"workspaceLabel"`
	WorkspaceNumber int    `json:"workspaceNumber"`
	TabID           string `json:"tabId"`
	TabLabel        string `json:"tabLabel"`
	TabNumber       int    `json:"tabNumber"`
	// IsTabFocused says herdr shows this session's tab on the computer's
	// screen now: its tab is the active one of the focused workspace.
	IsTabFocused      bool   `json:"isTabFocused"`
	CodingAgentKind   string `json:"codingAgentKind"`
	CurrentTurnID     string `json:"currentTurnId,omitempty"`
	CodingSessionID   string `json:"codingSessionId"`
	HerdrSessionState string `json:"herdrSessionState"`
	// HerdrAgentStatus is what herdr itself said, for when the two
	// disagree.
	HerdrAgentStatus string `json:"herdrAgentStatus"`
	PaneTitle        string `json:"paneTitle"`
	WorkingDirectory string `json:"workingDirectory"`
	TranscriptPath   string `json:"transcriptPath,omitempty"`
	// IsWatched says somebody asked to be told when it next finishes.
	IsWatched bool           `json:"isWatched,omitempty"`
	Question  *HerdrQuestion `json:"question,omitempty"`
	// SuggestedText is what the coding agent suggests to say next, while it
	// is idle.
	SuggestedText string `json:"suggestedText,omitempty"`

	// isScreenUnread says the screen could not be read this time, so what
	// was seen of the pane before stands.
	isScreenUnread         bool
	isCodexQuestionWaiting bool
	grokActivity           grokActivity
}

// HerdrArguments are what every herdr action may be given.
type HerdrArguments struct {
	PaneID         string `json:"paneId,omitempty"`
	ExpectedTurnID string `json:"expectedTurnId,omitempty"`
	TurnCount      int    `json:"turnCount,omitempty"`
	LineCount      int    `json:"lineCount,omitempty"`
	// Offset is how many of the newest turns (read) or agents (subagents)
	// to skip, so that the older ones can be read.
	Offset int `json:"offset,omitempty"`
	// BeforeTurnID anchors a page before a recorded turn even as new turns arrive.
	BeforeTurnID    string `json:"beforeTurnId,omitempty"`
	HerdrTurnFilter string `json:"herdrTurnFilter,omitempty"`
	// ShouldIncludeToolDetail asks a read for each tool turn's whole input
	// and what the tool answered.
	ShouldIncludeToolDetail bool `json:"shouldIncludeToolDetail,omitempty"`
	// ShouldKeepColor asks for the screen with its colors, as the codes
	// that select them and nothing else a terminal would act on.
	ShouldKeepColor bool   `json:"shouldKeepColor,omitempty"`
	Text            string `json:"text,omitempty"`
	// ShouldKeepDraft has a send refused while the input holds a message that
	// somebody has not finished: the text and enter would send it with theirs.
	ShouldKeepDraft     bool   `json:"shouldKeepDraft,omitempty"`
	WaitSeconds         int    `json:"waitSeconds,omitempty"`
	QuestionFingerprint string `json:"questionFingerprint,omitempty"`
	OptionNumbers       []int  `json:"optionNumbers,omitempty"`
	// OptionLabels, when given, are the labels of the options chosen, as
	// the person was shown them: an answer whose labels differ is
	// refused, so what they confirmed is what is pressed.
	OptionLabels []string `json:"optionLabels,omitempty"`
	// KeyNames are the keys to press, in order, such as "esc", "shift+tab" or
	// "ctrl+c".
	KeyNames []string `json:"keyNames,omitempty"`
	FreeText string   `json:"freeText,omitempty"`
	// Origin is the server's own note of who watches, handed back when
	// the session finishes.
	Origin json.RawMessage `json:"origin,omitempty"`
	// HerdrEventIDs are the events the server acknowledges.
	HerdrEventIDs []string `json:"herdrEventIds,omitempty"`
	// IsRemoval takes the hooks out rather than putting them in.
	IsRemoval bool `json:"isRemoval,omitempty"`
	// Directory, CodingAgentKind and AgentName open a session: where, which
	// coding agent (one of CodingAgentKinds), and what to call it; the
	// directory's name when none is given.
	Directory       string `json:"directory,omitempty"`
	CodingAgentKind string `json:"codingAgentKind,omitempty"`
	AgentName       string `json:"agentName,omitempty"`
	// ShouldSkipPermissions starts it without asking before it acts: Claude
	// Code with --dangerously-skip-permissions, Codex with --yolo; see
	// herdrSkipPermissionsFlags.
	ShouldSkipPermissions bool `json:"shouldSkipPermissions,omitempty"`
	// HerdrFiles are sent with the text: each is written on this computer
	// and its path typed before the text, for the coding agent to open.
	HerdrFiles []*HerdrFile `json:"herdrFiles,omitempty"`
	// HerdrFileReference names a picture or a file of a turn, as a read
	// gave it, for herdr_file; IsThumbnail asks for its preview.
	HerdrFileReference string `json:"herdrFileReference,omitempty"`
	IsThumbnail        bool   `json:"isThumbnail,omitempty"`

	// ResumeCodingSessionID has a session opened go on with the conversation
	// of one that ended.
	ResumeCodingSessionID string `json:"resumeCodingSessionId,omitempty"`

	// RepositoryURL is the page of the repository whose open work is asked
	// for, and MergedSince from when on its merged changes are wanted.
	RepositoryURL string     `json:"repositoryUrl,omitempty"`
	MergedSince   *time.Time `json:"mergedSince,omitempty"`
	// ChangeNumber asks for that one pull or merge request instead.
	ChangeNumber int   `json:"changeNumber,omitempty"`
	RunID        int64 `json:"runId,omitempty"`
}

// HerdrFile is one file a send carries.
type HerdrFile struct {
	FileName    string `json:"fileName"`
	FileContent []byte `json:"fileContent"`
}

// HerdrEvent is something the program says unasked: a question came, a
// question went, a watched session finished.
type HerdrEvent struct {
	HerdrEventID   string          `json:"herdrEventId"`
	HerdrEventKind string          `json:"herdrEventKind"`
	HerdrSession   *HerdrSession   `json:"herdrSession"`
	Origin         json.RawMessage `json:"origin,omitempty"`
	EventAt        time.Time       `json:"eventAt"`
	// AnswerText is what a question that went was answered with, when that
	// is known: the answer given through TeaNode, or the one Claude Code
	// wrote into its history when the person answered at the keyboard.
	AnswerText     string `json:"answerText,omitempty"`
	isAcknowledged bool
}

// HerdrReadResult is the last turns of a session.
type HerdrReadResult struct {
	HerdrSession *HerdrSession `json:"herdrSession"`
	Turns        []*HerdrTurn  `json:"turns"`
	// IsTruncated says there are older turns than these; NextOffset is the
	// offset that reads them.
	IsTruncated bool `json:"isTruncated"`
	NextOffset  int  `json:"nextOffset,omitempty"`
	// RepositoryURL is the page of the repository the session works in, by
	// which a number such as #12 in what it says becomes a link.
	RepositoryURL string `json:"repositoryUrl,omitempty"`
}

// HerdrScreenResult is a session's screen.
type HerdrScreenResult struct {
	HerdrSession *HerdrSession `json:"herdrSession"`
	ScreenText   string        `json:"screenText"`
}

// HerdrSendResult says the text was typed.
type HerdrSendResult struct {
	HerdrSession *HerdrSession `json:"herdrSession"`
	IsSent       bool          `json:"isSent"`
	// FilePaths are where the files sent with it were written.
	FilePaths []string `json:"filePaths,omitempty"`
}

// HerdrWaitResult is a session once it stopped working, or when the wait
// ran out.
type HerdrWaitResult struct {
	HerdrSession *HerdrSession `json:"herdrSession"`
	IsTimedOut   bool          `json:"isTimedOut"`
}

// HerdrAnswerResult says whether the question went once the answer was
// pressed.
type HerdrAnswerResult struct {
	HerdrSession     *HerdrSession `json:"herdrSession"`
	IsAnswerAccepted bool          `json:"isAnswerAccepted"`
	// AnsweredWith is what was chosen, in words.
	AnsweredWith string `json:"answeredWith"`
}

// Herdr is this program's view of the person's herdr, held across its
// connections to the server.
type Herdr struct {
	client *herdrClient
	home   string

	// refreshes is held while the panes are looked at, so that two looks
	// do not record what they saw out of order and say a question came and
	// went that never did.
	refreshes sync.Mutex

	mutex    sync.Mutex
	sessions map[string]*HerdrSession
	// answers are what questions were answered with through TeaNode, by
	// fingerprint, until the question is seen to go and the answer is told
	// with it.
	answers map[string]string
	// appearances are the questions waiting, by pane: the same question
	// asked again later is another appearance, with another fingerprint,
	// so it is told to the person again, and an answer to the first is not
	// pressed into the second. They are kept in a file, so a question
	// waiting when the program restarts keeps its fingerprint and is not
	// told again.
	appearances map[string]*herdrAppearance
	// answering holds a lock for each pane being answered, so two answers
	// to one question are not both pressed: the second finds the question
	// gone.
	answering map[string]*sync.Mutex
	// unsent are the words last found in the panes' inputs, by pane.
	unsent map[string]unsentWords
	// screens are the panes' screens as last read by a look, by pane, held
	// with refreshes.
	screens map[string]*herdrKeptScreen
	// foundSessions are the Codex sessions found for panes herdr knows no
	// session for, by pane, held with refreshes.
	foundSessions map[string]*herdrFoundSession
	// checkedSessions say, by pane, whether the Codex session herdr reports
	// for it is the pane's own, held with refreshes.
	checkedSessions map[string]*herdrCheckedSession
	// claudeProcesses are the Claude Code processes found in the panes, by
	// pane, held with refreshes.
	claudeProcesses map[string]*claudePaneProcess
	// agentProcesses are the processes of Antigravity and Grok panes, by
	// pane. Guarded by refreshes.
	agentProcesses map[string]*agentPaneProcesses
	watches        map[string][]*herdrWatch
	// interruptedAt is when TeaNode last interrupted each pane.
	interruptedAt map[string]time.Time
	// sentPrompts are the prompts typed through TeaNode that the
	// sessions' histories may not hold yet, by pane (herdr_turn_files.go).
	sentPrompts map[string][]*herdrSentPrompt
	events      []*HerdrEvent
	notify      func(*HerdrEvent)
	listener    int64

	// team is what the team report keeps between looks.
	team *teamReader

	cancel context.CancelFunc
	done   chan struct{}
}

type herdrAppearance struct {
	QuestionFingerprint string `json:"questionFingerprint"`
	AppearanceID        string `json:"appearanceId"`
	// IsTold says the server heard that it was asked.
	IsTold bool `json:"isTold"`
	// missCount is how many looks in a row have not seen it.
	missCount int
	// isAnswerPressed says an answer was pressed into it through TeaNode:
	// the first look without it means it went, and whatever comes after is
	// another appearance, even a form that reads the same.
	isAnswerPressed bool
}

// herdrAppearancesPath is where the appearances are kept, under the home
// directory.
var herdrAppearancesPath = filepath.Join(".local", "state", "teanode", "herdr-appearances.json")

// loadAppearances reads the appearances kept by the program before.
func loadAppearances(home string) map[string]*herdrAppearance {
	appearances := map[string]*herdrAppearance{}
	encodedAppearances, err := os.ReadFile(filepath.Join(home, herdrAppearancesPath))
	if err == nil {
		_ = json.Unmarshal(encodedAppearances, &appearances)
	}
	return appearances
}

// saveAppearancesLocked keeps them. Called with the lock held; the file is
// small, a few lines a waiting question.
func (self *Herdr) saveAppearancesLocked() {
	encodedAppearances, err := json.Marshal(self.appearances)
	if err != nil {
		return
	}
	path := filepath.Join(self.home, herdrAppearancesPath)
	if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		_ = writeFileAtomically(path, encodedAppearances)
	}
}

type herdrWatch struct {
	Origin         json.RawMessage `json:"origin"`
	Since          time.Time       `json:"since"`
	HasSeenWorking bool            `json:"hasSeenWorking"`
}

// herdrWatchesPath is where the watches are kept, under the home
// directory: a program restarted (upgraded, or its server deployed) while a
// watched session works still says when it finishes.
var herdrWatchesPath = filepath.Join(".local", "state", "teanode", "herdr-watches.json")

// loadWatches reads the watches kept by the program before. Each is taken
// as having seen its session work: a turn that ended while the program was
// down is said to have finished at the first look.
func loadWatches(home string) map[string][]*herdrWatch {
	watches := map[string][]*herdrWatch{}
	encodedWatches, err := os.ReadFile(filepath.Join(home, herdrWatchesPath))
	if err == nil {
		_ = json.Unmarshal(encodedWatches, &watches)
	}
	for _, kept := range watches {
		for _, watch := range kept {
			watch.HasSeenWorking = true
		}
	}
	return watches
}

// saveWatchesLocked keeps them. Called with the lock held.
func (self *Herdr) saveWatchesLocked() {
	encodedWatches, err := json.Marshal(self.watches)
	if err != nil {
		return
	}
	path := filepath.Join(self.home, herdrWatchesPath)
	if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		_ = writeFileAtomically(path, encodedWatches)
	}
}

// NewHerdr is the view of the herdr running for the person whose home
// directory this is. Start watches it.
func NewHerdr(home string) *Herdr {
	return &Herdr{client: newHerdrClient(home), home: home, sessions: map[string]*HerdrSession{},
		appearances: loadAppearances(home), watches: loadWatches(home), interruptedAt: map[string]time.Time{}, answers: map[string]string{},
		answering: map[string]*sync.Mutex{}, unsent: map[string]unsentWords{}, screens: map[string]*herdrKeptScreen{},
		foundSessions: map[string]*herdrFoundSession{}, checkedSessions: map[string]*herdrCheckedSession{}, claudeProcesses: map[string]*claudePaneProcess{}, agentProcesses: map[string]*agentPaneProcesses{}, sentPrompts: map[string][]*herdrSentPrompt{}, team: newTeamReader()}
}

// Start looks at every pane from now until Close.
func (self *Herdr) Start(ctx context.Context) {
	ctx, self.cancel = context.WithCancel(ctx)
	self.done = make(chan struct{})
	go func() {
		defer deferutil.Recover()
		defer close(self.done)
		ticker := time.NewTicker(herdrPollEvery)
		defer ticker.Stop()
		for {
			_ = deferutil.Protect(func() error {
				_, err := self.refresh(ctx)
				return err
			})
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// Close stops watching.
func (self *Herdr) Close() {
	if self.cancel != nil {
		self.cancel()
		<-self.done
	}
}

// listen makes notify the way events are told, and says again every one
// not yet acknowledged. It returns what undoes it.
func (self *Herdr) listen(notify func(*HerdrEvent)) func() {
	listener, unheard := self.setNotify(notify)
	for _, event := range unheard {
		notify(event)
	}
	return func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		if self.listener == listener {
			self.notify = nil
		}
	}
}

// setNotify makes notify the listener, and gives its number and the events
// nobody has heard.
func (self *Herdr) setNotify(notify func(*HerdrEvent)) (int64, []*HerdrEvent) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.listener++
	self.notify = notify
	// A question that came and was answered while no server listened is
	// not told: it would reach the person already answered.
	isAnsweredByKey := map[string]bool{}
	for _, event := range self.events {
		if !event.isAcknowledged && event.HerdrEventKind == HerdrEventKindAnswered && event.HerdrSession.Question != nil {
			isAnsweredByKey[event.HerdrSession.PaneID+"\x00"+event.HerdrSession.Question.QuestionFingerprint] = true
		}
	}
	var unheard []*HerdrEvent
	for _, event := range self.events {
		if event.isAcknowledged {
			continue
		}
		if event.HerdrEventKind == HerdrEventKindAsking && isAnsweredByKey[event.HerdrSession.PaneID+"\x00"+event.HerdrSession.Question.QuestionFingerprint] {
			event.isAcknowledged = true
			continue
		}
		unheard = append(unheard, event)
	}
	return self.listener, unheard
}

// acknowledge marks events the server has heard.
func (self *Herdr) acknowledge(ids []string) *SessionResult {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	kept := self.events[:0]
	isAppearanceChanged := false
	for _, event := range self.events {
		for _, id := range ids {
			if event.HerdrEventID != id {
				continue
			}
			event.isAcknowledged = true
			if event.HerdrEventKind != HerdrEventKindAsking || event.HerdrSession.Question == nil {
				continue
			}
			if appearance := self.appearances[event.HerdrSession.PaneID]; appearance != nil &&
				appearanceFingerprint(appearance) == event.HerdrSession.Question.QuestionFingerprint && !appearance.IsTold {
				appearance.IsTold, isAppearanceChanged = true, true
			}
		}
		if !event.isAcknowledged {
			kept = append(kept, event)
		}
	}
	self.events = kept
	if isAppearanceChanged {
		self.saveAppearancesLocked()
	}
	return &SessionResult{IsSuccessful: true}
}

// tellLocked queues an event and tells the server, when one is connected.
// Called with the lock held; the telling happens after it is let go.
func (self *Herdr) tellLocked(kind string, session *HerdrSession, origin json.RawMessage, told *[]*HerdrEvent) {
	event := &HerdrEvent{HerdrEventID: security.NewULID(), HerdrEventKind: kind, HerdrSession: session, Origin: origin, EventAt: time.Now()}
	self.events = append(self.events, event)
	if len(self.events) > mostHerdrEventsKept {
		self.events = self.events[len(self.events)-mostHerdrEventsKept:]
	}
	*told = append(*told, event)
}

// refresh looks at every pane, records what it finds, and says what
// changed: a question that came or went, a watched session that finished.
func (self *Herdr) refresh(ctx context.Context) ([]*HerdrSession, error) {
	self.refreshes.Lock()
	defer self.refreshes.Unlock()
	trimHookEvents(self.home)
	agents, err := self.client.listAgents(ctx)
	if err != nil {
		return nil, err
	}
	self.findCodexSessions(ctx, agents)
	self.findClaudeSessions(ctx, agents)
	self.findProcessSessions(ctx, agents)
	reports := readHookReports(self.home)
	names, placements := self.paneNames(ctx, agents)
	observed := make([]*HerdrSession, 0, len(agents))
	for _, agent := range agents {
		session := self.observe(ctx, agent, reports)
		session.PaneName = names[agent.PaneID]
		if placement := placements[agent.PaneID]; placement != nil {
			session.WorkspaceID, session.WorkspaceLabel, session.WorkspaceNumber = placement.WorkspaceID, placement.WorkspaceLabel, placement.WorkspaceNumber
			session.TabID, session.TabLabel, session.TabNumber, session.IsTabFocused = placement.TabID, placement.TabLabel, placement.TabNumber, placement.IsTabFocused
		}
		observed = append(observed, session)
	}
	sort.Slice(observed, func(left, right int) bool {
		if observed[left].PaneName != observed[right].PaneName {
			return observed[left].PaneName < observed[right].PaneName
		}
		return observed[left].PaneID < observed[right].PaneID
	})

	notify, told := self.record(observed)
	if notify != nil {
		for _, event := range told {
			notify(event)
		}
	}
	return observed, nil
}

// record takes in one look at every pane, and gives the listener and what
// there is to tell it.
func (self *Herdr) record(observed []*HerdrSession) (func(*HerdrEvent), []*HerdrEvent) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	var told []*HerdrEvent
	seen := map[string]bool{}
	for _, session := range observed {
		seen[session.PaneID] = true
		self.recordLocked(session, &told)
	}
	for paneId, before := range self.sessions {
		if seen[paneId] {
			continue
		}
		delete(self.screens, paneId)
		self.client.forgetTyped(paneId)
		// The pane closed, or the agent in it ended.
		gone := *before
		gone.HerdrSessionState, gone.Question = HerdrSessionStateUnknown, nil
		if before.Question != nil {
			self.tellLocked(HerdrEventKindAnswered, before, nil, &told)
		}
		for _, watch := range self.watches[paneId] {
			self.tellLocked(HerdrEventKindSettled, &gone, watch.Origin, &told)
		}
		if self.watches[paneId] != nil {
			delete(self.watches, paneId)
			self.saveWatchesLocked()
		}
		delete(self.sessions, paneId)
		if self.appearances[paneId] != nil {
			delete(self.appearances, paneId)
			self.saveAppearancesLocked()
		}
	}
	// Watches kept from before a restart, of panes that closed meanwhile.
	for paneId, kept := range self.watches {
		if seen[paneId] {
			continue
		}
		gone := &HerdrSession{PaneID: paneId, HerdrSessionState: HerdrSessionStateUnknown}
		for _, watch := range kept {
			self.tellLocked(HerdrEventKindSettled, gone, watch.Origin, &told)
		}
		delete(self.watches, paneId)
		self.saveWatchesLocked()
	}
	for _, session := range observed {
		session.IsWatched = len(self.watches[session.PaneID]) > 0
	}
	return self.notify, told
}

// recordLocked keeps what was seen of one pane and queues what it changed.
func (self *Herdr) recordLocked(session *HerdrSession, told *[]*HerdrEvent) {
	if previous := self.sessions[session.PaneID]; session.isScreenUnread && previous != nil && previous.Question != nil {
		// One read that failed is not a question answered: it would be
		// told again, under another fingerprint, at the next look.
		session.Question, session.HerdrSessionState = previous.Question, previous.HerdrSessionState
		self.sessions[session.PaneID] = session
		return
	}
	if session.Question == nil {
		// Gone for two looks before it is gone: a screen read while it
		// redraws shows no form for a moment, and the question is still
		// waiting, so it is neither told answered nor told again.
		if appearance := self.appearances[session.PaneID]; appearance != nil {
			appearance.missCount++
			if appearance.missCount >= 2 || appearance.isAnswerPressed || session.grokActivity == grokWorking || session.grokActivity == grokIdle {
				delete(self.appearances, session.PaneID)
				self.saveAppearancesLocked()
			} else if previous := self.sessions[session.PaneID]; previous != nil && previous.Question != nil {
				session.Question, session.HerdrSessionState = previous.Question, previous.HerdrSessionState
				self.sessions[session.PaneID] = session
				return
			}
		}
	} else {
		// The question as recognized names what it asks; the fingerprint
		// handed out names this appearance of it.
		question := *session.Question
		appearance := self.appearances[session.PaneID]
		if appearance == nil || appearance.QuestionFingerprint != question.QuestionFingerprint {
			appearance = &herdrAppearance{QuestionFingerprint: question.QuestionFingerprint, AppearanceID: security.NewULID()}
			self.appearances[session.PaneID] = appearance
			self.saveAppearancesLocked()
		}
		appearance.missCount = 0
		question.QuestionFingerprint = appearanceFingerprint(appearance)
		session.Question = &question
	}
	before := self.sessions[session.PaneID]
	self.sessions[session.PaneID] = session
	var beforeFingerprint, nowFingerprint string
	if before != nil && before.Question != nil {
		beforeFingerprint = before.Question.QuestionFingerprint
	}
	if session.Question != nil {
		nowFingerprint = session.Question.QuestionFingerprint
	}
	if beforeFingerprint != nowFingerprint {
		if beforeFingerprint != "" {
			// Said with the question that went, so its card can be found,
			// and with its answer where that is known.
			answered := *session
			answered.Question = before.Question
			answerText := self.answers[beforeFingerprint]
			delete(self.answers, beforeFingerprint)
			if answerText == "" && session.CodingAgentKind == CodingAgentKindClaude && session.TranscriptPath != "" {
				answerText = claudeAnswerOf(session.TranscriptPath, before.Question.QuestionText)
			}
			self.tellLocked(HerdrEventKindAnswered, &answered, nil, told)
			(*told)[len(*told)-1].AnswerText = answerText
		}
		// One the server heard before this program restarted is not told
		// again.
		if appearance := self.appearances[session.PaneID]; nowFingerprint != "" && (before != nil || appearance == nil || !appearance.IsTold) {
			self.tellLocked(HerdrEventKindAsking, session, nil, told)
		}
	}
	watches := self.watches[session.PaneID]
	var kept []*herdrWatch
	isWatchChanged := false
	for _, watch := range watches {
		if session.HerdrSessionState == HerdrSessionStateWorking {
			isWatchChanged = isWatchChanged || !watch.HasSeenWorking
			watch.HasSeenWorking = true
			kept = append(kept, watch)
			continue
		}
		if !watch.HasSeenWorking && time.Since(watch.Since) < herdrWatchUnseen {
			kept = append(kept, watch)
			continue
		}
		self.tellLocked(HerdrEventKindSettled, session, watch.Origin, told)
		isWatchChanged = true
	}
	if len(kept) == 0 {
		delete(self.watches, session.PaneID)
	} else {
		self.watches[session.PaneID] = kept
	}
	if isWatchChanged {
		self.saveWatchesLocked()
	}
}

// appearanceFingerprint is the fingerprint of one appearance of a question.
func appearanceFingerprint(appearance *herdrAppearance) string {
	hash := sha256.Sum256([]byte(appearance.QuestionFingerprint + "\n" + appearance.AppearanceID))
	return hex.EncodeToString(hash[:])[:16]
}

// observe decides one pane's state from everything there is to look at.
func (self *Herdr) observe(ctx context.Context, agent *herdrAgent, reports map[string]*hookReport) *HerdrSession {
	session := &HerdrSession{
		PaneID: agent.PaneID, CodingAgentKind: agent.Agent, HerdrAgentStatus: agent.AgentStatus,
		PaneTitle: agent.TerminalTitleStripped, WorkingDirectory: agent.ForegroundCwd,
		HerdrSessionState: HerdrSessionStateUnknown,
	}
	if session.WorkingDirectory == "" {
		session.WorkingDirectory = agent.Cwd
	}
	// Under the home directory, from ~, as a terminal's prompt says it.
	if rest, isUnderHome := strings.CutPrefix(session.WorkingDirectory, self.home); isUnderHome && (rest == "" || strings.HasPrefix(rest, "/")) {
		session.WorkingDirectory = "~" + rest
	}
	if agent.AgentSession != nil {
		session.CodingSessionID = agent.AgentSession.Value
		session.TranscriptPath = findTranscript(self.home, agent.Agent, session.CodingSessionID)
	}
	var lifecycle *codexLifecycle
	if agent.Agent == CodingAgentKindCodex && session.TranscriptPath != "" {
		lifecycle, _ = readCodexLifecycle(session.TranscriptPath, transcriptLifecycleBytes)
	}
	hook := hookStateOf(reports, session.CodingSessionID, time.Now())
	if hook == hookStateWorking && self.wasInterruptedSince(agent.PaneID, reports[session.CodingSessionID]) {
		hook = hookStateNone
	}
	if agent.Agent == CodingAgentKindGrok {
		session.grokActivity = readGrokActivity(self.home, session.CodingSessionID, session.TranscriptPath, agent.grokStartedAt, time.Now())
		if session.grokActivity == grokWaiting {
			delete(self.screens, agent.PaneID)
		}
	}
	screen, err := self.visibleScreen(ctx, agent, hook, lifecycle)
	if err == nil {
		if agent.Agent == CodingAgentKindCodex {
			editor := codexQuestionEditorOnScreen(screen)
			session.isCodexQuestionWaiting = editor.isExpanded || editor.questionCount > 0
			if session.isCodexQuestionWaiting && lifecycle != nil {
				session.Question = editor.question(lifecycle.queuedQuestions)
				if session.Question == nil && len(lifecycle.queuedQuestions) < max(1, editor.questionCount) {
					// A question may stay in the editor while a turn writes
					// enough tool output to move it beyond the usual tail.
					if longer, err := readCodexLifecycle(session.TranscriptPath, transcriptMostChunkBytes); err == nil {
						session.Question = editor.question(longer.queuedQuestions)
					}
				}
			}
		}
		if !session.isCodexQuestionWaiting && session.grokActivity != grokReviewing {
			session.Question = recognizeQuestion(agent.Agent, screen)
			// The menu may still be painted after Grok records the decision.
			if (session.grokActivity == grokWorking || session.grokActivity == grokIdle) && session.Question != nil && session.Question.HerdrQuestionKind == HerdrQuestionKindToolApproval && !session.Question.isGrokTrust {
				session.Question = nil
			}
		}
	} else {
		session.isScreenUnread = true
	}
	if session.Question == nil && !session.isCodexQuestionWaiting && lifecycle != nil && lifecycle.question != nil && !lifecycle.isWorking {
		session.Question = lifecycle.question
	}
	switch {
	case session.Question != nil || session.isCodexQuestionWaiting:
		session.HerdrSessionState = HerdrSessionStateAsking
	case session.grokActivity == grokReviewing:
		session.HerdrSessionState = HerdrSessionStateWorking
	case agent.AgentStatus == "blocked" || session.grokActivity == grokWaiting:
		session.HerdrSessionState = HerdrSessionStateAsking
	case session.grokActivity == grokWorking:
		session.HerdrSessionState = HerdrSessionStateWorking
	case session.grokActivity == grokIdle:
		session.HerdrSessionState = HerdrSessionStateIdle
	case hook == hookStateWorking:
		session.HerdrSessionState = HerdrSessionStateWorking
	case hook == hookStateIdle:
		session.HerdrSessionState = HerdrSessionStateIdle
	case lifecycle != nil && lifecycle.isWorking:
		session.HerdrSessionState = HerdrSessionStateWorking
	case err == nil && isWorkingOnScreen(screen):
		session.HerdrSessionState = HerdrSessionStateWorking
	case agent.AgentStatus == "working":
		session.HerdrSessionState = HerdrSessionStateWorking
	case agent.AgentStatus == "idle" || agent.AgentStatus == "done":
		session.HerdrSessionState = HerdrSessionStateIdle
	}
	if session.HerdrSessionState == HerdrSessionStateWorking {
		// A conversation spans many turns. Use the request when known, otherwise herdr's state change.
		turnId := ""
		if lifecycle != nil {
			turnId = lifecycle.turnId
		} else if agent.Agent == CodingAgentKindClaude && session.TranscriptPath != "" {
			if _, startedAt, err := readSessionRequest(session.TranscriptPath); err == nil && startedAt != nil {
				turnId = startedAt.UTC().Format(time.RFC3339Nano)
			}
		}
		if turnId == "" && agent.StateChangeSequence != 0 {
			turnId = strconv.FormatInt(agent.StateChangeSequence, 10)
		}
		if turnId != "" {
			session.CurrentTurnID = session.CodingSessionID + "/" + turnId
		}
	}
	if err == nil && session.HerdrSessionState == HerdrSessionStateIdle {
		session.SuggestedText = self.suggestion(ctx, agent)
	}
	return session
}

// wasInterruptedSince says whether TeaNode interrupted a pane after a hook
// reported.
func (self *Herdr) wasInterruptedSince(paneId string, report *hookReport) bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	interruptedAt, isInterrupted := self.interruptedAt[paneId]
	return isInterrupted && report.ReportedAt <= interruptedAt.Unix()
}

// herdrKeptScreen is a pane's screen as a look last read it, and what said
// how the pane stood then.
type herdrKeptScreen struct {
	screen  string
	err     error
	readAt  time.Time
	stateOf string

	// suggestedText is what the agent suggests on this screen, once looked for.
	suggestedText         string
	isSuggestionLookedFor bool
}

// suggestion is what the agent suggests on the screen last read of it. Only its
// color tells it from typed words, so a screen with words in the input is read
// once more, with colors. Called with refreshes held.
func (self *Herdr) suggestion(ctx context.Context, agent *herdrAgent) string {
	kept := self.screens[agent.PaneID]
	if kept == nil {
		return ""
	}
	if kept.isSuggestionLookedFor {
		return kept.suggestedText
	}
	kept.isSuggestionLookedFor = true
	input, isPrompt := promptInput(agent.Agent, kept.screen)
	if !isPrompt || !slices.ContainsFunc(input, func(line screenLine) bool { return inputWords(line.shown) != "" }) {
		return ""
	}
	if colored, err := self.client.readAgentColored(ctx, agent.PaneID, "visible"); err == nil {
		kept.suggestedText = suggestedText(agent.Agent, colored)
	}
	return kept.suggestedText
}

// visibleScreen is what the pane shows, read again only when something
// says it changed or the kept one is old: see herdrScreenKeptIdle. Called
// with refreshes held.
func (self *Herdr) visibleScreen(ctx context.Context, agent *herdrAgent, hook string, lifecycle *codexLifecycle) (string, error) {
	stateOf := fmt.Sprintf("%d %d %s %s %s", agent.Revision, agent.StateChangeSequence, agent.AgentStatus, agent.TerminalTitleStripped, hook)
	if lifecycle != nil {
		stateOf += fmt.Sprintf(" %t %t %d", lifecycle.isWorking, lifecycle.question != nil, len(lifecycle.queuedQuestions))
	}
	now := time.Now()
	if kept := self.screens[agent.PaneID]; kept != nil && kept.err == nil && kept.stateOf == stateOf && kept.readAt.After(self.client.lastTyped(agent.PaneID)) {
		keptFor := herdrScreenKeptIdle
		if agent.AgentStatus == "working" || hook == hookStateWorking || isWorkingOnScreen(kept.screen) {
			keptFor = herdrScreenKeptWorking
		}
		if recognizeQuestion(agent.Agent, kept.screen) != nil {
			keptFor = 0
		}
		if agent.Agent == CodingAgentKindCodex {
			editor := codexQuestionEditorOnScreen(kept.screen)
			if editor.isExpanded || editor.questionCount > 0 {
				keptFor = 0
			}
		}
		if now.Sub(kept.readAt) < keptFor {
			return kept.screen, nil
		}
	}
	screen, err := self.client.readAgent(ctx, agent.PaneID, "visible", 0)
	self.screens[agent.PaneID] = &herdrKeptScreen{screen: screen, err: err, readAt: now, stateOf: stateOf}
	return screen, err
}

// isWorkingOnScreen says the agent shows a turn running: both say "esc to
// interrupt" while they work, in the lines above their composer.
func isWorkingOnScreen(screen string) bool {
	lines := strings.Split(strings.TrimRight(screen, "\n "), "\n")
	tail := strings.Join(lines[max(len(lines)-14, 0):], " ")
	return strings.Contains(tail, "esc to interrupt")
}

// session looks at one pane now.
// A pane is named by its id or by its name, which is matched whatever its
// case; a name two panes share names neither.
func (self *Herdr) session(ctx context.Context, paneId string) (*HerdrSession, error) {
	paneId = strings.TrimSpace(paneId)
	if paneId == "" {
		return nil, errors.New("computer: which pane? name it as list gives it")
	}
	sessions, err := self.refresh(ctx)
	if err != nil {
		return nil, err
	}
	var named []*HerdrSession
	for _, session := range sessions {
		if session.PaneID == paneId {
			return session, nil
		}
		if strings.EqualFold(session.PaneName, paneId) {
			named = append(named, session)
		}
	}
	switch len(named) {
	case 1:
		return named[0], nil
	case 0:
		return nil, fmt.Errorf("computer: no coding agent is running in %q; list says which panes have one", paneId)
	}
	ids := make([]string, 0, len(named))
	for _, session := range named {
		ids = append(ids, session.PaneID)
	}
	return nil, fmt.Errorf("computer: %d panes are called %q; name one by its id: %s", len(named), paneId, strings.Join(ids, ", "))
}

// herdrStartEvery is how often open tries again to start a coding agent in
// a pane whose shell is still starting; a variable so a test need not wait.
var herdrStartEvery = 500 * time.Millisecond

// herdrPlacement is where a pane is in herdr: its workspace and tab, with
// the labels and numbers herdr gives them.
type herdrPlacement struct {
	WorkspaceID     string
	WorkspaceLabel  string
	WorkspaceNumber int
	TabID           string
	TabLabel        string
	TabNumber       int
	IsTabFocused    bool
}

// paneNames names each pane with a coding agent in it as the person finds
// it in herdr, and says where each is. Without herdr's labels, a pane is
// named by its id and has no placement.
func (self *Herdr) paneNames(ctx context.Context, agents []*herdrAgent) (map[string]string, map[string]*herdrPlacement) {
	workspaces, workspaceErr := self.client.listWorkspaces(ctx)
	tabs, tabErr := self.client.listTabs(ctx)
	names := map[string]string{}
	placements := map[string]*herdrPlacement{}
	if workspaceErr != nil || tabErr != nil {
		for _, agent := range agents {
			names[agent.PaneID] = agent.PaneID
		}
		return names, placements
	}
	workspaceOf := map[string]*herdrWorkspace{}
	for _, workspace := range workspaces {
		workspaceOf[workspace.WorkspaceID] = workspace
	}
	tabOf := map[string]*herdrTab{}
	for _, tab := range tabs {
		tabOf[tab.TabID] = tab
	}
	// The agents of each tab, in pane order, to tell several apart.
	agentsOfTab := map[string][]*herdrAgent{}
	sorted := slices.Clone(agents)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left].PaneID < sorted[right].PaneID })
	for _, agent := range sorted {
		agentsOfTab[agent.TabID] = append(agentsOfTab[agent.TabID], agent)
	}
	// isNamedApart says an agent has a name of its own: one that does more
	// than repeat its workspace's label, or its tab's.
	isNamedApart := func(agent *herdrAgent) bool {
		name := herdrAgentNameOf(agent.Name)
		if name == "" {
			return false
		}
		if workspace := workspaceOf[agent.WorkspaceID]; workspace != nil && name == herdrAgentNameOf(workspace.Label) {
			return false
		}
		if tab := tabOf[agent.TabID]; tab != nil && name == herdrAgentNameOf(tab.Label) {
			return false
		}
		return true
	}
	for _, agent := range sorted {
		workspace := workspaceOf[agent.WorkspaceID]
		if workspace != nil {
			placement := &herdrPlacement{
				WorkspaceID: workspace.WorkspaceID, WorkspaceLabel: strings.TrimSpace(workspace.Label), WorkspaceNumber: workspace.Number,
			}
			if tab := tabOf[agent.TabID]; tab != nil {
				placement.TabID, placement.TabLabel, placement.TabNumber = tab.TabID, strings.TrimSpace(tab.Label), tab.Number
				// Herdr marks only the active tab of the focused workspace;
				// an older herdr says it through the workspace instead.
				placement.IsTabFocused = tab.IsFocused || (workspace.IsFocused && workspace.ActiveTabID == tab.TabID)
			}
			placements[agent.PaneID] = placement
		}
		if workspace == nil || strings.TrimSpace(workspace.Label) == "" {
			names[agent.PaneID] = agent.PaneID
			continue
		}
		parts := []string{strings.TrimSpace(workspace.Label)}
		if tab := tabOf[agent.TabID]; tab != nil && workspace.TabCount > 1 {
			label := strings.TrimSpace(tab.Label)
			if _, err := strconv.Atoi(label); err == nil || label == "" {
				label = "tab " + label
			}
			parts = append(parts, strings.TrimSpace(label))
		}
		inTab := agentsOfTab[agent.TabID]
		switch {
		case isNamedApart(agent):
			parts = append(parts, strings.TrimSpace(agent.Name))
		case len(inTab) > 1:
			name := CodingAgentName(agent.Agent)
			sameKind, ordinal := 0, 0
			// Those with a name of their own are told apart by it.
			for _, other := range inTab {
				if other.Agent == agent.Agent && !isNamedApart(other) {
					sameKind++
					if other.PaneID == agent.PaneID {
						ordinal = sameKind
					}
				}
			}
			if sameKind > 1 {
				name += " " + strconv.Itoa(ordinal)
			}
			parts = append(parts, name)
		}
		names[agent.PaneID] = strings.Join(parts, " › ")
	}
	return names, placements
}

// named is how a session is called in what is said about it.
func (self *HerdrSession) named() string {
	if self.PaneName != "" && self.PaneName != self.PaneID {
		return self.PaneName + " (" + self.PaneID + ")"
	}
	return self.PaneID
}

// RunHerdr does one herdr action.
func RunHerdr(ctx context.Context, herdr *Herdr, action string, arguments *HerdrArguments) (any, error) {
	if herdr == nil {
		return nil, errors.New("computer: this program does not watch herdr")
	}
	switch action {
	case "herdr_list":
		sessions, err := herdr.refresh(ctx)
		if err != nil {
			return nil, err
		}
		return sessions, nil
	case "herdr_read":
		return herdr.read(ctx, arguments)
	case "herdr_subagents":
		return herdr.subagents(ctx, arguments)
	case "herdr_file":
		return herdr.file(ctx, arguments)
	case "herdr_screen":
		return herdr.screen(ctx, arguments)
	case "herdr_send":
		return herdr.send(ctx, arguments)
	case "herdr_wait":
		return herdr.wait(ctx, arguments)
	case "herdr_answer":
		return herdr.answer(ctx, arguments)
	case "herdr_watch":
		return herdr.watch(ctx, arguments)
	case "herdr_acknowledge":
		return herdr.acknowledge(arguments.HerdrEventIDs), nil
	case "herdr_open":
		return herdr.open(ctx, arguments)
	case "herdr_close":
		return herdr.close(ctx, arguments)
	case "herdr_turn":
		return herdr.session(ctx, arguments.PaneID)
	case "herdr_interrupt":
		return herdr.interrupt(ctx, arguments)
	case "herdr_press":
		return herdr.press(ctx, arguments)
	case "herdr_focus":
		return herdr.focus(ctx, arguments)
	case "herdr_setup":
		return setUpHooks(herdr.home, arguments.IsRemoval)
	case "herdr_team":
		return herdr.teamReport(ctx)
	case "herdr_work":
		if arguments.RunID > 0 {
			return herdr.repositoryRun(ctx, arguments.RepositoryURL, arguments.RunID)
		}
		return herdr.repositoryWork(ctx, arguments.RepositoryURL, arguments.ChangeNumber, arguments.MergedSince)
	}
	return nil, fmt.Errorf("computer: %q is not something this program does", action)
}

func (self *Herdr) read(ctx context.Context, arguments *HerdrArguments) (*HerdrReadResult, error) {
	result, err := self.readTurns(ctx, arguments)
	if err != nil {
		return nil, err
	}
	directory := self.expandHome(result.HerdrSession.WorkingDirectory)
	self.team.mutex.Lock()
	defer self.team.mutex.Unlock()
	result.RepositoryURL = self.team.repositoryOf(ctx, directory, time.Now())
	return result, nil
}

func (self *Herdr) readTurns(ctx context.Context, arguments *HerdrArguments) (*HerdrReadResult, error) {
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	if session.TranscriptPath == "" {
		return nil, fmt.Errorf("computer: %s has no history file to read yet; screen shows what it shows", session.named())
	}
	turnCount := arguments.TurnCount
	if turnCount <= 0 {
		turnCount = herdrDefaultTurnCount
	}
	offset := max(arguments.Offset, 0)
	var filter func([]*HerdrTurn) []*HerdrTurn
	switch arguments.HerdrTurnFilter {
	case "":
	case HerdrTurnFilterConversation:
		filter = func(turns []*HerdrTurn) []*HerdrTurn {
			return slices.DeleteFunc(turns, func(turn *HerdrTurn) bool { return turn.HerdrTurnRole == HerdrTurnRoleTool })
		}
	case HerdrTurnFilterFiles:
		filter = func(turns []*HerdrTurn) []*HerdrTurn {
			self.placeTurnFiles(session, turns)
			return slices.DeleteFunc(turns, func(turn *HerdrTurn) bool { return len(turn.TurnFiles) == 0 })
		}
	default:
		return nil, fmt.Errorf("computer: unknown turn filter %q", arguments.HerdrTurnFilter)
	}
	file, err := os.Open(session.TranscriptPath)
	if err != nil {
		return nil, fmt.Errorf("computer: cannot read the history of %s: %w", session.named(), err)
	}
	defer func() { _ = file.Close() }()
	transcriptInfo, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("computer: cannot read the history of %s: %w", session.named(), err)
	}
	boundary, err := parseHerdrTurnBoundary(arguments.BeforeTurnID, transcriptInfo.Size())
	if err != nil {
		return nil, fmt.Errorf("computer: cannot read the history of %s: %w", session.named(), err)
	}
	turns, isTruncated, err := readTurnPage(file, transcriptInfo.Size(), session.CodingAgentKind, turnCount, offset, boundary, filter)
	if err != nil {
		return nil, fmt.Errorf("computer: cannot read the history of %s: %w", session.named(), err)
	}
	if arguments.HerdrTurnFilter != HerdrTurnFilterFiles {
		self.placeTurnFiles(session, turns)
	}
	for _, turn := range turns {
		turn.HasToolDetail = turn.ToolInputText != "" || turn.ToolResultText != ""
		if !arguments.ShouldIncludeToolDetail {
			turn.ToolInputText, turn.ToolResultText = "", ""
		}
	}
	queued := []*HerdrTurn{}
	if offset == 0 && arguments.BeforeTurnID == "" && arguments.HerdrTurnFilter != HerdrTurnFilterFiles {
		now := time.Now()
		acceptanceTurns := turns
		if isTruncated {
			if firstSend, hasPendingPrompt := self.firstPendingPromptFile(session, now); hasPendingPrompt {
				// A prompt may already be on an older page, even on the
				// first read after it was sent.
				if personTurns, err := readPersonTurns(ctx, file, transcriptInfo, firstSend, session.CodingAgentKind); err == nil {
					acceptanceTurns = personTurns
				}
			}
		}
		queued = self.queuedTurns(session, acceptanceTurns, now)
	}
	result := &HerdrReadResult{HerdrSession: session, Turns: append(turns, queued...), IsTruncated: isTruncated}
	if isTruncated {
		result.NextOffset = offset + len(turns)
	}
	return result, nil
}

// subagents reads the agents a coding session started for its current request.
func (self *Herdr) subagents(ctx context.Context, arguments *HerdrArguments) (*HerdrSubagentsResult, error) {
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	return self.subagentsOf(ctx, session, arguments.Offset)
}

// subagentsOf reads the agents of a session already looked at.
func (self *Herdr) subagentsOf(ctx context.Context, session *HerdrSession, offset int) (*HerdrSubagentsResult, error) {
	if session.CodingAgentKind == CodingAgentKindAntigravity || session.CodingAgentKind == CodingAgentKindGrok {
		return nil, fmt.Errorf("computer: %s subagents are not shown yet because their links to the parent session are unverified", CodingAgentName(session.CodingAgentKind))
	}
	if session.TranscriptPath == "" {
		return &HerdrSubagentsResult{HerdrSession: session, Subagents: []*HerdrSubagent{}}, nil
	}
	var subagents *HerdrSubagentsResult
	var err error
	switch session.CodingAgentKind {
	case CodingAgentKindClaude:
		subagents, err = readSubagents(session.TranscriptPath, session.HerdrSessionState, time.Now(), offset)
	case CodingAgentKindCodex:
		subagents, err = readCodexSubagents(ctx, self.home, session.TranscriptPath, session.CodingSessionID, offset)
	default:
		return &HerdrSubagentsResult{HerdrSession: session, Subagents: []*HerdrSubagent{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("computer: cannot read the agents of %s: %w", session.named(), err)
	}
	subagents.HerdrSession = session
	return subagents, nil
}

func (self *Herdr) screen(ctx context.Context, arguments *HerdrArguments) (*HerdrScreenResult, error) {
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	read := func(source string) (string, error) {
		if !arguments.ShouldKeepColor {
			return self.client.readAgent(ctx, session.PaneID, source, 0)
		}
		text, err := self.client.readAgentColored(ctx, session.PaneID, source)
		return keepOnlyColorCodes(text), err
	}
	if arguments.LineCount <= 0 {
		text, err := read("visible")
		if err != nil {
			return nil, err
		}
		return &HerdrScreenResult{HerdrSession: session, ScreenText: text}, nil
	}
	// The last lines are cut here: herdr given a count of lines answers
	// with none.
	text, err := read("recent_unwrapped")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	lines = lines[max(len(lines)-min(arguments.LineCount, herdrMostLineCount), 0):]
	return &HerdrScreenResult{HerdrSession: session, ScreenText: strings.Join(lines, "\n")}, nil
}

// colorCode is a terminal code that selects a color or a style (SGR), and
// terminalCode any escape sequence at all.
var (
	colorCode    = regexp.MustCompile(`^\x1b\[[0-9;:]*m`)
	terminalCode = regexp.MustCompile(`^\x1b(?:\[[0-9;:?<=>]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])`)
)

// keepOnlyColorCodes keeps the codes that color a screen and drops every
// other escape sequence and carriage return, so what is shown elsewhere can
// color the text and nothing else: not move a cursor, set a title or ring
// a bell.
func keepOnlyColorCodes(text string) string {
	var builder strings.Builder
	for index := 0; index < len(text); {
		switch text[index] {
		case '\x1b':
			if code := colorCode.FindString(text[index:]); code != "" {
				builder.WriteString(code)
				index += len(code)
			} else if code := terminalCode.FindString(text[index:]); code != "" {
				index += len(code)
			} else {
				index++
			}
		case '\r':
			index++
		default:
			builder.WriteByte(text[index])
			index++
		}
	}
	return builder.String()
}

func (self *Herdr) send(ctx context.Context, arguments *HerdrArguments) (*HerdrSendResult, error) {
	if strings.TrimSpace(arguments.Text) == "" && len(arguments.HerdrFiles) == 0 {
		return nil, errors.New("computer: send needs text, or a file")
	}
	if hasControlCharacters(arguments.Text, true) {
		return nil, errors.New("computer: the text holds control characters, which would press keys rather than type; send words")
	}
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	// A session that works takes what is typed as a message in its turn:
	// Claude Code and Codex both read it while they work. One that asks
	// would take it as the answer.
	switch {
	case session.Question == nil && (session.HerdrAgentStatus == "blocked" || session.grokActivity == grokWaiting):
		return nil, fmt.Errorf("computer: %s shows something waiting for an answer that was not recognized; look at its screen", session.named())
	case session.HerdrSessionState == HerdrSessionStateAsking:
		return nil, fmt.Errorf("computer: %s is asking a question; answer it first", session.named())
	}
	if session.CodingAgentKind == CodingAgentKindCodex || session.CodingAgentKind == CodingAgentKindAntigravity || session.CodingAgentKind == CodingAgentKindGrok {
		screen, err := self.client.readAgent(ctx, session.PaneID, "visible", 0)
		if err != nil {
			return nil, fmt.Errorf("computer: cannot check what %s is waiting for: %w", session.named(), err)
		}
		if session.CodingAgentKind == CodingAgentKindCodex {
			editor := codexQuestionEditorOnScreen(screen)
			if editor.isExpanded || editor.questionCount > 0 {
				return nil, fmt.Errorf("computer: %s is asking a question; answer it first", session.named())
			}
		}
		if recognizeQuestion(session.CodingAgentKind, screen) != nil {
			return nil, fmt.Errorf("computer: %s is asking a question; answer it first", session.named())
		}
	}
	if arguments.ShouldKeepDraft {
		screen, err := self.client.readAgentColored(ctx, session.PaneID, "visible")
		if err != nil {
			return nil, fmt.Errorf("computer: cannot check whether somebody is writing in %s: %w", session.named(), err)
		}
		if self.isBeingWrittenIn(session.PaneID, session.CodingAgentKind, screen, time.Now()) {
			return nil, fmt.Errorf("computer: %s has an unfinished message or a menu open; it has to be sent, cleared or answered first", session.named())
		}
	}
	text := strings.TrimSpace(arguments.Text)
	var filePaths []string
	isEnterPressedAgain := false
	if len(arguments.HerdrFiles) > 0 {
		filePaths, err = self.writeSentFiles(arguments.HerdrFiles)
		if err != nil {
			return nil, err
		}
		var mentions string
		mentions, isEnterPressedAgain = herdrFileMentions(session.CodingAgentKind, filePaths, text != "")
		text = strings.TrimSpace(mentions + " " + text)
	}
	transcriptBeforeSend, _ := os.Stat(session.TranscriptPath)
	sentAt := time.Now()
	err = self.client.call(ctx, "agent.prompt", map[string]any{"target": session.PaneID, "text": text}, nil)
	// A prompt is typed into the pane too: its kept screen is old now.
	self.client.noteTyped(session.PaneID)
	if err != nil {
		return nil, fmt.Errorf("computer: the text may not have been typed into %s; look at its screen before sending again: %w", session.named(), err)
	}
	self.rememberSent(session.PaneID, session.CodingSessionID, arguments.Text, filePaths, sentAt, transcriptBeforeSend)
	if isEnterPressedAgain {
		time.Sleep(herdrKeyGap)
		if err := self.client.sendKeys(ctx, session.PaneID, []string{"enter"}); err != nil {
			return nil, fmt.Errorf("computer: the files were typed into %s but may not have been sent; look at its screen: %w", session.named(), err)
		}
	}
	return &HerdrSendResult{HerdrSession: session, IsSent: true, FilePaths: filePaths}, nil
}

// herdrSentFilesPath is where the files sent with a send are written, a
// directory for each send, under the person's home directory.
var herdrSentFilesPath = filepath.Join(".cache", "teanode", "herdr-files")

// herdrSentFilesKept is how long they are kept: the session reads one
// when it gets to it, which may be a while after it was sent.
const herdrSentFilesKept = 7 * 24 * time.Hour

// writeSentFiles writes the files of one send into a directory of their
// own, and clears out the directories of sends older than they are kept.
func (self *Herdr) writeSentFiles(files []*HerdrFile) ([]string, error) {
	root := filepath.Join(self.home, herdrSentFilesPath)
	if entries, err := os.ReadDir(root); err == nil {
		for _, entry := range entries {
			if info, err := entry.Info(); err == nil && entry.IsDir() && time.Since(info.ModTime()) > herdrSentFilesKept {
				_ = os.RemoveAll(filepath.Join(root, entry.Name()))
			}
		}
	}
	directory := filepath.Join(root, time.Now().UTC().Format("20060102-150405")+"-"+strings.ToLower(security.NewULID()[20:]))
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("computer: the files could not be written: %w", err)
	}
	paths := make([]string, 0, len(files))
	taken := map[string]bool{}
	for index, file := range files {
		name := herdrSentFileName(file.FileName, index)
		if taken[name] {
			name = strconv.Itoa(index+1) + "-" + name
		}
		taken[name] = true
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, file.FileContent, 0o600); err != nil {
			return nil, fmt.Errorf("computer: %s could not be written: %w", name, err)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// herdrSentFileName is a sent file's name as written: its own, kept to
// letters, digits, dots, dashes and underscores, since the path is typed
// into a prompt where a space would end it.
func herdrSentFileName(fileName string, index int) string {
	var builder strings.Builder
	for _, character := range filepath.Base(strings.ReplaceAll(fileName, "\\", "/")) {
		switch {
		case unicode.IsLetter(character) || unicode.IsDigit(character) || character == '.' || character == '-' || character == '_':
			builder.WriteRune(character)
		case builder.Len() > 0 && !strings.HasSuffix(builder.String(), "_"):
			builder.WriteRune('_')
		}
	}
	name := strings.Trim(builder.String(), "._")
	if name == "" {
		return "file-" + strconv.Itoa(index+1)
	}
	return name
}

// herdrFileMentions are the paths as the coding agent opens them unasked,
// to go before the person's words, and whether enter is pressed again after
// the prompt. Codex reads a path as it is. Claude Code asks before it reads
// a file outside its directory, but not one named with @, which it reads
// into the message. A prompt that ends with an @ name leaves Claude Code's
// list of files to pick from open, and the enter after it picks one rather
// than sending, so the names go first; with no words after them, enter is
// pressed again. One that ends with an @ picture never finishes pasting, so
// pictures sent alone go as their paths, which Claude Code attaches as
// pictures; pictures sent with other files go first, ahead of the @ names
// of the rest.
func herdrFileMentions(codingAgentKind string, filePaths []string, hasText bool) (string, bool) {
	if codingAgentKind != CodingAgentKindClaude {
		return strings.Join(filePaths, " "), false
	}
	pictures := make([]string, 0, len(filePaths))
	others := make([]string, 0, len(filePaths))
	for _, path := range filePaths {
		if isHerdrPicture(path) {
			pictures = append(pictures, path)
		} else {
			others = append(others, path)
		}
	}
	if !hasText && len(others) == 0 {
		return strings.Join(pictures, " "), false
	}
	mentions := make([]string, 0, len(filePaths))
	for _, path := range append(pictures, others...) {
		mentions = append(mentions, "@"+path)
	}
	return strings.Join(mentions, " "), !hasText
}

// isHerdrPicture says whether Claude Code attaches the file at the path as
// a picture when the path is pasted alone.
func isHerdrPicture(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

func (self *Herdr) wait(ctx context.Context, arguments *HerdrArguments) (*HerdrWaitResult, error) {
	wait := time.Duration(arguments.WaitSeconds) * time.Second
	if wait <= 0 {
		wait = 30 * time.Second
	}
	started := time.Now()
	deadline := started.Add(min(wait, herdrWaitMost))
	hasSeenWorking := false
	for {
		session, err := self.session(ctx, arguments.PaneID)
		if err != nil {
			return nil, err
		}
		// Right after a send the session may not show its turn yet; a wait
		// that returned then would say it finished before it started.
		isWorking := session.HerdrSessionState == HerdrSessionStateWorking
		if isWorking {
			hasSeenWorking = true
		} else if hasSeenWorking || session.HerdrSessionState == HerdrSessionStateAsking || time.Since(started) >= herdrWaitUnseen {
			return &HerdrWaitResult{HerdrSession: session}, nil
		}
		if time.Now().After(deadline) {
			return &HerdrWaitResult{HerdrSession: session, IsTimedOut: isWorking}, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(herdrWaitEvery):
		}
	}
}

func (self *Herdr) watch(ctx context.Context, arguments *HerdrArguments) (*HerdrSession, error) {
	if len(arguments.Origin) == 0 {
		return nil, errors.New("computer: watch needs to know whom to tell")
	}
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	self.keepWatch(session, arguments.Origin)
	// A copy: the one looked at is the one kept, which an event may be
	// carrying to the server now.
	watched := *session
	watched.IsWatched = true
	return &watched, nil
}

func (self *Herdr) keepWatch(session *HerdrSession, origin json.RawMessage) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.watches[session.PaneID] = append(self.watches[session.PaneID], &herdrWatch{
		Origin: origin, Since: time.Now(), HasSeenWorking: session.HerdrSessionState == HerdrSessionStateWorking,
	})
	self.saveWatchesLocked()
}

// hasControlCharacters says text holds a character a terminal reads as a
// key: escape, carriage return, tab, a control letter. A line break and a
// tab are allowed where they are typed as text, in a message, and not in an
// answer typed into a form, where tab moves on.
func hasControlCharacters(text string, isLineBreakAllowed bool) bool {
	for _, character := range text {
		if (character == '\n' || character == '\t') && isLineBreakAllowed {
			continue
		}
		if unicode.IsControl(character) {
			return true
		}
	}
	return false
}

// HerdrCloseResult says a session's pane was closed.
type HerdrCloseResult struct {
	HerdrSession *HerdrSession `json:"herdrSession"`
	IsClosed     bool          `json:"isClosed"`
}

// herdrSkipPermissionsFlags start each coding agent without asking before
// it acts.
var herdrSkipPermissionsFlags = map[string]string{
	CodingAgentKindClaude: "--dangerously-skip-permissions", CodingAgentKindCodex: "--yolo",
	CodingAgentKindAntigravity: "--dangerously-skip-permissions", CodingAgentKindGrok: "--always-approve",
}

// herdrResumeArguments are how each coding agent is told to go on with a
// session of before, followed by the session's id.
var herdrResumeArguments = map[string]string{
	CodingAgentKindClaude: "--resume", CodingAgentKindCodex: "resume",
	CodingAgentKindAntigravity: "--conversation", CodingAgentKindGrok: "--resume",
}

// resumedSessionIDPattern is a session's id as the coding agents make them,
// which is what may go on their command line.
var resumedSessionIdPattern = regexp.MustCompile(`^[0-9a-fA-F][0-9a-fA-F-]{7,63}$`)

// herdrAgentNamePattern is what herdr takes as an agent's name.
var herdrAgentNamePattern = regexp.MustCompile(`[^a-z0-9_-]+`)

// herdrAgentNameOf is a label in the letters herdr takes for an agent's
// name.
func herdrAgentNameOf(label string) string {
	return strings.Trim(herdrAgentNamePattern.ReplaceAllString(strings.ToLower(strings.TrimSpace(label)), "-"), "-")
}

func (self *Herdr) workspaceForOpen(ctx context.Context, directory string, agents []*herdrAgent) (string, string, error) {
	for _, agent := range agents {
		if agent.WorkspaceID != "" && filepath.Clean(cmp.Or(agent.ForegroundCwd, agent.Cwd)) == filepath.Clean(directory) {
			return agent.WorkspaceID, "new tab in the same folder", nil
		}
	}
	workspaces, err := self.client.listWorkspaces(ctx)
	if err != nil {
		return "", "", err
	}
	for _, workspace := range workspaces {
		if strings.EqualFold(strings.TrimSpace(workspace.Label), filepath.Base(directory)) {
			return workspace.WorkspaceID, "new tab in the workspace named after the folder", nil
		}
	}
	self.team.mutex.Lock()
	defer self.team.mutex.Unlock()
	now := time.Now()
	if repository := self.team.repositoryOf(ctx, directory, now); repository != "" {
		for _, agent := range agents {
			if agent.WorkspaceID != "" && self.team.repositoryOf(ctx, cmp.Or(agent.ForegroundCwd, agent.Cwd), now) == repository {
				return agent.WorkspaceID, "new tab in the same repository", nil
			}
		}
	}
	return "", "new workspace", nil
}

// open uses the named pane's defaults only for arguments left out.
// A coding agent that stops at a question as it starts (whether to trust
// the folder) is open, and asking it.
func (self *Herdr) open(ctx context.Context, arguments *HerdrArguments) (*HerdrSession, error) {
	kind := strings.ToLower(strings.TrimSpace(arguments.CodingAgentKind))
	directory := strings.TrimSpace(arguments.Directory)
	besideWorkspaceId := ""
	if strings.TrimSpace(arguments.PaneID) != "" {
		beside, err := self.session(ctx, arguments.PaneID)
		if err != nil {
			return nil, fmt.Errorf("computer: open beside which pane? %w", err)
		}
		besideWorkspaceId = beside.WorkspaceID
		if besideWorkspaceId == "" {
			return nil, fmt.Errorf("computer: cannot tell which workspace %s is in; herdr's lists could not be read", beside.named())
		}
		if directory == "" {
			directory = beside.WorkingDirectory
		}
		if kind == "" {
			kind = beside.CodingAgentKind
		}
	}
	if !slices.Contains(CodingAgentKinds, kind) {
		return nil, fmt.Errorf("computer: open which coding agent? %q is not one of %s", kind, strings.Join(CodingAgentKinds, ", "))
	}
	if directory == "" {
		return nil, errors.New("computer: open it in which directory?")
	}
	directory = resolve(self.home, directory)
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("computer: %s is not a directory on this computer", directory)
	}
	agents, err := self.client.listAgents(ctx)
	if err != nil {
		return nil, err
	}
	workspaceId, placement := besideWorkspaceId, "new tab beside the selected pane"
	if workspaceId == "" {
		workspaceId, placement, err = self.workspaceForOpen(ctx, directory, agents)
		if err != nil {
			return nil, err
		}
	}
	// A name of herdr's kind, not taken by another agent: the one asked
	// for, or else the directory's in a new workspace, and which agent it
	// is in a new tab of the directory's, where the workspace already says
	// the directory.
	label := strings.TrimSpace(arguments.AgentName)
	if label == "" && workspaceId == "" {
		label = filepath.Base(directory)
	} else if label == "" {
		label = CodingAgentName(kind)
	}
	isTaken := map[string]bool{}
	for _, agent := range agents {
		isTaken[agent.Name] = true
	}
	name := herdrAgentNameOf(label)
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		name = kind + "-" + name
	}
	base := strings.Trim(firstCharacters(name, 28), "-…")
	name = base
	for index := 2; isTaken[name]; index++ {
		name = base + "-" + strconv.Itoa(index)
	}
	var created struct {
		RootPane struct {
			PaneID string `json:"pane_id"`
		} `json:"root_pane"`
	}
	// A tab is labeled as its agent is named, so the two read as one.
	if workspaceId != "" {
		err = self.client.call(ctx, "tab.create", map[string]any{"workspace_id": workspaceId, "cwd": directory, "label": name}, &created)
	} else {
		err = self.client.call(ctx, "workspace.create", map[string]any{"cwd": directory, "label": filepath.Base(directory)}, &created)
	}
	if err != nil {
		return nil, fmt.Errorf("computer: cannot open a pane in %s: %w", directory, err)
	}
	paneId := created.RootPane.PaneID
	if paneId == "" {
		return nil, errors.New("computer: herdr opened a pane without saying which")
	}
	// A pane whose agent never started is closed, not left as a stray
	// shell in the person's herdr.
	isStarted := false
	defer func() {
		if !isStarted {
			_ = self.client.call(context.WithoutCancel(ctx), "pane.close", map[string]any{"pane_id": paneId}, nil)
		}
	}()
	start := map[string]any{"name": name, "kind": kind, "pane_id": paneId, "timeout_ms": 60000}
	var startArguments []string
	if resumed := strings.TrimSpace(arguments.ResumeCodingSessionID); resumed != "" {
		if !resumedSessionIdPattern.MatchString(resumed) {
			return nil, fmt.Errorf("computer: %q is not the id of a session", resumed)
		}
		startArguments = append(startArguments, herdrResumeArguments[kind], resumed)
	}
	if arguments.ShouldSkipPermissions {
		startArguments = append(startArguments, herdrSkipPermissionsFlags[kind])
	}
	if len(startArguments) > 0 {
		start["args"] = startArguments
	}
	// A pane just opened refuses an agent until its shell is up.
	startDeadline := time.Now().Add(herdrStartWait)
	for {
		err = self.client.call(ctx, "agent.start", start, nil)
		var refused *herdrError
		if err == nil || !errors.As(err, &refused) || refused.Code != "agent_pane_busy" || time.Now().After(startDeadline) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(herdrStartEvery):
		}
	}
	// One that stopped at a question as it started is open, and asking it.
	var refused *herdrError
	isAsking := errors.As(err, &refused) && refused.Code == "agent_not_ready"
	if err != nil && !isAsking {
		return nil, fmt.Errorf("computer: cannot start %s in %s: %w", CodingAgentName(kind), directory, err)
	}
	isStarted = true
	// Herdr names the coding agent in a pane a moment after it starts;
	// answered before, the session would read as nobody's, in no state.
	deadline := time.Now().Add(herdrOpenSettle)
	for {
		session, err := self.session(ctx, paneId)
		if session != nil {
			opened := *session
			opened.OpenPlacement = placement
			session = &opened
		}
		if (err == nil && session.CodingAgentKind != "") || time.Now().After(deadline) {
			return session, err
		}
		select {
		case <-ctx.Done():
			if session == nil {
				return nil, ctx.Err()
			}
			return session, nil
		case <-time.After(time.Second):
		}
	}
}

// focus brings a session's tab forward in herdr, so whoever sits at the
// computer sees it, and says the session as it is then.
func (self *Herdr) focus(ctx context.Context, arguments *HerdrArguments) (*HerdrSession, error) {
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	if err := self.client.focusAgent(ctx, session.PaneID); err != nil {
		return nil, fmt.Errorf("computer: cannot show %s: %w", session.named(), err)
	}
	return self.session(ctx, session.PaneID)
}

// herdrInterruptWait is how long a session has to stop once Escape is pressed.
const herdrInterruptWait = 6 * time.Second

// interrupt stops the turn a session works on, as Escape at its keyboard
// does. It is pressed once and only while the session works: at an idle
// Claude Code a second one opens the list of earlier messages, and at a
// question it is an answer.
func (self *Herdr) interrupt(ctx context.Context, arguments *HerdrArguments) (*HerdrSession, error) {
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	if session.HerdrSessionState != HerdrSessionStateWorking {
		return nil, fmt.Errorf("computer: %s is not working, so there is nothing to interrupt", session.named())
	}
	if arguments.ExpectedTurnID != "" {
		if err := self.checkInterrupt(ctx, session, arguments.ExpectedTurnID); err != nil {
			return nil, err
		}
	}
	if err := self.client.sendKeys(ctx, session.PaneID, []string{"esc"}); err != nil {
		return nil, fmt.Errorf("computer: cannot interrupt %s: %w", session.named(), err)
	}
	for deadline := time.Now().Add(herdrInterruptWait); ; {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		if screen, err := self.client.readAgent(ctx, session.PaneID, "visible", 0); err == nil && !isWorkingOnScreen(screen) {
			break
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("computer: %s got the Escape key and is still working", session.named())
		}
	}
	self.noteInterrupted(session.PaneID)
	return self.session(ctx, session.PaneID)
}

// A full refresh may have spent time reading other panes after this one.
func (self *Herdr) checkInterrupt(ctx context.Context, session *HerdrSession, expectedTurnId string) error {
	if session.CurrentTurnID != expectedTurnId {
		return errors.New("computer: the turn changed, so nothing was interrupted")
	}
	self.refreshes.Lock()
	defer self.refreshes.Unlock()
	agents, err := self.client.listAgents(ctx)
	if err != nil {
		return err
	}
	self.findCodexSessions(ctx, agents)
	self.findClaudeSessions(ctx, agents)
	self.findProcessSessions(ctx, agents)
	for _, agent := range agents {
		if agent.PaneID == session.PaneID {
			delete(self.screens, agent.PaneID)
			current := self.observe(ctx, agent, readHookReports(self.home))
			if !current.isScreenUnread && current.CurrentTurnID == expectedTurnId && current.HerdrSessionState == HerdrSessionStateWorking && isWorkingOnScreen(self.screens[agent.PaneID].screen) {
				return nil
			}
			break
		}
	}
	return errors.New("computer: cannot confirm the same turn is working, so nothing was interrupted")
}

// noteInterrupted remembers that a pane's turn was interrupted. No hook says
// so: what they said before it no longer holds.
func (self *Herdr) noteInterrupted(paneId string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.interruptedAt[paneId] = time.Now()
}

const (
	// herdrMostKeys is how many keys are pressed at once.
	herdrMostKeys = 20
	// herdrPressSettle is how long a program has to draw what a key did.
	herdrPressSettle = 500 * time.Millisecond
)

// keyNamesOf are keys as herdr calls them: "Ctrl-C" is ctrl+c. A single
// character stays as it is.
func keyNamesOf(said []string) ([]string, error) {
	if len(said) == 0 {
		return nil, errors.New("computer: which keys? such as esc, enter, tab, shift+tab, up, down, left, right, space, backspace, ctrl+c, alt+enter, f1 or a single character")
	}
	if len(said) > herdrMostKeys {
		return nil, fmt.Errorf("computer: %d keys at once are more than %d; press some, look at the screen, then press the rest", len(said), herdrMostKeys)
	}
	var keyNames []string
	for _, name := range said {
		if name = strings.TrimSpace(name); utf8.RuneCountInString(name) > 1 {
			name = strings.ToLower(name)
			for _, modifier := range []string{"ctrl", "alt", "shift"} {
				name = strings.ReplaceAll(name, modifier+"-", modifier+"+")
			}
		}
		keyNames = append(keyNames, name)
	}
	return keyNames, nil
}

// press presses keys in a session's pane, whatever it is doing, and answers
// with the screen as it is after them: the way out of a dialog or a state that
// nothing else here gets a session out of. Herdr refuses a key it does not
// know before it presses any.
func (self *Herdr) press(ctx context.Context, arguments *HerdrArguments) (*HerdrScreenResult, error) {
	keyNames, err := keyNamesOf(arguments.KeyNames)
	if err != nil {
		return nil, err
	}
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	if err := self.client.sendKeys(ctx, session.PaneID, keyNames); err != nil {
		return nil, fmt.Errorf("computer: cannot press %s in %s: %w", strings.Join(keyNames, " "), session.named(), err)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(herdrPressSettle):
	}
	if slices.ContainsFunc(keyNames, func(name string) bool { return name == "esc" || name == "escape" || name == "ctrl+c" }) {
		if screen, err := self.client.readAgent(ctx, session.PaneID, "visible", 0); err == nil && !isWorkingOnScreen(screen) {
			self.noteInterrupted(session.PaneID)
		}
	}
	pressed, err := self.screen(ctx, &HerdrArguments{PaneID: session.PaneID, ShouldKeepColor: arguments.ShouldKeepColor})
	if err != nil {
		// The keys were pressed, and may have ended the program in the pane.
		return &HerdrScreenResult{HerdrSession: session}, nil
	}
	return pressed, nil
}

// close ends a session's coding agent and its pane. Not while it works:
// a turn cut off halfway leaves its work half done.
func (self *Herdr) close(ctx context.Context, arguments *HerdrArguments) (*HerdrCloseResult, error) {
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	if session.HerdrSessionState == HerdrSessionStateWorking {
		return nil, fmt.Errorf("computer: %s is working; wait for it to finish, or interrupt it, before closing it", session.named())
	}
	if err := self.client.call(ctx, "pane.close", map[string]any{"pane_id": session.PaneID}, nil); err != nil {
		return nil, fmt.Errorf("computer: cannot close %s: %w", session.named(), err)
	}
	_, _ = self.refresh(ctx)
	return &HerdrCloseResult{HerdrSession: session, IsClosed: true}, nil
}

// herdrStep is one thing pressed into a pane while answering: keys, or text
// typed.
type herdrStep struct {
	keys []string
	text string
}

func (self *Herdr) answer(ctx context.Context, arguments *HerdrArguments) (*HerdrAnswerResult, error) {
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	paneLock := self.answeringLock(session.PaneID)
	paneLock.Lock()
	defer paneLock.Unlock()
	// Looked at again under the lock: an answer that held it may have
	// answered this question already.
	session, err = self.session(ctx, session.PaneID)
	if err != nil {
		return nil, err
	}
	question := session.Question
	if session.isScreenUnread && (session.CodingAgentKind == CodingAgentKindGrok || session.CodingAgentKind == CodingAgentKindAntigravity) {
		return nil, errors.New("computer: cannot read the question now; check the screen before answering")
	}
	if question == nil {
		return nil, fmt.Errorf("computer: %s is not asking anything now; this question was already answered or has changed", session.named())
	}
	if hasControlCharacters(arguments.FreeText, false) {
		return nil, errors.New("computer: the answer holds control characters, which would press keys in the form rather than type; send words")
	}
	if strings.TrimSpace(arguments.QuestionFingerprint) != question.QuestionFingerprint {
		return nil, fmt.Errorf("computer: this question was already answered or has changed; %s now asks %q", session.named(), firstCharacters(question.QuestionText, 120))
	}
	if len(arguments.OptionLabels) > 0 {
		if len(arguments.OptionLabels) != len(arguments.OptionNumbers) {
			return nil, errors.New("computer: give one label for each option chosen")
		}
		for index, number := range arguments.OptionNumbers {
			if !slices.ContainsFunc(question.Options, func(option HerdrQuestionOption) bool {
				return option.OptionNumber == number && option.OptionLabel == arguments.OptionLabels[index]
			}) {
				return nil, fmt.Errorf("computer: option %d of the question in %s is not %q; list it again", number, session.named(), arguments.OptionLabels[index])
			}
		}
	}
	var answeredWith string
	if question.codexQueuedQuestionId != "" {
		answeredWith, err = self.answerCodexQueuedQuestion(ctx, session.PaneID, question, arguments.OptionNumbers, arguments.FreeText)
		if err != nil {
			return nil, fmt.Errorf("computer: answering %s stopped partway; look at its screen: %w", session.named(), err)
		}
	} else {
		var steps []herdrStep
		steps, answeredWith, err = answerSteps(question, arguments.OptionNumbers, arguments.FreeText)
		if err != nil {
			return nil, err
		}
		for index, step := range steps {
			if index > 0 {
				time.Sleep(herdrKeyGap)
			}
			if step.text != "" {
				err = self.client.sendText(ctx, session.PaneID, step.text)
			} else {
				err = self.client.sendKeys(ctx, session.PaneID, step.keys)
			}
			if err != nil {
				return nil, fmt.Errorf("computer: answering %s stopped partway; look at its screen: %w", session.named(), err)
			}
		}
	}
	self.markAnswerPressed(session.PaneID, question.QuestionFingerprint)
	time.Sleep(herdrAnswerSettle)
	after, err := self.session(ctx, session.PaneID)
	if err != nil {
		return nil, err
	}
	// Several answers are reviewed before they are sent; the person chose
	// them already, so the review is submitted for them.
	if question.IsMultipleChoice && after.Question != nil && strings.Contains(after.Question.QuestionText, "Ready to submit your answers?") {
		if err := self.client.sendKeys(ctx, session.PaneID, []string{"1"}); err == nil {
			time.Sleep(herdrAnswerSettle)
			if again, err := self.session(ctx, session.PaneID); err == nil {
				after = again
			}
		}
	}
	// Some of Codex's forms move the cursor to the number pressed and wait
	// for enter (its question whether to trust a folder), where Claude
	// Code's take the number as the answer. Still the same question, with
	// the cursor on the option chosen, is one of the first kind. Claude
	// Code's are left alone: one slow to redraw would have the enter land
	// on whatever it asks next.
	if session.CodingAgentKind == CodingAgentKindCodex && after.Question != nil &&
		after.Question.QuestionFingerprint == question.QuestionFingerprint && !question.IsMultipleChoice &&
		question.codexQueuedQuestionId == "" && !question.IsFromTranscript && !question.IsNumberless && len(arguments.OptionNumbers) == 1 &&
		after.Question.CursorOptionNumber == arguments.OptionNumbers[0] && strings.TrimSpace(arguments.FreeText) == "" {
		if err := self.client.sendKeys(ctx, session.PaneID, []string{"enter"}); err == nil {
			time.Sleep(herdrAnswerSettle)
			if again, err := self.session(ctx, session.PaneID); err == nil {
				after = again
			}
		}
	}
	isAccepted := after.Question == nil || after.Question.QuestionFingerprint != question.QuestionFingerprint
	if question.codexQueuedQuestionId != "" && after.Question == nil && after.isCodexQuestionWaiting {
		// The editor still has a question whose identity is unconfirmed.
		isAccepted = false
	}
	if isAccepted {
		self.keepAnswer(question.QuestionFingerprint, answeredWith)
	}
	return &HerdrAnswerResult{HerdrSession: after, IsAnswerAccepted: isAccepted, AnsweredWith: answeredWith}, nil
}

// answeringLock is the lock that keeps answers into one pane apart.
func (self *Herdr) answeringLock(paneId string) *sync.Mutex {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	paneLock := self.answering[paneId]
	if paneLock == nil {
		paneLock = &sync.Mutex{}
		self.answering[paneId] = paneLock
	}
	return paneLock
}

func (self *Herdr) markAnswerPressed(paneId, questionFingerprint string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if appearance := self.appearances[paneId]; appearance != nil && appearanceFingerprint(appearance) == questionFingerprint {
		appearance.isAnswerPressed = true
	}
}

func (self *Herdr) keepAnswer(questionFingerprint, answeredWith string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.answers[questionFingerprint] = answeredWith
}

// answerSteps are the keys that answer a question with the options chosen,
// or with text, as the coding agents take them: a form's option is chosen
// by its number, one of several is ticked by its number and the choice
// moved on from with right, typed text goes after its option's number and
// before enter, and a question Codex asked in its history is answered by
// typing the answer as the person's next message.
func answerSteps(question *HerdrQuestion, optionNumbers []int, freeText string) ([]herdrStep, string, error) {
	freeText = strings.TrimSpace(freeText)
	byNumber := map[int]HerdrQuestionOption{}
	freeTextOptionNumber := 0
	for _, option := range question.Options {
		byNumber[option.OptionNumber] = option
		if option.HerdrOptionKind == HerdrOptionKindFreeText && freeTextOptionNumber == 0 {
			freeTextOptionNumber = option.OptionNumber
		}
	}
	// Text alone means the option that takes text.
	if len(optionNumbers) == 0 && freeText != "" {
		if freeTextOptionNumber == 0 {
			return nil, "", errors.New("computer: this question takes no typed answer; choose one of its options")
		}
		optionNumbers = []int{freeTextOptionNumber}
	}
	if len(optionNumbers) == 0 {
		return nil, "", errors.New("computer: choose an option, by its number")
	}
	var chosen []HerdrQuestionOption
	for _, number := range optionNumbers {
		option, ok := byNumber[number]
		if !ok {
			return nil, "", fmt.Errorf("computer: the question has no option %d", number)
		}
		if option.HerdrOptionKind == HerdrOptionKindFreeText && freeText == "" {
			return nil, "", fmt.Errorf("computer: option %d takes text; say what to type", number)
		}
		chosen = append(chosen, option)
	}
	described := make([]string, 0, len(chosen))
	for _, option := range chosen {
		if option.HerdrOptionKind == HerdrOptionKindFreeText {
			described = append(described, strconv.Quote(freeText))
			continue
		}
		described = append(described, strconv.Itoa(option.OptionNumber)+". "+option.OptionLabel)
	}
	answeredWith := strings.Join(described, ", ")

	if question.IsFromTranscript {
		typed := freeText
		if chosen[0].HerdrOptionKind != HerdrOptionKindFreeText || typed == "" {
			labels := make([]string, 0, len(chosen))
			for _, option := range chosen {
				if option.HerdrOptionKind == HerdrOptionKindFreeText {
					labels = append(labels, freeText)
					continue
				}
				labels = append(labels, option.OptionLabel)
			}
			typed = strings.Join(labels, ", ")
		}
		// The labels come from the history file, and are typed as they are.
		if hasControlCharacters(typed, false) {
			return nil, "", errors.New("computer: the option holds control characters, which would press keys rather than type; answer it at the keyboard")
		}
		return []herdrStep{{text: typed}, {keys: []string{"enter"}}}, answeredWith, nil
	}
	if question.isGrokTrust {
		if len(chosen) != 1 {
			return nil, "", errors.New("computer: choose one trust option")
		}
		key := "n"
		if chosen[0].OptionNumber == 1 {
			key = "y"
		}
		return []herdrStep{{keys: []string{key}}}, answeredWith, nil
	}
	if question.IsNumberless {
		if len(chosen) != 1 || chosen[0].HerdrOptionKind != HerdrOptionKindChoice {
			return nil, "", errors.New("computer: this question takes one of its options")
		}
		key, distance := "down", chosen[0].OptionNumber-question.CursorOptionNumber
		if distance < 0 {
			key, distance = "up", -distance
		}
		var keys []string
		for range distance {
			keys = append(keys, key)
		}
		return []herdrStep{{keys: append(keys, "enter")}}, answeredWith, nil
	}
	for _, option := range chosen {
		if option.OptionNumber > 9 {
			return nil, "", fmt.Errorf("computer: option %d cannot be chosen by its number; answer it at the keyboard", option.OptionNumber)
		}
	}
	if question.IsMultipleChoice {
		var steps []herdrStep
		for _, option := range chosen {
			if option.HerdrOptionKind != HerdrOptionKindChoice {
				return nil, "", errors.New("computer: a question that takes several answers is answered with its options only")
			}
			steps = append(steps, herdrStep{keys: []string{strconv.Itoa(option.OptionNumber)}})
		}
		return append(steps, herdrStep{keys: []string{"right"}}), answeredWith, nil
	}
	if len(chosen) != 1 {
		return nil, "", errors.New("computer: this question takes one answer")
	}
	option := chosen[0]
	if option.HerdrOptionKind == HerdrOptionKindFreeText {
		return []herdrStep{{keys: []string{strconv.Itoa(option.OptionNumber)}}, {text: freeText}, {keys: []string{"enter"}}}, answeredWith, nil
	}
	return []herdrStep{{keys: []string{strconv.Itoa(option.OptionNumber)}}}, answeredWith, nil
}
