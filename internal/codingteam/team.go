package codingteam

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
)

// The person's coding sessions as a team: which project each belongs to, what
// it does, what it needs, how much of each plan is left, and how loaded each
// computer is. Read from the computers when somebody looks, and kept for a
// moment; only the projects and what waits in them are stored.
// docs/subsystems/coding-team.md.

const (
	// teamReportWait is how long a computer's report is waited for: the first
	// after a start reads the end of every history file.
	teamReportWait = 20 * time.Second

	// teamReportKept is how long a report is used again, so that several
	// screens open at once ask a computer once.
	teamReportKept = 4 * time.Second

	// teamReportStale is how long the last report of a computer that does not
	// answer still stands for it.
	teamReportStale = 10 * time.Minute

	// teamSilentAfter is how long a session may work without writing a line
	// before it needs a look, teamIdleAfter how long one may wait, with a goal
	// it has not met, and teamForgottenAfter how long one without.
	teamSilentAfter    = 30 * time.Minute
	teamIdleAfter      = 10 * time.Minute
	teamForgottenAfter = 24 * time.Hour

	// teamLowPercent is the use of a plan from which it is called low.
	teamLowPercent = 90
)

// Why a session needs a look.
const (
	TeamAttentionAsking        = "asking"
	TeamAttentionGoalFailed    = "goal_failed"
	TeamAttentionIdleWithGoal  = "idle_with_goal"
	TeamAttentionSilent        = "silent"
	TeamAttentionForgotten     = "forgotten"
	TeamAttentionChangesMerged = "changes_merged"
)

// CodingTeam is everything on one page.
type CodingTeam struct {
	ObservedAt time.Time       `json:"observedAt"`
	Accounts   []*TeamAccount  `json:"accounts"`
	Computers  []*TeamComputer `json:"computers"`
	Projects   []*TeamProject  `json:"projects"`
	// OtherSessions belong to no project.
	OtherSessions []*TeamSession `json:"otherSessions"`
	// SuggestedProjects are repositories several of them work on.
	SuggestedProjects []*SuggestedProject        `json:"suggestedProjects"`
	Assignments       []*models.CodingAssignment `json:"assignments"`
	// WaitingQuestionCount is every question that waits, shown or held back.
	WaitingQuestionCount int `json:"waitingQuestionCount"`
}

// SuggestedProject is a repository that several sessions of no project work
// on, and what a project of them would be called.
type SuggestedProject struct {
	ProjectName string `json:"projectName"`
	// RepositoryMatch is what puts its sessions in the project: one of its
	// SessionMatches.
	RepositoryMatch string `json:"repositoryMatch"`
	SessionCount    int    `json:"sessionCount"`
}

// TeamAccount is a sign-in to a coding agent, wherever it is signed in.
type TeamAccount struct {
	AccountKey       string                        `json:"accountKey"`
	CodingAgentKind  string                        `json:"codingAgentKind"`
	AccountEmail     string                        `json:"accountEmail"`
	OrganizationName string                        `json:"organizationName"`
	PlanName         string                        `json:"planName"`
	ComputerNames    []string                      `json:"computerNames"`
	SessionCount     int                           `json:"sessionCount"`
	UsageObservedAt  *time.Time                    `json:"usageObservedAt"`
	UsageWindows     []*computer.CodingUsageWindow `json:"usageWindows"`
	// IsUsageLow says a limit of its plan is nearly used up.
	IsUsageLow bool `json:"isUsageLow"`
	// IsUsedUp says a limit is used up, and UsedUpUntil when it begins again,
	// nil when that is not known.
	IsUsedUp    bool       `json:"isUsedUp"`
	UsedUpUntil *time.Time `json:"usedUpUntil"`
}

// TeamComputer is one computer and how loaded it is.
type TeamComputer struct {
	ComputerName        string `json:"computerName"`
	SessionCount        int    `json:"sessionCount"`
	WorkingSessionCount int    `json:"workingSessionCount"`
	// IsProgramTooOld says its program does not report any of this yet, and
	// IsAnswering that it answered just now.
	IsProgramTooOld bool                     `json:"isProgramTooOld"`
	IsAnswering     bool                     `json:"isAnswering"`
	ComputerHealth  *computer.ComputerHealth `json:"computerHealth"`
	// ComputerSamples are how busy its processor was in the last hour, the
	// oldest first, as far as it was looked at.
	ComputerSamples []*ComputerSample `json:"computerSamples"`
	// areSessionsKnown says it listed its sessions just now: herdr may be down
	// on a computer that answers, and then none of them is gone.
	areSessionsKnown bool
}

// TeamSession is one coding session and what it does.
type TeamSession struct {
	transcriptPath    string
	ComputerName      string `json:"computerName"`
	PaneID            string `json:"paneId"`
	PaneName          string `json:"paneName"`
	WorkspaceLabel    string `json:"workspaceLabel"`
	TabLabel          string `json:"tabLabel"`
	CodingAgentKind   string `json:"codingAgentKind"`
	CodingSessionID   string `json:"codingSessionId"`
	HerdrSessionState string `json:"herdrSessionState"`
	WorkingDirectory  string `json:"workingDirectory"`
	RepositoryURL     string `json:"repositoryUrl"`
	AccountKey        string `json:"accountKey"`
	// SessionName is what to call it: the name of its task, or its pane's.
	SessionName string `json:"sessionName"`
	IsLead      bool   `json:"isLead"`
	// RetiringAssignmentID is set while it retires, which is that it is closed
	// once it is done; canceling the assignment keeps it open.
	RetiringAssignmentID string `json:"retiringAssignmentId"`
	GoalText             string `json:"goalText"`
	CodingGoalState      string `json:"codingGoalState"`
	GoalReason           string `json:"goalReason"`
	// LastAgentText is the last thing it said, in Markdown.
	LastAgentText   string     `json:"lastAgentText"`
	LastAgentTextAt *time.Time `json:"lastAgentTextAt"`
	// LastAgentOpeningText is how that begins, for a row of a list: a
	// paragraph in words, with links and emphasis but never a table, a list or
	// a heading.
	LastAgentOpeningText string        `json:"lastAgentOpeningText"`
	LastWrittenAt        *time.Time    `json:"lastWrittenAt"`
	Changes              []*TeamChange `json:"changes"`
	RunningCommandCount  int           `json:"runningCommandCount"`
	OldestCommandAt      *time.Time    `json:"oldestCommandAt"`
	RunningSubagentCount int           `json:"runningSubagentCount"`
	// TeamAttention is why it needs a look, empty when it does not.
	TeamAttention string `json:"teamAttention"`
	// LeadAttention is the same for what its lead is told and puts right, so
	// that the person need not look.
	LeadAttention string `json:"leadAttention"`
	// ProgressFraction is how far it says it is with its work, from 0 to 1, nil
	// when it has not said; ProgressText is where that is, in a few words.
	ProgressFraction   *float64   `json:"progressFraction"`
	ProgressText       string     `json:"progressText"`
	ProgressReportedAt *time.Time `json:"progressReportedAt"`
	// Question is the form it waits on, on its screen.
	Question *computer.HerdrQuestion `json:"question"`
	// isReported says its computer reported what it does, goal and all.
	isReported bool
}

// TeamChange is a pull or merge request a session worked on.
type TeamChange struct {
	ChangeLabel string `json:"changeLabel"`
	ChangeURL   string `json:"changeUrl"`
}

// TeamProject is a project with its sessions, the lead first.
type TeamProject struct {
	Project  *models.CodingProject `json:"project"`
	Sessions []*TeamSession        `json:"sessions"`
	// ProjectFolders is where a new session may be opened: the folders its
	// sessions work in, the most used first.
	ProjectFolders []*ProjectFolder `json:"projectFolders"`
	// IsLeadMissing says a lead was chosen and is not running, on a computer
	// that answers.
	IsLeadMissing       bool `json:"isLeadMissing"`
	WorkingSessionCount int  `json:"workingSessionCount"`
	AttentionCount      int  `json:"attentionCount"`
	// ShownQuestions are the questions to answer now, and LaterQuestionCount
	// how many are held back until one of them is answered.
	ShownQuestions     []*TeamQuestion `json:"shownQuestions"`
	LaterQuestionCount int             `json:"laterQuestionCount"`

	// ProgressFraction is how far the whole project is, from 0 to 1, by what its
	// lead says, nil when it has not; ProgressChange how much further than at
	// ChangeSinceAt, which is when the person last looked or a day ago. It is
	// below zero when more work was found.
	ProgressFraction *float64   `json:"progressFraction"`
	ProgressChange   *float64   `json:"progressChange"`
	ChangeSinceAt    *time.Time `json:"changeSinceAt"`
	// IsPaused says nobody works on it since a plan is used up, and PausedUntil
	// when that begins again, nil when that is not known.
	IsPaused    bool       `json:"isPaused"`
	PausedUntil *time.Time `json:"pausedUntil"`
	// ChangeCounts is nil until its pull and merge requests were read, which
	// goes on behind the page.
	ChangeCounts *TeamChangeCounts `json:"changeCounts"`
	// PictureURL is where to load the picture its lead shared, empty without one.
	PictureURL string `json:"pictureUrl"`
}

// TeamQuestion is a question with the words to call it by.
type TeamQuestion struct {
	// QuestionLabel is the project's key and the question's number, as KIT-7.
	QuestionLabel string                 `json:"questionLabel"`
	ProjectName   string                 `json:"projectName"`
	Question      *models.CodingQuestion `json:"question"`
}

// keptTeamReport is what a computer last reported.
type keptTeamReport struct {
	report   *computer.CodingTeamReport
	sessions []*computer.HerdrSession
	isTooOld bool
	// areSessionsKnown says herdr listed its sessions.
	areSessionsKnown bool
	observedAt       time.Time
}

// teamView is what the computers say now: the material of every answer here.
type teamView struct {
	transferring     map[*TeamSession]bool
	reservedAccounts map[string]bool
	restarts         map[string]bool
	reserved         map[*TeamSession]bool
	observedAt       time.Time
	projects         []*models.CodingProject
	sessions         []*TeamSession
	computers        []*TeamComputer
	accounts         []*TeamAccount
	// projectOf is the project each session belongs to.
	projectOf map[*TeamSession]*models.CodingProject
}

// teamReportOf is one computer's report, asked now unless one was a moment
// ago. The bool says it answered.
func (self *Team) teamReportOf(ctx context.Context, agentId string, attached *Computer, now time.Time, refresh bool) (*keptTeamReport, bool) {
	key := agentId + "\x00" + attached.Name
	kept := self.lastTeamReport(key)
	if !refresh && kept != nil && now.Sub(kept.observedAt) < teamReportKept {
		return kept, true
	}
	fresh := &keptTeamReport{isTooOld: !attached.HasFeature(computer.FeatureCodingTeam)}
	var sessionsErr, reportErr error
	var waitGroup sync.WaitGroup
	waitGroup.Add(1)
	go func() {
		defer deferutil.Recover()
		defer waitGroup.Done()
		var sessions *[]*computer.HerdrSession
		if sessions, sessionsErr = askHerdr[[]*computer.HerdrSession](ctx, attached, "herdr_list", &computer.HerdrArguments{}, ListWait); sessionsErr == nil {
			fresh.sessions, fresh.areSessionsKnown = *sessions, true
		}
	}()
	if !fresh.isTooOld {
		fresh.report, reportErr = askHerdr[computer.CodingTeamReport](ctx, attached, "herdr_team", &computer.HerdrArguments{}, teamReportWait)
	}
	waitGroup.Wait()
	// A computer without herdr running still reports itself and its accounts.
	if reportErr != nil || (sessionsErr != nil && fresh.report == nil) {
		log.Debugf("cannot read the coding team on %q: %v", attached.Name, errors.Join(sessionsErr, reportErr))
		if kept != nil && now.Sub(kept.observedAt) < teamReportStale {
			return kept, false
		}
		return nil, false
	}
	fresh.observedAt = time.Now()
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	if fresh.report != nil {
		self.noteComputerLoad(key, fresh.report.Health, fresh.observedAt)
	}
	self.teamReports[key] = fresh
	return fresh, true
}

// lastTeamReport is the report kept under a key, or nil.
func (self *Team) lastTeamReport(key string) *keptTeamReport {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	if self.teamReports == nil {
		self.teamReports = map[string]*keptTeamReport{}
	}
	// Never changed once it is in the map, so it can be read without the lock.
	return self.teamReports[key]
}

// forgetTeamReports has the next look ask the computers again, after something
// was typed into a session.
func (self *Team) forgetTeamReports(agentId string) {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	for key, kept := range self.teamReports {
		if strings.HasPrefix(key, agentId+"\x00") {
			older := *kept
			older.observedAt = older.observedAt.Add(-teamReportKept)
			self.teamReports[key] = &older
		}
	}
}

// viewTeam asks every computer at once and puts each session in its project.
func (self *Team) viewTeam(ctx context.Context, agentId string) (*teamView, error) {
	return self.viewTeamForCaller(ctx, agentId, "")
}

// Ask the caller's computer again before attributing work to a conversation.
func (self *Team) viewTeamForCaller(ctx context.Context, agentId, computerName string) (*teamView, error) {
	view := &teamView{observedAt: time.Now(), projectOf: map[*TeamSession]*models.CodingProject{}}
	var progress []*models.CodingProgress
	var open []*models.CodingAssignment
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if view.projects, err = tx.ListCodingProjects(agentId); err != nil {
			return err
		}
		if progress, err = tx.ListCodingProgress(agentId); err != nil {
			return err
		}
		open, err = tx.ListOpenCodingAssignments()
		return err
	}); err != nil {
		return nil, err
	}
	attached := self.sessions.Computers(agentId)
	reports := make([]*keptTeamReport, len(attached))
	isAnswering := make([]bool, len(attached))
	var waitGroup sync.WaitGroup
	for index, one := range attached {
		waitGroup.Add(1)
		go func() {
			defer deferutil.Recover()
			defer waitGroup.Done()
			reports[index], isAnswering[index] = self.teamReportOf(ctx, agentId, one, view.observedAt, strings.EqualFold(computerName, one.Name))
		}()
	}
	waitGroup.Wait()
	for index, one := range attached {
		view.add(one.Name, reports[index], isAnswering[index])
		view.computers[len(view.computers)-1].ComputerSamples = self.computerSamplesOf(agentId + "\x00" + one.Name)
	}
	view.addProgress(progress)
	view.restarts = map[string]bool{}
	view.reserved = map[*TeamSession]bool{}
	view.reservedAccounts = map[string]bool{}
	view.transferring = map[*TeamSession]bool{}
	for _, assignment := range open {
		if assignment.AgentID != agentId {
			continue
		}
		if assignment.Transfer != nil || assignment.SourcePaneID != "" {
			view.transferring[view.session(assignment.SourceComputerName, assignment.SourcePaneID)] = true
			view.transferring[view.session(assignment.ComputerName, assignment.PaneID)] = true
		}
		if assignment.Transfer != nil {
			view.reservedAccounts[assignment.Transfer.TargetAccountKey] = true
		}
		if assignment.Transfer != nil && assignment.Transfer.IsFreshStart {
			view.restarts[assignment.Transfer.ProjectID] = true
		}
		view.reserved[view.session(assignment.ComputerName, assignment.PaneID)] = true
		for _, session := range view.sessions {
			if assignment.AssignmentStatus == models.CodingAssignmentWaitingToRetire && isAssignmentTo(assignment, agentId, session) {
				session.RetiringAssignmentID = assignment.ID
			}
		}
	}
	view.sortIntoProjects()
	return view, nil
}

// add puts one computer's report into the view.
func (self *teamView) add(computerName string, kept *keptTeamReport, isAnswering bool) {
	one := &TeamComputer{ComputerName: computerName, IsAnswering: isAnswering, ComputerSamples: []*ComputerSample{}}
	self.computers = append(self.computers, one)
	if kept == nil {
		return
	}
	one.IsProgramTooOld, one.areSessionsKnown = kept.isTooOld, kept.areSessionsKnown
	reported := map[string]*computer.CodingSessionReport{}
	if kept.report != nil {
		one.ComputerHealth = kept.report.Health
		for _, session := range kept.report.Sessions {
			reported[session.PaneID] = session
		}
	}
	for _, listed := range kept.sessions {
		session := &TeamSession{
			transcriptPath: listed.TranscriptPath, ComputerName: computerName, PaneID: listed.PaneID, PaneName: PaneNameOf(listed), WorkspaceLabel: listed.WorkspaceLabel, TabLabel: listed.TabLabel,
			CodingAgentKind: listed.CodingAgentKind, CodingSessionID: listed.CodingSessionID, HerdrSessionState: listed.HerdrSessionState,
			WorkingDirectory: listed.WorkingDirectory, Question: listed.Question, Changes: []*TeamChange{},
		}
		session.SessionName = session.PaneName
		if report := reported[listed.PaneID]; report != nil {
			session.isReported = true
			if report.TaskName != "" {
				session.SessionName = report.TaskName
			}
			session.RepositoryURL, session.AccountKey = report.RepositoryURL, report.AccountKey
			session.GoalText, session.CodingGoalState, session.GoalReason = report.GoalText, report.CodingGoalState, report.GoalReason
			session.LastAgentText, session.LastAgentTextAt = LinkNumbers(report.LastAgentText, report.RepositoryURL), report.LastAgentTextAt
			session.LastAgentOpeningText = LinkNumbers(messageOpeningOf(report.LastAgentText), report.RepositoryURL)
			session.LastWrittenAt = report.LastWrittenAt
			session.RunningCommandCount, session.OldestCommandAt = report.RunningCommandCount, report.OldestCommandAt
			session.RunningSubagentCount = report.RunningSubagentCount
			for _, changeUrl := range report.ChangeURLs {
				if label := changeLabelOf(changeUrl); label != "" {
					session.Changes = append(session.Changes, &TeamChange{ChangeLabel: label, ChangeURL: changeUrl})
				}
			}
		}
		one.SessionCount++
		if session.HerdrSessionState == computer.HerdrSessionStateWorking {
			one.WorkingSessionCount++
		}
		self.sessions = append(self.sessions, session)
	}
	if kept.report == nil {
		return
	}
	for _, account := range kept.report.Accounts {
		self.addAccount(computerName, account)
	}
}

// addAccount puts an account in the view once, with the newest usage any of
// its computers says.
func (self *teamView) addAccount(computerName string, reported *computer.CodingAccount) {
	index := slices.IndexFunc(self.accounts, func(account *TeamAccount) bool { return account.AccountKey == reported.AccountKey })
	if index < 0 {
		self.accounts = append(self.accounts, &TeamAccount{AccountKey: reported.AccountKey, CodingAgentKind: reported.CodingAgentKind, AccountEmail: reported.AccountEmail,
			OrganizationName: reported.OrganizationName, PlanName: reported.PlanName, ComputerNames: []string{}, UsageWindows: []*computer.CodingUsageWindow{}})
		index = len(self.accounts) - 1
	}
	account := self.accounts[index]
	account.ComputerNames = append(account.ComputerNames, computerName)
	if reported.UsageObservedAt == nil || (account.UsageObservedAt != nil && !reported.UsageObservedAt.After(*account.UsageObservedAt)) {
		return
	}
	account.UsageObservedAt, account.UsageWindows, account.IsUsageLow = reported.UsageObservedAt, []*computer.CodingUsageWindow{}, false
	account.IsUsedUp, account.UsedUpUntil = false, nil
	for _, window := range reported.UsageWindows {
		one := *window
		one.Forecast = nil
		one.HasReset = one.ResetsAt != nil && one.ResetsAt.Before(self.observedAt)
		account.UsageWindows = append(account.UsageWindows, &one)
		account.IsUsageLow = account.IsUsageLow || (!one.HasReset && one.UsedPercent >= teamLowPercent)
		if !one.HasReset && one.UsedPercent >= 100 {
			account.IsUsedUp = true
			// Work goes on once the last of the limits begins again.
			if one.ResetsAt != nil && (account.UsedUpUntil == nil || one.ResetsAt.After(*account.UsedUpUntil)) {
				account.UsedUpUntil = one.ResetsAt
			}
		}
	}
}

// sortIntoProjects gives each session its project and says which needs a look.
func (self *teamView) sortIntoProjects() {
	sessionCounts := map[string]int{}
	for _, session := range self.sessions {
		sessionCounts[session.AccountKey]++
		session.TeamAttention = teamAttentionOf(session, self.observedAt)
	}
	for _, account := range self.accounts {
		account.SessionCount = sessionCounts[account.AccountKey]
	}
	for _, project := range self.projects {
		if lead := leadOf(project, self.sessions); lead != nil && self.projectOf[lead] == nil {
			lead.IsLead = true
			self.projectOf[lead] = project
		}
	}
	for _, session := range self.sessions {
		if self.projectOf[session] != nil {
			continue
		}
		best := 0
		for _, project := range self.projects {
			if strength := matchStrength(project, session); strength > best {
				best = strength
				self.projectOf[session] = project
			}
		}
	}
	for _, project := range self.projects {
		if leadOf(project, self.sessions) == nil {
			continue
		}
		for _, session := range self.sessions {
			if self.projectOf[session] == project && !session.IsLead && isGoalAttention(session.TeamAttention) {
				session.TeamAttention, session.LeadAttention = "", session.TeamAttention
			}
		}
	}
	// The lead first, then by name: an order that followed what each does moved
	// a session away while it was looked at.
	slices.SortStableFunc(self.sessions, func(left, right *TeamSession) int {
		if left.IsLead != right.IsLead {
			if left.IsLead {
				return -1
			}
			return 1
		}
		return cmp.Or(strings.Compare(strings.ToLower(left.SessionName), strings.ToLower(right.SessionName)),
			strings.Compare(left.ComputerName, right.ComputerName), strings.Compare(left.PaneID, right.PaneID))
	})
}

// sessionsOf is a project's sessions, the lead first; those of no project for
// nil.
func (self *teamView) sessionsOf(project *models.CodingProject) []*TeamSession {
	found := []*TeamSession{}
	for _, session := range self.sessions {
		if self.projectOf[session] == project {
			found = append(found, session)
		}
	}
	return found
}

// session is the session in a pane, or nil.
func (self *teamView) session(computerName, paneId string) *TeamSession {
	for _, session := range self.sessions {
		if strings.EqualFold(session.ComputerName, computerName) && session.PaneID == paneId {
			return session
		}
	}
	return nil
}

// isAnswering says whether a computer listed its sessions just now, so that one
// that is not there is gone.
func (self *teamView) isAnswering(computerName string) bool {
	return slices.ContainsFunc(self.computers, func(one *TeamComputer) bool {
		return strings.EqualFold(one.ComputerName, computerName) && one.IsAnswering && one.areSessionsKnown
	})
}

func (self *teamView) isProgramTooOld(computerName string) bool {
	return slices.ContainsFunc(self.computers, func(one *TeamComputer) bool {
		return strings.EqualFold(one.ComputerName, computerName) && one.IsProgramTooOld
	})
}

// leadOf is a project's lead among sessions: the one that carries on the
// conversation the person chose, wherever its pane is now, or else the one in
// the pane they chose, which began a new conversation. A pane that was gone, or
// is in another directory, is somebody else's now.
func leadOf(project *models.CodingProject, sessions []*TeamSession) *TeamSession {
	if project.LeadComputerName == "" {
		return nil
	}
	var inPane *TeamSession
	for _, session := range sessions {
		if !strings.EqualFold(session.ComputerName, project.LeadComputerName) {
			continue
		}
		if project.LeadCodingSessionID != "" && session.CodingSessionID == project.LeadCodingSessionID {
			return session
		}
		isSamePlace := project.LeadWorkingDirectory == "" || homeAsTilde(session.WorkingDirectory) == homeAsTilde(project.LeadWorkingDirectory)
		if session.PaneID == project.LeadPaneID && project.LeadMissingSince == nil && isSamePlace {
			inPane = session
		}
	}
	return inPane
}

// The strengths of what puts a session in a project: the label of its
// workspace says it outright, a directory is closer than a repository, and the
// longer of two of a kind is the closer.
const (
	matchByWorkspace = 1 << 20
	matchByDirectory = 1 << 10
)

// matchStrength is how closely a project's matches fit a session, zero when
// none does.
func matchStrength(project *models.CodingProject, session *TeamSession) int {
	best := 0
	repository := strings.ToLower(strings.TrimPrefix(session.RepositoryURL, "https://"))
	directory := homeAsTilde(session.WorkingDirectory)
	for _, match := range project.SessionMatches {
		match = strings.TrimSpace(match)
		strength := 0
		switch {
		case match == "":
		case strings.HasPrefix(match, "~") || strings.HasPrefix(match, "/"):
			if isPathUnder(directory, homeAsTilde(match)) {
				strength = matchByDirectory + len(match)
			}
		case isRepositoryMatch(match):
			if isPathUnder(repository, strings.ToLower(match)) {
				strength = min(len(match), matchByDirectory-1)
			}
		case strings.EqualFold(match, strings.TrimSpace(session.WorkspaceLabel)):
			strength = matchByWorkspace
		}
		best = max(best, strength)
	}
	return best
}

// isRepositoryMatch says a match names a repository, or an owner of several:
// a host with a dot in it, and a path.
func isRepositoryMatch(match string) bool {
	host, _, hasPath := strings.Cut(match, "/")
	return hasPath && strings.Contains(host, ".") && !strings.Contains(match, " ")
}

func isPathUnder(path, above string) bool {
	above = strings.TrimSuffix(above, "/")
	return above != "" && (path == above || strings.HasPrefix(path, above+"/"))
}

// homeAsTilde says a path under a home directory from ~, since the same
// project is under another home on another computer.
func homeAsTilde(path string) string {
	for _, homes := range []string{"/home/", "/Users/"} {
		if rest, isUnder := strings.CutPrefix(path, homes); isUnder {
			_, below, hasBelow := strings.Cut(rest, "/")
			if !hasBelow {
				return "~"
			}
			return "~/" + below
		}
	}
	return path
}

// teamAttentionOf is why a session needs a look, or empty.
func teamAttentionOf(session *TeamSession, now time.Time) string {
	isLongerThan := func(at *time.Time, wait time.Duration) bool { return at != nil && now.Sub(*at) > wait }
	switch session.HerdrSessionState {
	case computer.HerdrSessionStateAsking:
		return TeamAttentionAsking
	case computer.HerdrSessionStateWorking:
		if isLongerThan(session.LastWrittenAt, teamSilentAfter) {
			return TeamAttentionSilent
		}
		return ""
	}
	switch {
	case session.CodingGoalState == computer.CodingGoalStateFailed:
		return TeamAttentionGoalFailed
	case session.CodingGoalState == computer.CodingGoalStateActive && session.RunningCommandCount == 0 && session.RunningSubagentCount == 0 && isLongerThan(session.LastWrittenAt, teamIdleAfter):
		return TeamAttentionIdleWithGoal
	case isLongerThan(session.LastWrittenAt, teamForgottenAfter):
		return TeamAttentionForgotten
	}
	return ""
}

// isGoalAttention says a session needs a look for its goal: one that is blocked
// or was left. That is its lead's to put right.
func isGoalAttention(attention string) bool {
	return attention == TeamAttentionGoalFailed || attention == TeamAttentionIdleWithGoal || attention == TeamAttentionChangesMerged
}

// changeLabelOf is a pull or merge request's number as its service writes it,
// from the address of its page; empty for another address.
func changeLabelOf(changeUrl string) string {
	page, err := url.Parse(changeUrl)
	if err != nil || page.Scheme != "https" {
		return ""
	}
	for path, mark := range map[string]string{"/pull/": "#", "/-/merge_requests/": "!"} {
		if _, after, isChange := strings.Cut(page.Path, path); isChange {
			number, _, _ := strings.Cut(after, "/")
			if _, err := strconv.Atoi(number); err == nil {
				return mark + number
			}
		}
	}
	return ""
}

// CodingTeam is the person's coding sessions as a team.
func (self *Team) CodingTeam(ctx context.Context, agentId string) (*CodingTeam, error) {
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return nil, err
	}
	var questions []*models.CodingQuestion
	var assignments []*models.CodingAssignment
	projects := make([]*TeamProject, 0, len(view.projects))
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		samples, err := tx.ListUsageSamples(agentId, "", view.observedAt.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		forecastAccounts(view.accounts, samples, view.observedAt, false)
		if questions, err = tx.ListCodingQuestions(agentId, "", models.CodingQuestionWaiting, 0); err != nil {
			return err
		}
		if assignments, err = tx.ListCodingAssignments(agentId, view.observedAt.Add(-time.Hour)); err != nil {
			return err
		}
		owner, err := ownerOf(tx, agentId)
		if err != nil {
			return err
		}
		projects = projects[:0]
		for _, project := range view.projects {
			one := self.teamProjectOf(view, project, questions, midnightOf(owner, view.observedAt))
			if err := fillProgressChange(tx, one, changeSince(project, view.observedAt)); err != nil {
				return err
			}
			projects = append(projects, one)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	self.refreshProjectWork(agentId, view)
	team := &CodingTeam{ObservedAt: view.observedAt, Accounts: append([]*TeamAccount{}, view.accounts...), Computers: append([]*TeamComputer{}, view.computers...),
		Projects: projects, OtherSessions: view.sessionsOf(nil), Assignments: assignments, WaitingQuestionCount: len(questions)}
	team.SuggestedProjects = suggestedProjects(team.OtherSessions)
	return team, nil
}

// suggestedProjectsMost is how many projects are suggested at once.
const suggestedProjectsMost = 3

// suggestedProjects are the repositories that more than one of the sessions
// work on, those with the most sessions first.
func suggestedProjects(sessions []*TeamSession) []*SuggestedProject {
	suggested := []*SuggestedProject{}
	byRepository := map[string]*SuggestedProject{}
	for _, session := range sessions {
		repository := strings.TrimPrefix(session.RepositoryURL, "https://")
		if !isRepositoryMatch(repository) {
			continue
		}
		key := strings.ToLower(repository)
		if byRepository[key] == nil {
			byRepository[key] = &SuggestedProject{ProjectName: path.Base(repository), RepositoryMatch: repository}
			suggested = append(suggested, byRepository[key])
		}
		byRepository[key].SessionCount++
	}
	suggested = slices.DeleteFunc(suggested, func(each *SuggestedProject) bool { return each.SessionCount < 2 })
	slices.SortFunc(suggested, func(left, right *SuggestedProject) int {
		return cmp.Or(right.SessionCount-left.SessionCount, strings.Compare(left.RepositoryMatch, right.RepositoryMatch))
	})
	return suggested[:min(len(suggested), suggestedProjectsMost)]
}

// teamProjectOf is one project of the view, with the questions that wait in
// it. The person's day began at midnight.
func (self *Team) teamProjectOf(view *teamView, project *models.CodingProject, questions []*models.CodingQuestion, midnight time.Time) *TeamProject {
	one := &TeamProject{Project: project, Sessions: view.sessionsOf(project), ShownQuestions: []*TeamQuestion{}}
	one.ProjectFolders = projectFoldersOf(one.Sessions)
	hasLead := false
	for _, session := range one.Sessions {
		hasLead = hasLead || session.IsLead
		if session.HerdrSessionState == computer.HerdrSessionStateWorking {
			one.WorkingSessionCount++
		}
		if session.TeamAttention != "" {
			one.AttentionCount++
		}
		for _, attention := range []*string{&session.TeamAttention, &session.LeadAttention} {
			if len(session.Changes) > 0 && *attention == TeamAttentionIdleWithGoal && self.areChangesMerged(project.AgentID, session) {
				*attention = TeamAttentionChangesMerged
			}
		}
	}
	one.IsLeadMissing = project.LeadComputerName != "" && !hasLead && view.isAnswering(project.LeadComputerName)
	shown, laterCount := shownCodingQuestions(project, questions, time.Now())
	for _, question := range shown {
		one.ShownQuestions = append(one.ShownQuestions, teamQuestionOf(project, question))
	}
	one.LaterQuestionCount = laterCount
	one.ProgressFraction = view.progressOf(project)
	one.IsPaused, one.PausedUntil = view.pausedUntil(project)
	one.ChangeCounts = self.changeCountsOf(project.AgentID, project, one.Sessions, midnight)
	if project.PictureAttachmentID != "" {
		one.PictureURL = api.AgentAttachmentPath(project.PictureAttachmentID)
	}
	return one
}

func isCodingQuestionPostponed(question *models.CodingQuestion, now time.Time) bool {
	return question.PostponedAt != nil && now.Sub(*question.PostponedAt) < codingQuestionPutOff
}

// shownCodingQuestions are the project's questions to answer now, out of the
// waiting ones in their order, and how many are held back: every urgent one,
// and the first of the rest up to the project's number. One the person put off
// is held back for a while, however few there are.
func shownCodingQuestions(project *models.CodingProject, waiting []*models.CodingQuestion, now time.Time) ([]*models.CodingQuestion, int) {
	var shown []*models.CodingQuestion
	laterCount, shownCount := 0, 0
	for _, question := range waiting {
		switch {
		case question.ProjectID != project.ID:
		case question.IsUrgent:
			shown = append(shown, question)
		case isCodingQuestionPostponed(question, now):
			laterCount++
		case shownCount < project.QuestionsShownMost:
			shown = append(shown, question)
			shownCount++
		default:
			laterCount++
		}
	}
	return shown, laterCount
}

func teamQuestionOf(project *models.CodingProject, question *models.CodingQuestion) *TeamQuestion {
	return &TeamQuestion{QuestionLabel: fmt.Sprintf("%s-%d", project.ProjectKey, question.QuestionNumber), ProjectName: project.ProjectName, Question: question}
}
