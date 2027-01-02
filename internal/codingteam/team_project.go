package codingteam

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// ErrTeamRefused is wrapped by every refusal about the coding team that the
// caller can do something about; its words say what.
var ErrTeamRefused = errorprefix.New("codingteam: the coding team refuses this")

type teamRefused struct{ message string }

func (self *teamRefused) Error() string        { return self.message }
func (self *teamRefused) Is(target error) bool { return target == ErrTeamRefused }

func teamRefusal(format string, arguments ...any) error {
	return &teamRefused{message: fmt.Sprintf(format, arguments...)}
}

// teamStorageError keeps the words of what the storage refuses.
func teamStorageError(err error) error {
	if errors.Is(err, db.ErrInvalidArguments) {
		return teamRefusal("%s", strings.TrimPrefix(errorprefix.ForPerson(err), errorprefix.ForPerson(db.ErrInvalidArguments)+": "))
	}
	return err
}

// defaultCommonQuestions are what a new project offers to ask its lead.
var defaultCommonQuestions = []string{"What's left?", "PR status, with links", "Does anything need me?", "When can it merge?", "Continue"}

// The states of a piece of a project's work.
const (
	TeamWorkMerging    = "merging"
	TeamWorkOpen       = "open"
	TeamWorkInWork     = "in_work"
	TeamWorkNotStarted = "not_started"
	TeamWorkMerged     = "merged"
)

// TeamWorkItem is a pull request, a merge request or a ticket of a project,
// and how far it is.
type TeamWorkItem struct {
	ReadyCommit   string `json:"readyCommit"`
	ProofText     string `json:"proofText"`
	headCommit    string
	TeamWorkState string `json:"teamWorkState"`
	// ItemLabel is its number as its service writes it, #12 or !12.
	ItemLabel         string     `json:"itemLabel"`
	ItemTitle         string     `json:"itemTitle"`
	ItemURL           string     `json:"itemUrl"`
	IsChange          bool       `json:"isChange"`
	IsDraft           bool       `json:"isDraft"`
	HasConflict       bool       `json:"hasConflict"`
	ChangeChecksState string     `json:"changeChecksState"`
	UpdatedAt         *time.Time `json:"updatedAt"`
	MergedAt          *time.Time `json:"mergedAt"`
	// The session that works on it, empty when none does.
	SessionName  string `json:"sessionName"`
	ComputerName string `json:"computerName"`
	PaneID       string `json:"paneId"`
}

// CodingProjectPage is one project whole.
type CodingProjectPage struct {
	AllowedAccountKeys []string                    `json:"allowedAccountKeys"`
	AccountChoices     []*CodingAccountChoice      `json:"accountChoices"`
	Suggestions        []*CodingSuggestion         `json:"suggestions"`
	FreshStartNotice   string                      `json:"freshStartNotice"`
	LeadMessages       []*models.CodingLeadMessage `json:"leadMessages"`
	LeadWaitingCount   int                         `json:"leadWaitingCount"`
	TeamProject        *TeamProject                `json:"teamProject"`
	// SinceAt is the moment the page tells of changes from: when the person
	// last looked, or a day ago.
	SinceAt time.Time `json:"sinceAt"`
	// WorkItems are what is left, and what was merged since SinceAt.
	WorkItems []*TeamWorkItem `json:"workItems"`
	// WorkFailures say, for each repository whose work could not be read, why.
	WorkFailures []string `json:"workFailures"`
	// IsWorkTruncated says there is more open than is listed.
	IsWorkTruncated bool `json:"isWorkTruncated"`
	// MetGoalSessionNames are the sessions that met their goal since SinceAt.
	MetGoalSessionNames []string `json:"metGoalSessionNames"`
	AnsweredPromptCount int      `json:"answeredPromptCount"`
	// Activity is its past day.
	Activity *ProjectActivity `json:"activity"`
}

type keptTeamWork struct {
	work   *computer.RepositoryWork
	err    error
	since  time.Time
	readAt time.Time
	// isReadAgain says it is being read again behind a screen.
	isReadAgain bool
}

const (
	// teamWorkKept is how long a repository's work is used again.
	teamWorkKept = 2 * time.Minute
	// teamWorkForgotten is how long a screen may be shown it while it is
	// read again.
	teamWorkForgotten = time.Hour
	// teamWorkSpan is how far back merged changes are asked for, whatever
	// span is wanted, so that what is kept answers every page.
	teamWorkSpan = 7 * 24 * time.Hour
)

// CodingProjectPage reads one project: its sessions, its questions, and what
// is left to do in its repositories, telling of changes since a moment, or
// since the person last looked. A screen that asks again by itself takes the
// work as it was read last, isKeptWorkEnough, and gets the new one next time:
// reading it takes seconds.
func (self *Team) CodingProjectPage(ctx context.Context, agentId, projectId string, since *time.Time, isKeptWorkEnough bool) (*CodingProjectPage, error) {
	return self.readCodingProjectPage(ctx, agentId, projectId, since, isKeptWorkEnough, "")
}

func (self *Team) readCodingProjectPage(ctx context.Context, agentId, projectId string, since *time.Time, isKeptWorkEnough bool, requestedId string) (*CodingProjectPage, error) {
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return nil, err
	}
	project, err := findCodingProject(view.projects, projectId)
	if err != nil {
		return nil, err
	}
	page := &CodingProjectPage{SinceAt: view.observedAt.Add(-24 * time.Hour), WorkFailures: []string{}, MetGoalSessionNames: []string{}}
	if since == nil {
		since = project.LastLookedAt
	}
	if since != nil && since.Before(view.observedAt) {
		page.SinceAt = *since
		// A project not looked at for weeks tells of the last week.
		if oldest := view.observedAt.Add(-teamWorkSpan); page.SinceAt.Before(oldest) {
			page.SinceAt = oldest
		}
	}
	sessions := view.sessionsOf(project)
	// The graph always covers a day, even on a second visit today.
	activityStart := view.observedAt.Add(-changeSinceMost)
	workSince := page.SinceAt
	if activityStart.Before(workSince) {
		workSince = activityStart
	}
	page.WorkItems, page.WorkFailures, page.IsWorkTruncated = self.projectWork(ctx, agentId, project, sessions, workSince, isKeptWorkEnough)
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		questions, err := tx.ListCodingQuestions(agentId, project.ID, models.CodingQuestionWaiting, 0)
		if err != nil {
			return err
		}
		page.LeadWaitingCount, err = tx.CountWaitingLeadMessages(agentId, project.ID)
		if err != nil {
			return err
		}
		if _, page.AnsweredPromptCount, err = tx.ListCodingPrompts(agentId, project.ID, 1, 0); err != nil {
			return err
		}
		owner, err := ownerOf(tx, agentId)
		if err != nil {
			return err
		}
		samples, err := tx.ListCodingProjectSamples(project.ID, activityStart)
		if err != nil {
			return err
		}
		if err := fillReadyChanges(tx, agentId, project.ID, page); err != nil {
			return err
		}
		page.Activity = activityOf(samples, page.WorkItems, view.observedAt)
		page.TeamProject = self.teamProjectOf(view, project, questions, midnightOf(owner, view.observedAt))
		readings, err := tx.ListUsageSamples(agentId, "", view.observedAt.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		forecastAccounts(view.accounts, readings, view.observedAt, false)
		open, err := tx.ListCodingAssignments(agentId, view.observedAt)
		if err != nil {
			return err
		}
		if err := view.rememberAccounts(tx, project); err != nil {
			return err
		}
		view.suggestions(page, project, open, questions, requestedId)
		return fillProgressChange(tx, page.TeamProject, page.SinceAt)
	}); err != nil {
		return nil, err
	}
	page.WorkItems = slices.DeleteFunc(page.WorkItems, func(item *TeamWorkItem) bool {
		return item.TeamWorkState == TeamWorkMerged && !item.MergedAt.After(page.SinceAt)
	})
	for _, session := range sessions {
		if session.CodingGoalState == computer.CodingGoalStateMet && session.LastWrittenAt != nil && session.LastWrittenAt.After(page.SinceAt) {
			page.MetGoalSessionNames = append(page.MetGoalSessionNames, session.SessionName)
		}
	}
	return page, nil
}

// findCodingProject is a project by its id, its key or its name.
func findCodingProject(projects []*models.CodingProject, said string) (*models.CodingProject, error) {
	said = strings.TrimSpace(said)
	names := make([]string, 0, len(projects))
	for _, project := range projects {
		if project.ID == said || strings.EqualFold(project.ProjectKey, said) || strings.EqualFold(project.ProjectName, said) {
			return project, nil
		}
		names = append(names, project.ProjectName)
	}
	if len(projects) == 0 {
		return nil, teamRefusal("there is no project yet; make one first")
	}
	return nil, teamRefusal("there is no project %q; the projects are %s", said, strings.Join(names, ", "))
}

// repositoriesOf are the repositories of a project: those its sessions work in
// and those its matches name whole.
func repositoriesOf(project *models.CodingProject, sessions []*TeamSession) []string {
	var repositories []string
	add := func(repositoryUrl string) {
		if repositoryUrl != "" && !slices.ContainsFunc(repositories, func(each string) bool { return strings.EqualFold(each, repositoryUrl) }) {
			repositories = append(repositories, repositoryUrl)
		}
	}
	for _, match := range project.SessionMatches {
		if match = strings.TrimSpace(match); isRepositoryMatch(match) && strings.Count(strings.Trim(match, "/"), "/") >= 2 {
			// A group on a GitLab server looks the same as a repository; it is
			// one when a session works in it, which adds it below.
			if strings.HasPrefix(strings.ToLower(match), "github.com/") {
				add("https://" + strings.Trim(match, "/"))
			}
		}
	}
	for _, session := range sessions {
		add(session.RepositoryURL)
	}
	return repositories
}

// projectWork reads the work of a project's repositories, each on a computer
// with a session in it, and says who works on what.
func (self *Team) projectWork(ctx context.Context, agentId string, project *models.CodingProject, sessions []*TeamSession, since time.Time, isKeptWorkEnough bool) ([]*TeamWorkItem, []string, bool) {
	repositories := repositoriesOf(project, sessions)
	works := make([]*computer.RepositoryWork, len(repositories))
	failures := make([]error, len(repositories))
	slots := make(chan struct{}, 4)
	done := make(chan struct{})
	for index, repositoryUrl := range repositories {
		go func() {
			defer deferutil.Recover()
			slots <- struct{}{}
			defer func() { <-slots; done <- struct{}{} }()
			failures[index] = deferutil.Protect(func() (err error) {
				works[index], err = self.repositoryWork(ctx, agentId, repositoryUrl, 0, sessions, time.Now().Add(-teamWorkSpan), isKeptWorkEnough)
				return err
			})
		}()
	}
	for range repositories {
		<-done
	}
	items, said, isTruncated := []*TeamWorkItem{}, []string{}, false
	for index, work := range works {
		if work == nil {
			if failures[index] != nil {
				said = append(said, strings.TrimPrefix(repositories[index], "https://")+": "+errorprefix.ForPerson(failures[index]))
			}
			continue
		}
		isTruncated = isTruncated || work.IsTruncated
		items = append(items, workItemsOf(work, sessions, since)...)
	}
	order := map[string]int{TeamWorkMerging: 0, TeamWorkOpen: 1, TeamWorkInWork: 2, TeamWorkNotStarted: 3, TeamWorkMerged: 4}
	slices.SortStableFunc(items, func(first, second *TeamWorkItem) int { return order[first.TeamWorkState] - order[second.TeamWorkState] })
	return items, said, isTruncated
}

func (self *Team) keptRepositoryWork(key string) *keptTeamWork {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	if self.teamWork == nil {
		self.teamWork = map[string]*keptTeamWork{}
	}
	return self.teamWork[key]
}

func (self *keptTeamWork) coversQuery(runId int64, since time.Time) bool {
	if runId > 0 {
		return !self.readAt.Before(since)
	}
	return !self.since.After(since)
}

// repositoryWork asks the computers with a session in a repository for its
// work, one after another until one that is signed in answers.
func (self *Team) repositoryWork(ctx context.Context, agentId, repositoryUrl string, changeNumber int, sessions []*TeamSession, since time.Time, isKeptWorkEnough bool) (*computer.RepositoryWork, error) {
	return self.readRepositoryWork(ctx, agentId, computer.HerdrArguments{RepositoryURL: repositoryUrl, ChangeNumber: changeNumber}, sessions, since, time.Now(), isKeptWorkEnough)
}

func (self *Team) readRepositoryWork(ctx context.Context, agentId string, query computer.HerdrArguments, sessions []*TeamSession, since, now time.Time, isKeptWorkEnough bool) (*computer.RepositoryWork, error) {
	repositoryUrl, changeNumber := query.RepositoryURL, query.ChangeNumber
	key := agentId + "\x00" + repositoryUrl
	if query.RunID > 0 {
		key += fmt.Sprintf("\x00run%d", query.RunID)
	} else if changeNumber > 0 {
		key += fmt.Sprintf("\x00%d", changeNumber)
	}
	kept := self.keptRepositoryWork(key)
	// A fresh watch can be for a rerun of the same workflow.
	if kept != nil && kept.coversQuery(query.RunID, since) {
		age := time.Since(kept.readAt)
		if age < teamWorkKept {
			return kept.work, kept.err
		}
		if isKeptWorkEnough && kept.work != nil && age < teamWorkForgotten {
			self.readWorkAgain(kept, func(ctx context.Context) {
				_, _ = self.readRepositoryWork(ctx, agentId, query, sessions, since, time.Now(), false)
			})
			return kept.work, nil
		}
	}
	var asked []*Computer
	all := self.sessions.Computers(agentId)
	supportsQuery := func(one *Computer) bool { return one.HasFeature(computer.FeatureCodingTeam) }
	if query.RunID > 0 {
		supportsQuery = canReadRuns
	}
	for _, isInRepository := range []bool{true, false} {
		for _, one := range all {
			hasSession := slices.ContainsFunc(sessions, func(session *TeamSession) bool {
				return session.ComputerName == one.Name && strings.EqualFold(session.RepositoryURL, repositoryUrl)
			})
			if hasSession == isInRepository && supportsQuery(one) {
				asked = append(asked, one)
			}
		}
	}
	read := &keptTeamWork{since: since}
	if len(asked) == 0 {
		if query.RunID > 0 {
			return nil, teamRefusal(updateForRun)
		}
		read.err = errorprefix.New("codingteam: no computer that answers can read it")
	}
	query.MergedSince = &since
	var refused *computer.RepositoryWork
	for _, one := range asked {
		work, err := askHerdr[computer.RepositoryWork](ctx, one, "herdr_work", &query, 50*time.Second)
		if err == nil {
			if query.RunID > 0 {
				// Use the same observation time on every tick that reuses this answer.
				work.ReadAt = now
				if work.AskedRun == nil || work.AskedRun.IsUnavailable {
					refused = work
					continue
				}
			}
			read.work, read.err = work, nil
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		read.err = err
	}
	// A computer that timed out may be the only one signed in.
	if read.work == nil && read.err == nil {
		read.work = refused
	}
	read.readAt = time.Now()
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	for each, old := range self.teamWork {
		if time.Since(old.readAt) > teamWorkForgotten {
			delete(self.teamWork, each)
		}
	}
	self.teamWork[key] = read
	return read.work, read.err
}

// readWorkAgain reads kept work once more behind the screen that is shown it.
func (self *Team) readWorkAgain(kept *keptTeamWork, read func(ctx context.Context)) {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	if kept.isReadAgain {
		return
	}
	kept.isReadAgain = true
	self.waitGroup.Add(1)
	go func() {
		defer self.waitGroup.Done()
		defer deferutil.Recover()
		ctx, cancel := context.WithTimeout(self.ctx, 3*time.Minute)
		defer cancel()
		read(ctx)
		self.teamMutex.Lock()
		defer self.teamMutex.Unlock()
		kept.isReadAgain = false
	}()
}

// areChangesMerged says every change a session worked on is known to be
// merged, from the work read last.
func (self *Team) areChangesMerged(agentId string, session *TeamSession) bool {
	self.teamMutex.Lock()
	defer self.teamMutex.Unlock()
	kept := self.teamWork[agentId+"\x00"+session.RepositoryURL]
	if kept == nil || kept.work == nil {
		return false
	}
	for _, change := range session.Changes {
		if !slices.ContainsFunc(kept.work.MergedChanges, func(merged *computer.RepositoryChange) bool { return merged.ChangeURL == change.ChangeURL }) {
			return false
		}
	}
	return true
}

var ticketMention = regexp.MustCompile(`#(\d{1,7})\b`)

// workItemsOf turns a repository's work into items with how far each is and
// which session works on it: a change by the session that opened it, a ticket
// by the session whose name, goal or last words mention its number.
func workItemsOf(work *computer.RepositoryWork, sessions []*TeamSession, since time.Time) []*TeamWorkItem {
	give := func(item *TeamWorkItem, session *TeamSession) {
		if session != nil {
			item.SessionName, item.ComputerName, item.PaneID = session.SessionName, session.ComputerName, session.PaneID
		}
	}
	sessionByChange := map[string]*TeamSession{}
	sessionByTicket := map[string]*TeamSession{}
	for _, session := range sessions {
		for _, change := range session.Changes {
			if sessionByChange[change.ChangeURL] == nil || session.HerdrSessionState == computer.HerdrSessionStateWorking {
				sessionByChange[change.ChangeURL] = session
			}
		}
		if session.IsLead || !strings.EqualFold(session.RepositoryURL, work.RepositoryURL) || session.CodingGoalState == computer.CodingGoalStateMet {
			continue
		}
		for _, mention := range ticketMention.FindAllStringSubmatch(session.SessionName+" "+session.GoalText, -1) {
			if sessionByTicket[mention[1]] == nil {
				sessionByTicket[mention[1]] = session
			}
		}
	}
	var items []*TeamWorkItem
	describe := func(change *computer.RepositoryChange, state string) *TeamWorkItem {
		item := &TeamWorkItem{headCommit: change.HeadCommit, TeamWorkState: state, ItemLabel: changeLabelOf(change.ChangeURL), ItemTitle: change.ChangeTitle, ItemURL: change.ChangeURL, IsChange: true,
			IsDraft: change.IsDraft, HasConflict: change.HasConflict, ChangeChecksState: change.ChangeChecksState, UpdatedAt: change.UpdatedAt, MergedAt: change.MergedAt}
		give(item, sessionByChange[change.ChangeURL])
		return item
	}
	for _, change := range work.OpenChanges {
		state := TeamWorkOpen
		if change.IsMergingItself {
			state = TeamWorkMerging
		}
		items = append(items, describe(change, state))
		// A ticket an open change names is in work.
		for _, mention := range ticketMention.FindAllStringSubmatch(change.ChangeTitle, -1) {
			if sessionByTicket[mention[1]] == nil {
				sessionByTicket[mention[1]] = &TeamSession{}
			}
		}
	}
	for _, issue := range work.OpenIssues {
		label := fmt.Sprint(issue.IssueNumber)
		item := &TeamWorkItem{TeamWorkState: TeamWorkNotStarted, ItemLabel: "#" + label, ItemTitle: issue.IssueTitle, ItemURL: issue.IssueURL, UpdatedAt: issue.UpdatedAt}
		if session := sessionByTicket[label]; session != nil {
			item.TeamWorkState = TeamWorkInWork
			give(item, session)
		}
		items = append(items, item)
	}
	for _, change := range work.MergedChanges {
		if change.MergedAt != nil && change.MergedAt.After(since) {
			items = append(items, describe(change, TeamWorkMerged))
		}
	}
	return items
}

// CodingProjectChange is what to change of a project; what is nil stays.
type CodingProjectChange struct {
	AllowedAccountKeys            *[]string
	ProjectName                   *string
	ProjectKey                    *string
	SessionMatches                *[]string
	LeadComputerName              *string
	LeadPaneID                    *string
	IsLeadKeptRunning             *bool
	QuestionAsker                 *string
	QuestionsShownMost            *int
	CommonQuestions               *[]string
	LeadMessageMinutes            *int
	StatusUpdateMinutes           *int
	CommandPromptPolicy           *string
	IsAskingBeforeDelete          *bool
	IsAskingBeforeSudoOrForcePush *bool
}

// loosensPrompts says whether a change lets commands run that the project as
// it is would have asked the person about.
func (self *CodingProjectChange) loosensPrompts(project *models.CodingProject) bool {
	isAlwaysYes := project.CommandPromptPolicy == models.CodingCommandPromptAlwaysYes
	if self.CommandPromptPolicy != nil && models.CodingCommandPromptPolicy(strings.TrimSpace(*self.CommandPromptPolicy)) == models.CodingCommandPromptAlwaysYes && !isAlwaysYes {
		return true
	}
	return (self.IsAskingBeforeDelete != nil && !*self.IsAskingBeforeDelete && project.IsAskingBeforeDelete) ||
		(self.IsAskingBeforeSudoOrForcePush != nil && !*self.IsAskingBeforeSudoOrForcePush && project.IsAskingBeforeSudoOrForcePush) ||
		// What belongs to a project that says yes gets the yes too.
		(isAlwaysYes && self.SessionMatches != nil && !slices.Equal(*self.SessionMatches, project.SessionMatches)) ||
		(isAlwaysYes && self.changesLead(project) && *self.LeadPaneID != "")
}

func (self *CodingProjectChange) changesLead(project *models.CodingProject) bool {
	return self.LeadPaneID != nil && (*self.LeadPaneID != project.LeadPaneID || (self.LeadComputerName != nil && *self.LeadComputerName != project.LeadComputerName))
}

// SaveCodingProject changes a project, or makes one when projectId is empty.
// isPersonsTap says the person did it on a screen of their own, which letting
// commands run without a question needs: a coding session holds the person's
// command line token, and must not loosen its own checks with it.
func (self *Team) SaveCodingProject(ctx context.Context, agentId, projectId string, change *CodingProjectChange, isPersonsTap bool) (*models.CodingProject, error) {
	project := &models.CodingProject{AgentID: agentId, LeadMessageMinutes: 10, SessionMatches: []string{}, QuestionAsker: models.CodingQuestionAskerSession, QuestionsShownMost: 3,
		CommonQuestions: slices.Clone(defaultCommonQuestions), CommandPromptPolicy: models.CodingCommandPromptAsk, IsAskingBeforeDelete: true, IsAskingBeforeSudoOrForcePush: true}
	var projects []*models.CodingProject
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		projects, err = tx.ListCodingProjects(agentId)
		return err
	}); err != nil {
		return nil, err
	}
	if projectId = strings.TrimSpace(projectId); projectId != "" {
		found, err := findCodingProject(projects, projectId)
		if err != nil {
			return nil, err
		}
		project, projectId = found, found.ID
	} else {
		for _, each := range projects {
			project.SortOrder = max(project.SortOrder, each.SortOrder+1)
		}
	}
	if change.loosensPrompts(project) && !isPersonsTap {
		return nil, teamRefusal("letting commands run without a question is the person's own to turn on or widen, on the dashboard or in the phone app, in the settings of the project; everything else can be changed here")
	}
	// The lead's conversation and directory are read from its session, so that
	// it is found again when its pane changes.
	var lead *TeamSession
	isLeadChanged := change.changesLead(project)
	if isLeadChanged && *change.LeadPaneID != "" {
		computerName := project.LeadComputerName
		if change.LeadComputerName != nil {
			computerName = *change.LeadComputerName
		}
		view, err := self.viewTeam(ctx, agentId)
		if err != nil {
			return nil, err
		}
		if lead, err = view.find(computerName, *change.LeadPaneID); err != nil {
			return nil, err
		}
		if holder := view.projectOf[lead]; holder != nil && lead.IsLead && holder.ID != projectId {
			return nil, teamRefusal("%s is the lead of %s already", lead.SessionName, holder.ProjectName)
		}
	}
	modify := func(project *models.CodingProject) error {
		if change.AllowedAccountKeys != nil {
			project.AllowedAccountKeys = append([]string{}, (*change.AllowedAccountKeys)...)
		}
		if change.ProjectName != nil {
			project.ProjectName = strings.TrimSpace(*change.ProjectName)
		}
		if change.ProjectKey != nil {
			project.ProjectKey = projectKeyOf(*change.ProjectKey, nil)
		}
		if project.ProjectKey == "" {
			project.ProjectKey = projectKeyOf(project.ProjectName, projects)
		}
		if change.SessionMatches != nil {
			project.SessionMatches = cleanMatches(*change.SessionMatches)
		}
		switch {
		case lead != nil:
			project.LeadComputerName, project.LeadPaneID, project.LeadCodingSessionID = lead.ComputerName, lead.PaneID, lead.CodingSessionID
			project.LeadWorkingDirectory, project.LeadCodingAgentKind, project.LeadMissingSince = lead.WorkingDirectory, lead.CodingAgentKind, nil
		case isLeadChanged:
			project.LeadComputerName, project.LeadPaneID, project.LeadCodingSessionID = "", "", ""
			project.LeadWorkingDirectory, project.LeadCodingAgentKind, project.LeadMissingSince = "", "", nil
		}
		setTo(&project.IsLeadKeptRunning, change.IsLeadKeptRunning)
		setTo(&project.QuestionsShownMost, change.QuestionsShownMost)
		setTo(&project.LeadMessageMinutes, change.LeadMessageMinutes)
		setTo(&project.StatusUpdateMinutes, change.StatusUpdateMinutes)
		setTo(&project.IsAskingBeforeDelete, change.IsAskingBeforeDelete)
		setTo(&project.IsAskingBeforeSudoOrForcePush, change.IsAskingBeforeSudoOrForcePush)
		if change.QuestionAsker != nil {
			project.QuestionAsker = models.CodingQuestionAsker(strings.TrimSpace(*change.QuestionAsker))
		}
		if change.CommandPromptPolicy != nil {
			project.CommandPromptPolicy = models.CodingCommandPromptPolicy(strings.TrimSpace(*change.CommandPromptPolicy))
		}
		if change.CommonQuestions != nil {
			project.CommonQuestions = cleanMatches(*change.CommonQuestions)
		}
		for _, each := range projects {
			if each.ID != project.ID && each.ProjectKey == project.ProjectKey {
				return teamRefusal("%s has the key %s already; choose another", each.ProjectName, project.ProjectKey)
			}
		}
		return nil
	}
	var saved *models.CodingProject
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if projectId != "" {
			saved, err = tx.UpdateCodingProject(agentId, projectId, modify)
			return err
		}
		if err := modify(project); err != nil {
			return err
		}
		saved, err = tx.CreateCodingProject(project)
		return err
	}); err != nil {
		return nil, teamStorageError(err)
	}
	if saved.CommandPromptPolicy == models.CodingCommandPromptAlwaysYes {
		self.answerWaitingPrompts(agentId, saved.ID)
	}
	return saved, nil
}

func setTo[Value any](field *Value, value *Value) {
	if value != nil {
		*field = *value
	}
}

// cleanMatches are the lines a person wrote, without the empty and the double.
func cleanMatches(said []string) []string {
	cleaned := []string{}
	for _, each := range said {
		each = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(each), "https://"))
		if each != "" && !slices.Contains(cleaned, each) {
			cleaned = append(cleaned, each)
		}
	}
	return cleaned
}

// projectKeyOf is a short key from a name, which a person says and types: its
// first word, or the first three letters of a long one, in upper case and not
// one another project has.
func projectKeyOf(name string, taken []*models.CodingProject) string {
	base := ""
	for _, letter := range strings.ToUpper(name) {
		if letter >= 'A' && letter <= 'Z' || letter >= '0' && letter <= '9' && base != "" {
			base += string(letter)
		} else if len(base) >= 3 {
			break
		}
	}
	if len(base) > 6 {
		base = base[:3]
	}
	if base == "" {
		base = "P"
	}
	candidate := base
	for index := 2; slices.ContainsFunc(taken, func(project *models.CodingProject) bool { return project.ProjectKey == candidate }); index++ {
		candidate = fmt.Sprintf("%s%d", base, index)
	}
	return candidate
}

// DeleteCodingProject takes a project away with its questions. The sessions
// stay as they are.
func (self *Team) DeleteCodingProject(ctx context.Context, agentId, projectId string) error {
	return self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		projects, err := tx.ListCodingProjects(agentId)
		if err != nil {
			return err
		}
		project, err := findCodingProject(projects, projectId)
		if err != nil {
			return err
		}
		return tx.DeleteCodingProject(agentId, project.ID)
	})
}

// OrderCodingProjects puts the projects in the order given; those left out
// follow in the order they had.
func (self *Team) OrderCodingProjects(ctx context.Context, agentId string, projectIds []string) ([]*models.CodingProject, error) {
	var ordered []*models.CodingProject
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		projects, err := tx.ListCodingProjects(agentId)
		if err != nil {
			return err
		}
		var wanted []*models.CodingProject
		for _, projectId := range projectIds {
			project, err := findCodingProject(projects, projectId)
			if err != nil {
				return err
			}
			if !slices.Contains(wanted, project) {
				wanted = append(wanted, project)
			}
		}
		for _, project := range projects {
			if !slices.Contains(wanted, project) {
				wanted = append(wanted, project)
			}
		}
		for index, project := range wanted {
			if project.SortOrder == index {
				continue
			}
			if _, err := tx.UpdateCodingProject(agentId, project.ID, func(project *models.CodingProject) error {
				project.SortOrder = index
				return nil
			}); err != nil {
				return err
			}
		}
		ordered, err = tx.ListCodingProjects(agentId)
		return err
	}); err != nil {
		return nil, err
	}
	return ordered, nil
}

// MarkCodingProjectLooked notes that the person looked at a project now.
func (self *Team) MarkCodingProjectLooked(ctx context.Context, agentId, projectId string) error {
	return self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		_, err := tx.UpdateCodingProject(agentId, projectId, func(project *models.CodingProject) error {
			now := time.Now()
			project.LastLookedAt = &now
			return nil
		})
		return err
	})
}

// PublishCodingFacts replaces the figures a project shows with those its
// sessions give: a label and a value each, whatever matters to that project.
func (self *Team) PublishCodingFacts(ctx context.Context, agentId, projectSaid string, factRows []models.FeedFactRow) (*models.CodingProject, error) {
	rows := []models.FeedFactRow{}
	for _, row := range factRows {
		row.FactLabel, row.FactValue = strings.TrimSpace(row.FactLabel), strings.TrimSpace(row.FactValue)
		if row.FactLabel == "" || row.FactValue == "" {
			return nil, teamRefusal("each figure needs a label and a value")
		}
		if len([]rune(row.FactLabel)) > FeedLabelCharacters || len([]rune(row.FactValue)) > FeedFactCharacters {
			return nil, teamRefusal("a label is at most %d characters and a value at most %d", FeedLabelCharacters, FeedFactCharacters)
		}
		rows = append(rows, row)
	}
	var published *models.CodingProject
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		projects, err := tx.ListCodingProjects(agentId)
		if err != nil {
			return err
		}
		project, err := findCodingProject(projects, projectSaid)
		if err != nil {
			return err
		}
		published, err = tx.UpdateCodingProject(agentId, project.ID, func(project *models.CodingProject) error {
			now := time.Now()
			project.FactRows, project.FactsPublishedAt = rows, &now
			return nil
		})
		return err
	}); err != nil {
		return nil, teamStorageError(err)
	}
	return published, nil
}

// AskCodingLead types a question or an instruction into a project's lead. A
// lead at work reads it in its turn.
func (self *Team) AskCodingLead(ctx context.Context, agentId, projectId, text string) (*TeamSession, error) {
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return nil, err
	}
	project, err := findCodingProject(view.projects, projectId)
	if err != nil {
		return nil, err
	}
	if project.LeadComputerName == "" {
		return nil, teamRefusal("%s has no lead; choose one in its settings", project.ProjectName)
	}
	lead := leadOf(project, view.sessions)
	if lead == nil {
		return nil, teamRefusal("the lead of %s is not running on %s now", project.ProjectName, project.LeadComputerName)
	}
	if _, err := self.sessions.Send(ctx, agentId, lead.ComputerName, &computer.HerdrArguments{PaneID: lead.PaneID, Text: typableText(text)}); err != nil {
		return nil, teamRefusal("%s", errorprefix.ForPerson(err))
	}
	self.forgetTeamReports(agentId)
	return lead, nil
}

// find is the session somebody means by a computer and a pane's id, its
// name, or the name of its task; the computer may be left out where the name
// is enough.
func (self *teamView) find(computerName, said string) (*TeamSession, error) {
	computerName, said = strings.TrimSpace(computerName), strings.TrimSpace(said)
	if said == "" {
		return nil, teamRefusal("say which session, by its name or its pane")
	}
	var found []*TeamSession
	for _, isSame := range []func(*TeamSession) bool{
		func(session *TeamSession) bool { return session.CodingSessionID == said },
		func(session *TeamSession) bool { return session.PaneID == said },
		func(session *TeamSession) bool { return strings.EqualFold(session.SessionName, said) },
		func(session *TeamSession) bool { return strings.EqualFold(session.PaneName, said) },
	} {
		for _, session := range self.sessions {
			if (computerName == "" || strings.EqualFold(session.ComputerName, computerName)) && isSame(session) {
				found = append(found, session)
			}
		}
		if len(found) > 0 {
			break
		}
	}
	switch len(found) {
	case 0:
		return nil, teamRefusal("there is no session %q%s now; overview lists them by name", said, onComputer(computerName))
	case 1:
		return found[0], nil
	}
	described := make([]string, 0, len(found))
	for _, session := range found {
		described = append(described, fmt.Sprintf("%s on %s (pane %s)", session.SessionName, session.ComputerName, session.PaneID))
	}
	return nil, teamRefusal("several sessions are called %q: %s; say the computer and the pane", said, strings.Join(described, ", "))
}

func onComputer(computerName string) string {
	if computerName == "" {
		return ""
	}
	return " on " + computerName
}

// caller keeps an automatic conversation id out of the name and pane lookup.
// Explicit session selectors still use the same names as the team overview.
func (self *teamView) caller(computerName, paneId, codingSessionId string) (*TeamSession, error) {
	if codingSessionId == "" && computerName == "" {
		return self.find("", paneId)
	}
	if strings.TrimSpace(computerName) == "" || !self.isAnswering(computerName) {
		return nil, teamRefusal("I cannot verify this computer's sessions. Check its attached name and connection.")
	}
	if codingSessionId == "" {
		return self.find(computerName, paneId)
	}
	var found *TeamSession
	for _, session := range self.sessions {
		if !strings.EqualFold(session.ComputerName, computerName) || session.CodingSessionID != codingSessionId {
			continue
		}
		if found != nil {
			return nil, teamRefusal("More than one pane has this conversation. Check the sessions on this computer.")
		}
		found = session
	}
	if found == nil || found.PaneID == "" || (paneId != "" && paneId != found.PaneID) {
		return nil, teamRefusal("I cannot match this conversation to a session on this computer. Check the session in the team overview.")
	}
	if project := self.projectOf[found]; found.IsLead && project != nil && project.LeadCodingSessionID != "" && project.LeadCodingSessionID != found.CodingSessionID {
		return nil, teamRefusal("This pane now has a different conversation. Confirm the project lead before reporting.")
	}
	return found, nil
}
