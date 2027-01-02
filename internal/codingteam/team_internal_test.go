package codingteam

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

const kitchenRepository = "https://github.com/example/kitchen"

// teamWorld is a pretend computer with coding sessions on it, which a test
// changes, and what was typed into each.
type teamWorld struct {
	acceptFeed bool
	mutex      sync.Mutex
	agentId    string
	sessions   []*computer.HerdrSession
	reports    map[string]*computer.CodingSessionReport
	turns      map[string][]*computer.HerdrTurn
	work       computer.RepositoryWork
	health     *computer.ComputerHealth
	accounts   []*computer.CodingAccount
	typed      []string
	opened     []computer.HerdrArguments
	answered   []computer.HerdrArguments
	isAway     bool
	// isHerdrDown is a computer that answers without listing its sessions, and
	// isTypingUncertain one that cannot say whether a text was typed.
	isHerdrDown       bool
	isTypingUncertain bool
	isRunReaderOld    bool
	runReadCount      int
	isDraftOpen       bool
}

func (self *teamWorld) session(paneId string) *computer.HerdrSession {
	for _, session := range self.sessions {
		if session.PaneID == paneId {
			return session
		}
	}
	return nil
}

func (self *teamWorld) answer(action string, encoded json.RawMessage) (bool, string) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if self.isAway {
		return false, "the computer is asleep"
	}
	var arguments computer.HerdrArguments
	_ = json.Unmarshal(encoded, &arguments)
	var result any
	switch action {
	case "herdr_list":
		if self.isHerdrDown {
			return false, "herdr is not running"
		}
		result = self.sessions
	case "herdr_team":
		report := &computer.CodingTeamReport{Health: self.health, Accounts: self.accounts, Sessions: []*computer.CodingSessionReport{}}
		for _, session := range self.sessions {
			if each := self.reports[session.PaneID]; each != nil {
				report.Sessions = append(report.Sessions, each)
			}
		}
		result = report
	case "herdr_send":
		if self.isDraftOpen {
			return false, "there is an unsent draft"
		}
		session := self.session(arguments.PaneID)
		if session == nil {
			return false, "there is no such pane"
		}
		if session.HerdrSessionState == computer.HerdrSessionStateAsking {
			return false, "the session waits for an answer"
		}
		if self.isTypingUncertain {
			self.typed = append(self.typed, arguments.PaneID+": "+arguments.Text)
			return false, "the text may not have been typed into the session; look at its screen before sending again"
		}
		self.typed = append(self.typed, arguments.PaneID+": "+arguments.Text)
		if arguments.Text == "/clear" {
			session.CodingSessionID += "-cleared"
			self.reports[arguments.PaneID] = &computer.CodingSessionReport{PaneID: arguments.PaneID, RepositoryURL: self.reports[arguments.PaneID].RepositoryURL, ChangeURLs: []string{}}
		}
		result = &computer.HerdrSendResult{HerdrSession: session, IsSent: true}
	case "herdr_read":
		result = &computer.HerdrReadResult{HerdrSession: self.session(arguments.PaneID), Turns: self.turns[arguments.PaneID]}
	case "herdr_answer":
		session := self.session(arguments.PaneID)
		self.answered = append(self.answered, arguments)
		session.Question, session.HerdrSessionState = nil, computer.HerdrSessionStateWorking
		result = &computer.HerdrAnswerResult{HerdrSession: session, IsAnswerAccepted: true, AnsweredWith: "Yes"}
	case "herdr_open":
		self.opened = append(self.opened, arguments)
		session := &computer.HerdrSession{PaneID: "p9", PaneName: "lead", CodingAgentKind: arguments.CodingAgentKind, CodingSessionID: arguments.ResumeCodingSessionID,
			HerdrSessionState: computer.HerdrSessionStateIdle, WorkingDirectory: arguments.Directory}
		self.sessions = append(self.sessions, session)
		result = session
	case "herdr_close":
		session := self.session(arguments.PaneID)
		if session == nil || session.HerdrSessionState == computer.HerdrSessionStateWorking {
			return false, "the session is working"
		}
		self.sessions = slices.DeleteFunc(self.sessions, func(each *computer.HerdrSession) bool { return each == session })
		result = &computer.HerdrCloseResult{HerdrSession: session}
	case "herdr_work":
		if arguments.RunID > 0 {
			self.runReadCount++
		}
		result = self.work
	default:
		return false, "this computer does not know " + action
	}
	answer, _ := json.Marshal(result)
	return true, string(answer)
}

// change changes the world under its lock.
func (self *teamWorld) change(change func()) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	change()
}

// said takes what was typed so far.
func (self *teamWorld) said() []string {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	typed := self.typed
	self.typed = nil
	return typed
}

type teamFixture struct {
	database db.Database
	owner    *models.User
	agent    *models.Agent
	worker   *Team
	world    *teamWorld
	project  *models.CodingProject
}

// look is a tick's look at the world as it is now, as of a moment.
func (self *teamFixture) look(now time.Time) {
	self.worker.forgetTeamReports(self.agent.ID)
	func() {
		self.worker.teamMutex.Lock()
		defer self.worker.teamMutex.Unlock()
		self.worker.teamWork = nil
	}()
	self.worker.Tick(self.worker.ctx, now)
	self.worker.waitGroup.Wait()
}

func (self *teamFixture) change(t *testing.T, change *CodingProjectChange) {
	t.Helper()
	project, err := self.worker.SaveCodingProject(t.Context(), self.agent.ID, self.project.ID, change, true)
	if err != nil {
		t.Fatalf("SaveCodingProject: %s", err)
	}
	self.project = project
	self.worker.waitGroup.Wait()
}

func pointerTo[Value any](value Value) *Value { return &value }

// newTeamFixture is a project, Kitchen, led by the session Planner, with two
// more sessions, Oven and Sink; a fourth is in no project.
func newTeamFixture(t *testing.T) *teamFixture {
	t.Helper()
	spokenAt := time.Now().Add(-time.Minute).Truncate(time.Second)
	session := func(paneId, name, state, directory string) (*computer.HerdrSession, *computer.CodingSessionReport) {
		repositoryUrl := kitchenRepository
		if directory != "/srv/robin/kitchen" {
			repositoryUrl = "https://github.com/example/garden"
		}
		return &computer.HerdrSession{PaneID: paneId, PaneName: "workspace " + paneId, CodingAgentKind: computer.CodingAgentKindClaude, CodingSessionID: "session-" + paneId,
				HerdrSessionState: state, WorkingDirectory: directory},
			&computer.CodingSessionReport{PaneID: paneId, TaskName: name, AccountKey: "account", RepositoryURL: repositoryUrl, LastAgentText: name + " is on it, see #12.", LastAgentTextAt: &spokenAt, LastWrittenAt: &spokenAt, ChangeURLs: []string{}}
	}
	world := &teamWorld{reports: map[string]*computer.CodingSessionReport{}, turns: map[string][]*computer.HerdrTurn{},
		accounts: []*computer.CodingAccount{{AccountKey: "account", CodingAgentKind: computer.CodingAgentKindClaude, PlanName: "Max", UsageObservedAt: &spokenAt,
			UsageWindows: []*computer.CodingUsageWindow{{WindowMinutes: 10080, UsedPercent: 95, ResetsAt: pointerTo(time.Now().Add(time.Hour))}}}},
		health: &computer.ComputerHealth{CoreCount: 8, Disks: []*computer.ComputerDisk{}}}
	for _, each := range [][4]string{
		{"p1", "Planner", computer.HerdrSessionStateIdle, "/srv/robin/kitchen"}, {"p2", "Oven", computer.HerdrSessionStateWorking, "/srv/robin/kitchen"},
		{"p3", "Sink", computer.HerdrSessionStateIdle, "/srv/robin/kitchen"}, {"p4", "Shed", computer.HerdrSessionStateIdle, "/srv/robin/garden"},
	} {
		listed, report := session(each[0], each[1], each[2], each[3])
		world.sessions = append(world.sessions, listed)
		world.reports[each[0]] = report
	}
	fixture := newTeamWorker(t, world)
	project, err := fixture.worker.SaveCodingProject(t.Context(), fixture.agent.ID, "", &CodingProjectChange{
		ProjectName: pointerTo("Kitchen"), SessionMatches: &[]string{"github.com/example/kitchen"}, LeadComputerName: pointerTo("laptop"), LeadPaneID: pointerTo("Planner"),
	}, true)
	if err != nil {
		t.Fatalf("SaveCodingProject: %s", err)
	}
	fixture.project = project
	return fixture
}

// A repository that several sessions of no project work on is suggested as a
// project, the one with the most first; one session is no project.
func TestRepositoriesOfSeveralSessionsAreSuggested(t *testing.T) {
	t.Parallel()
	var sessions []*TeamSession
	for _, repositoryUrl := range []string{"https://github.com/example/garden", "", "https://git.example.com/group/Pantry", "https://github.com/example/shed",
		"https://git.example.com/group/pantry", "https://github.com/example/garden", "", "https://github.com/example/garden"} {
		sessions = append(sessions, &TeamSession{RepositoryURL: repositoryUrl})
	}
	suggested := suggestedProjects(sessions)
	want := []SuggestedProject{{ProjectName: "garden", RepositoryMatch: "github.com/example/garden", SessionCount: 3}, {ProjectName: "Pantry", RepositoryMatch: "git.example.com/group/Pantry", SessionCount: 2}}
	if len(suggested) != 2 || *suggested[0] != want[0] || *suggested[1] != want[1] {
		t.Fatalf("suggested %+v", suggested)
	}
	// What is suggested puts those sessions in the project made of it.
	for _, each := range suggested {
		project := &models.CodingProject{SessionMatches: []string{each.RepositoryMatch}}
		fittingCount := 0
		for _, session := range sessions {
			if matchStrength(project, session) > 0 {
				fittingCount++
			}
		}
		if fittingCount != each.SessionCount {
			t.Errorf("%s fits %d sessions, not %d", each.RepositoryMatch, fittingCount, each.SessionCount)
		}
	}
	if none := suggestedProjects(nil); none == nil || len(none) != 0 {
		t.Errorf("an empty list, not null: %v", none)
	}
}

func TestTheTeamPutsEachSessionInItsProject(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	team, err := fixture.worker.CodingTeam(t.Context(), fixture.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(team.Projects) != 1 || len(team.Projects[0].Sessions) != 3 || len(team.OtherSessions) != 1 || team.OtherSessions[0].SessionName != "Shed" {
		t.Fatalf("three sessions in Kitchen and Shed in none: %+v", team)
	}
	lead := team.Projects[0].Sessions[0]
	if !lead.IsLead || lead.SessionName != "Planner" || team.Projects[0].IsLeadMissing || team.Projects[0].WorkingSessionCount != 1 {
		t.Fatalf("the lead comes first: %+v", lead)
	}
	if lead.LastAgentText != "Planner is on it, see [#12]("+kitchenRepository+"/issues/12)." {
		t.Fatalf("a bare number is a link: %q", lead.LastAgentText)
	}
	if len(team.Accounts) != 1 || team.Accounts[0].SessionCount != 4 || !team.Accounts[0].IsUsageLow {
		t.Fatalf("one account, nearly used up: %+v", team.Accounts[0])
	}
	if len(team.Computers) != 1 || !team.Computers[0].IsAnswering || team.Computers[0].ComputerHealth == nil {
		t.Fatalf("the computer and its health: %+v", team.Computers)
	}
	if fixture.project.ProjectKey != "KIT" {
		t.Fatalf("a key is made of the name: %q", fixture.project.ProjectKey)
	}

	// A computer that stopped answering keeps what it last said for a while.
	fixture.world.change(func() { fixture.world.isAway = true })
	func() {
		fixture.worker.teamMutex.Lock()
		defer fixture.worker.teamMutex.Unlock()
		for _, kept := range fixture.worker.teamReports {
			kept.observedAt = kept.observedAt.Add(-time.Minute)
		}
	}()
	team, err = fixture.worker.CodingTeam(t.Context(), fixture.agent.ID)
	if err != nil || team.Computers[0].IsAnswering || len(team.Projects[0].Sessions) != 3 {
		t.Fatalf("the last report stands while the computer is away: %+v %v", team.Computers[0], err)
	}
}

func TestQuestionsAreDealtOutAndTheAnswerGoesBack(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.change(t, &CodingProjectChange{QuestionsShownMost: pointerTo(1)})
	ask := func(paneId, text string, isUrgent bool) *CodingQuestionResult {
		t.Helper()
		result, err := fixture.worker.AskCodingQuestion(t.Context(), fixture.agent.ID, &CodingQuestionAsk{ComputerName: "laptop", PaneID: paneId, QuestionText: text, IsUrgent: isUrgent})
		if err != nil {
			t.Fatalf("AskCodingQuestion: %s", err)
		}
		return result
	}
	if first := ask("p2", "Gas or electric?", false); first.Question.QuestionLabel != "KIT-1" || !first.IsShown || first.Question.Question.AskerName != "Oven" {
		t.Fatalf("the first is shown: %+v", first)
	}
	if second := ask("p3", "One bowl or two?", false); second.IsShown || second.WaitingCount != 2 {
		t.Fatalf("the second is held back: %+v", second)
	}
	if urgent := ask("p3", "Water is running, stop it?", true); !urgent.IsShown {
		t.Fatalf("an urgent one is shown at once: %+v", urgent)
	}
	fixture.world.said()

	answered, err := fixture.worker.AnswerCodingQuestion(t.Context(), fixture.agent.ID, "kit-1", "Gas", "the phone")
	if err != nil || answered.Question.Question.DeliveredAt == nil || answered.NextQuestion == nil {
		t.Fatalf("answered and delivered, with the next one: %+v %v", answered, err)
	}
	typed := fixture.world.said()
	if len(typed) != 1 || !strings.HasPrefix(typed[0], "p2: The person's answer to KIT-1") || !strings.HasSuffix(typed[0], "Gas") {
		t.Fatalf("typed into the session that asked: %q", typed)
	}
	if _, err := fixture.worker.AnswerCodingQuestion(t.Context(), fixture.agent.ID, "KIT-1", "Electric", "the dashboard"); !errors.Is(err, ErrTeamRefused) || !strings.Contains(err.Error(), "Gas") {
		t.Fatalf("the first answer counts, and the refusal says it: %v", err)
	}

	// The session that asked is gone: its lead is told, and who asked.
	fixture.world.change(func() {
		fixture.world.sessions = slices.DeleteFunc(fixture.world.sessions, func(session *computer.HerdrSession) bool { return session.PaneID == "p3" })
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	if _, err := fixture.worker.AnswerCodingQuestion(t.Context(), fixture.agent.ID, "KIT-2", "Two", "the phone"); err != nil {
		t.Fatal(err)
	}
	if typed := fixture.world.said(); len(typed) != 1 || !strings.HasPrefix(typed[0], "p1: ") || !strings.Contains(typed[0], "asked by Sink") {
		t.Fatalf("told to the lead: %q", typed)
	}

	// One that cannot be typed now is typed by a later tick.
	fixture.world.change(func() { fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateAsking })
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	kept, err := fixture.worker.AnswerCodingQuestion(t.Context(), fixture.agent.ID, "KIT-3", "Yes", "the phone")
	if err != nil || kept.Question.Question.DeliveredAt != nil || kept.Question.Question.DeliveryError == "" {
		t.Fatalf("kept, and why: %+v %v", kept, err)
	}
	fixture.world.change(func() { fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateIdle })
	fixture.look(time.Now().Add(2 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "KIT-3") {
		t.Fatalf("typed in later: %q", typed)
	}
}

func TestAQuestionPutOffGoesAwayForAWhile(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.change(t, &CodingProjectChange{QuestionsShownMost: pointerTo(3)})
	if _, err := fixture.worker.AskCodingQuestion(t.Context(), fixture.agent.ID, &CodingQuestionAsk{PaneID: "p2", QuestionText: "Gas or electric?", IsUrgent: true}); err != nil {
		t.Fatal(err)
	}
	putOff, err := fixture.worker.PostponeCodingQuestion(t.Context(), fixture.agent.ID, "KIT-1")
	if err != nil || putOff.IsShown || putOff.WaitingCount != 1 || !strings.Contains(putOff.DeliveryText, "4 hours") {
		t.Fatalf("not shown although it is the only one: %+v %v", putOff, err)
	}
	waiting := []*models.CodingQuestion{putOff.Question.Question}
	project := &models.CodingProject{ID: putOff.Question.Question.ProjectID, QuestionsShownMost: 3}
	if shown, laterCount := shownCodingQuestions(project, waiting, time.Now().Add(3*time.Hour)); len(shown) != 0 || laterCount != 1 {
		t.Fatalf("still away: %d shown, %d later", len(shown), laterCount)
	}
	if shown, _ := shownCodingQuestions(project, waiting, time.Now().Add(5*time.Hour)); len(shown) != 1 {
		t.Fatal("back after a while")
	}
}

func TestWhoMayAskIsTheProjectsChoice(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	ask := func(paneId string) error {
		_, err := fixture.worker.AskCodingQuestion(t.Context(), fixture.agent.ID, &CodingQuestionAsk{PaneID: paneId, QuestionText: "Tiles or wood?"})
		return err
	}
	fixture.change(t, &CodingProjectChange{QuestionAsker: pointerTo(string(models.CodingQuestionAskerLead))})
	if err := ask("Oven"); !errors.Is(err, ErrTeamRefused) || !strings.Contains(err.Error(), "Planner") {
		t.Fatalf("sent to the lead: %v", err)
	}
	if err := ask("Planner"); err != nil {
		t.Fatalf("the lead asks: %s", err)
	}
	fixture.change(t, &CodingProjectChange{QuestionAsker: pointerTo(string(models.CodingQuestionAskerNobody))})
	if err := ask("Planner"); !errors.Is(err, ErrTeamRefused) || !strings.Contains(err.Error(), "decide for themselves") {
		t.Fatalf("nobody asks: %v", err)
	}
}

func TestWorkIsTypedOnceTheSessionIsIdle(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	assigned, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "Oven", TaskName: "Hinges", InstructionText: "Start with the door.", CodingWorkStart: models.CodingWorkStartContinue})
	if err != nil {
		t.Fatal(err)
	}
	fixture.worker.waitGroup.Wait()
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("nothing is typed into a session at work: %q", typed)
	}
	fixture.world.change(func() { fixture.world.session("p2").HerdrSessionState = computer.HerdrSessionStateIdle })
	fixture.look(time.Now())
	if typed := fixture.world.said(); !slices.Equal(typed, []string{"p2: /rename Hinges", "p2: Start with the door."}) {
		t.Fatalf("the name, then what to do: %q", typed)
	}
	if _, err := fixture.worker.CancelCodingAssignment(t.Context(), fixture.agent.ID, assigned.ID); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("what is typed cannot be taken back: %v", err)
	}

	fixture.world.change(func() {
		fixture.world.reports["p2"].GoalText, fixture.world.reports["p2"].CodingGoalState = "The door closes.", computer.CodingGoalStateActive
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "p2", GoalText: "The oven heats."}); !errors.Is(err, ErrTeamRefused) || !strings.Contains(err.Error(), "The door closes.") {
		t.Fatalf("a goal is not replaced by accident: %v", err)
	}
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "p2", GoalText: "The oven heats.", ShouldReplaceGoal: true, CodingWorkStart: models.CodingWorkStartContinue}); err != nil {
		t.Fatalf("it is when that is meant: %s", err)
	}
	fixture.worker.waitGroup.Wait()
	if typed := fixture.world.said(); !slices.Equal(typed, []string{"p2: /goal The oven heats."}) {
		t.Fatalf("the goal: %q", typed)
	}
}

func TestWorkSaysWhetherItBuildsOnWhatTheSessionDid(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	changeUrl := kitchenRepository + "/pull/7"
	fixture.world.change(func() {
		fixture.world.reports["p2"].GoalText, fixture.world.reports["p2"].CodingGoalState = "The oven heats.", computer.CodingGoalStateActive
		fixture.world.reports["p3"].ChangeURLs = []string{changeUrl}
		fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, AskedChange: &computer.RepositoryChange{ChangeNumber: 7, ChangeURL: changeUrl, ChangeState: computer.ChangeStateOpen}}
		fixture.world.reports["p4"].LastAgentText = ""
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	fresh := func(pane string) CodingAssign {
		return CodingAssign{PaneID: pane, TaskName: "Hinges", GoalText: "The door closes.", CodingWorkStart: models.CodingWorkStartFresh}
	}
	withoutGoal, unknown := fresh("Sink"), fresh("Sink")
	withoutGoal.GoalText, unknown.CodingWorkStart = "", "later"
	for name, each := range map[string]struct {
		assign CodingAssign
		words  string
	}{
		"nothing said":     {CodingAssign{PaneID: "Sink", GoalText: "The door closes."}, "did other work before"},
		"no such start":    {unknown, "fresh or continue"},
		"no goal":          {withoutGoal, "a name and a goal"},
		"the lead":         {fresh("Planner"), "leads Kitchen"},
		"a goal unmet":     {fresh("Oven"), "The oven heats."},
		"a change is open": {fresh("Sink"), changeUrl},
	} {
		if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &each.assign); !errors.Is(err, ErrTeamRefused) || !strings.Contains(err.Error(), each.words) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, assign := range map[string]CodingAssign{
		"a session that did nothing yet": {PaneID: "Shed", GoalText: "The door closes."},
		"only a name":                    {PaneID: "Sink", TaskName: "Hinges"},
		"a lead":                         {PaneID: "Planner", InstructionText: "Look at the door."},
	} {
		if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &assign); err != nil {
			t.Errorf("%s has nothing to say: %s", name, err)
		}
	}
	fixture.worker.waitGroup.Wait()
}

func TestAFreshStartClearsTheSessionOnceItIsDone(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.change(func() { fixture.world.reports["p3"].RunningCommandCount = 1 })
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Sink", TargetPaneID: "Oven"}); err != nil {
		t.Fatal(err)
	}
	assign := &CodingAssign{PaneID: "Sink", TaskName: "Hinges", GoalText: "The door closes.", InstructionText: "Start with the door.", CodingWorkStart: models.CodingWorkStartFresh}
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, assign); err != nil {
		t.Fatal(err)
	}
	fixture.worker.waitGroup.Wait()
	later := time.Now().Add(2 * retireQuietAfter)
	fixture.look(later)
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("a command of the old work still runs: %q", typed)
	}
	fixture.world.change(func() { fixture.world.reports["p3"].RunningCommandCount = 0 })
	fixture.look(later)
	if typed := fixture.world.said(); !slices.Equal(typed, []string{"p3: /clear", "p3: /rename Hinges", "p3: /goal The door closes.", "p3: Start with the door."}) {
		t.Fatalf("cleared, named, given its goal, told what to do: %q", typed)
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		watches, err := tx.ListCodingWatches(fixture.agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, watch := range watches {
			if watch.WatcherPaneID == "p3" {
				t.Fatalf("it no longer knows why it waits: %+v", watch)
			}
		}
	})
}

func TestAChangeOpenedMeanwhileKeepsTheSession(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.change(func() { fixture.world.reports["p3"].RunningCommandCount = 1 })
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	assigned, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "Sink", TaskName: "Hinges", GoalText: "The door closes.", CodingWorkStart: models.CodingWorkStartFresh})
	if err != nil {
		t.Fatal(err)
	}
	fixture.worker.waitGroup.Wait()
	changeUrl := kitchenRepository + "/pull/7"
	fixture.world.change(func() {
		fixture.world.reports["p3"].RunningCommandCount, fixture.world.reports["p3"].ChangeURLs = 0, []string{changeUrl}
		fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, AskedChange: &computer.RepositoryChange{ChangeNumber: 7, ChangeURL: changeUrl, ChangeState: computer.ChangeStateOpen}}
	})
	fixture.look(time.Now().Add(2 * retireQuietAfter))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("nothing is cleared: %q", typed)
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		kept, err := tx.GetCodingAssignment(fixture.agent.ID, assigned.ID)
		if err != nil || kept.AssignmentStatus != models.CodingAssignmentFailed || !strings.Contains(kept.FailureText, changeUrl) {
			t.Fatalf("the work says why it was not given: %+v %v", kept, err)
		}
	})
}

func TestAHandoffCarriesTheNoteTheGoalAndTheLead(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.change(func() {
		fixture.world.reports["p1"].GoalText, fixture.world.reports["p1"].CodingGoalState = "The kitchen is done.", computer.CodingGoalStateActive
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "Sink", FromPaneID: "Planner", CodingWorkStart: models.CodingWorkStartContinue}); err != nil {
		t.Fatal(err)
	}
	fixture.worker.waitGroup.Wait()
	if typed := fixture.world.said(); len(typed) != 1 || !strings.HasPrefix(typed[0], "p1: ") || !strings.Contains(typed[0], "Handoff:") {
		t.Fatalf("the note is asked for: %q", typed)
	}
	saidAt := time.Now().Add(time.Second)
	fixture.world.change(func() {
		fixture.world.turns["p1"] = []*computer.HerdrTurn{{HerdrTurnRole: computer.HerdrTurnRoleAgent, TurnText: "**Handoff:** the plumbing is left.", TurnAt: &saidAt}}
	})
	fixture.look(time.Now())
	fixture.look(time.Now())
	typed := fixture.world.said()
	if len(typed) != 4 || typed[0] != "p3: /rename Planner" || typed[1] != "p3: /goal The kitchen is done." || !strings.Contains(typed[2], "the plumbing is left.") || typed[3] != "p1: /goal clear" {
		t.Fatalf("the name, the goal and the note to one, and the goal off the other: %q", typed)
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		project, err := tx.GetCodingProject(fixture.agent.ID, fixture.project.ID)
		if err != nil || project.LeadPaneID != "p3" || project.LeadCodingSessionID != "session-p3" {
			t.Fatalf("the one that took over leads now: %+v %v", project, err)
		}
	})
}

func TestAWatcherIsToldOnceAndNotAskedToLook(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	watch := func(ask *CodingWatchAsk) ([]*models.CodingWatch, error) {
		return fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, ask)
	}
	if watches, err := watch(&CodingWatchAsk{PaneID: "Sink", TargetPaneID: "Oven"}); err != nil || len(watches) != 1 {
		t.Fatalf("one watch: %+v %v", watches, err)
	}
	now := time.Now()
	fixture.look(now)
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("nothing happened yet: %q", typed)
	}
	stop := func(paneId, text string) {
		saidAt := time.Now().Add(time.Duration(len(text)) * time.Second)
		fixture.world.change(func() {
			fixture.world.session(paneId).HerdrSessionState = computer.HerdrSessionStateIdle
			fixture.world.reports[paneId].LastAgentText, fixture.world.reports[paneId].LastAgentTextAt = text, &saidAt
		})
	}
	stop("p2", "The oven is in.")
	fixture.look(now.Add(time.Minute))
	typed := fixture.world.said()
	if len(typed) != 1 || !strings.HasPrefix(typed[0], "p3: ") || !strings.Contains(typed[0], "Oven (laptop, pane p2) finished its turn: The oven is in.") {
		t.Fatalf("told what it waited for: %q", typed)
	}
	stop("p2", "The oven is in, and level.")
	fixture.look(now.Add(2 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("told once: %q", typed)
	}

	// Only a lead is told of every session, over and over.
	if _, err := watch(&CodingWatchAsk{PaneID: "Sink"}); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("not for a session that leads nothing: %v", err)
	}
	if _, err := watch(&CodingWatchAsk{PaneID: "Planner"}); err != nil {
		t.Fatal(err)
	}
	stop("p2", "The oven is in, level, and hot.")
	fixture.world.change(func() {
		fixture.world.session("p3").HerdrSessionState = computer.HerdrSessionStateAsking
		fixture.world.session("p3").Question = &computer.HerdrQuestion{QuestionFingerprint: "f", QuestionText: "Copper or plastic?"}
	})
	fixture.look(now.Add(3 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.HasPrefix(typed[0], "p1: ") || !strings.Contains(typed[0], "and hot.") || !strings.Contains(typed[0], "Copper or plastic?") {
		t.Fatalf("both in one message to the lead: %q", typed)
	}
	// A lead at work is left alone for a while, and nothing is lost.
	fixture.world.change(func() { fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateWorking })
	stop("p2", "The oven is in, level, hot and clean.")
	fixture.look(now.Add(4 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("not so soon after the last: %q", typed)
	}
	fixture.look(now.Add(13 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "and clean.") {
		t.Fatalf("told then: %q", typed)
	}
	if watches, err := watch(&CodingWatchAsk{PaneID: "Planner", IsStopped: true}); err != nil || len(watches) != 0 {
		t.Fatalf("stopped: %+v %v", watches, err)
	}
	stop("p2", "The oven is in, level, hot, clean and paid for.")
	fixture.look(now.Add(20 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("told no more: %q", typed)
	}
}

func TestAPullRequestIsWatchedUntilItIsMerged(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	change := &computer.RepositoryChange{ChangeURL: kitchenRepository + "/pull/7", ChangeTitle: "Hang the door", ChangeChecksState: computer.ChangeChecksRunning, ChangeState: computer.ChangeStateOpen}
	fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, AskedChange: change}
	if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Sink", ChangeURL: kitchenRepository}); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("a repository is not a change: %v", err)
	}
	if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Sink", ChangeURL: change.ChangeURL}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for index, step := range []struct {
		change   func()
		newsLine string
	}{
		{func() {}, ""},
		{func() { change.ChangeChecksState = computer.ChangeChecksFailed }, "failed"},
		{func() {}, ""},
		{func() { change.ChangeChecksState = computer.ChangeChecksRunning }, ""},
		{func() { change.ChangeChecksState = computer.ChangeChecksPassed }, ""},
		{func() {}, "passed"},
		{func() { fixture.world.work.AskedChange = nil }, ""},
		{func() {
			fixture.world.work.AskedChange, change.ChangeState = change, computer.ChangeStateMerged
		}, "is merged"},
		{func() { change.ChangeState = computer.ChangeStateClosed }, ""},
	} {
		fixture.world.change(func() {
			step.change()
			fixture.world.work.ReadAt = now.Add(time.Duration(index) * time.Minute)
		})
		fixture.look(now.Add(time.Duration(index) * time.Minute))
		typed := fixture.world.said()
		if (step.newsLine == "" && len(typed) != 0) || (step.newsLine != "" && (len(typed) != 1 || !strings.Contains(typed[0], step.newsLine))) {
			t.Fatalf("step %d: %q instead of %q", index, typed, step.newsLine)
		}
	}
}

func TestPullRequestPassedChecksNeedTwoFreshReads(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	change := &computer.RepositoryChange{ChangeURL: kitchenRepository + "/pull/8", ChangeChecksState: computer.ChangeChecksRunning, ChangeState: computer.ChangeStateOpen}
	fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, AskedChange: change}
	if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Sink", ChangeURL: change.ChangeURL}); err != nil {
		t.Fatal(err)
	}
	firstReadAt := time.Now()
	for index, step := range []struct {
		checksState      string
		repositoryReadAt time.Time
		newsLine         string
	}{
		{computer.ChangeChecksRunning, firstReadAt, ""},
		{computer.ChangeChecksPassed, firstReadAt.Add(time.Second), ""},
		{computer.ChangeChecksPassed, firstReadAt.Add(time.Second), ""},
		{computer.ChangeChecksRunning, firstReadAt.Add(2 * time.Second), ""},
		{computer.ChangeChecksPassed, firstReadAt.Add(3 * time.Second), ""},
		{computer.ChangeChecksPassed, firstReadAt.Add(4 * time.Second), "passed"},
		{computer.ChangeChecksPassed, firstReadAt.Add(5 * time.Second), ""},
		{computer.ChangeChecksRunning, firstReadAt.Add(6 * time.Second), ""},
		{computer.ChangeChecksPassed, firstReadAt.Add(7 * time.Second), ""},
		{computer.ChangeChecksFailed, firstReadAt.Add(8 * time.Second), "failed"},
	} {
		fixture.world.change(func() {
			change.ChangeChecksState = step.checksState
			fixture.world.work.ReadAt = step.repositoryReadAt
		})
		fixture.look(firstReadAt.Add(time.Duration(index) * time.Minute))
		typed := fixture.world.said()
		if (step.newsLine == "" && len(typed) != 0) || (step.newsLine != "" && (len(typed) != 1 || !strings.Contains(typed[0], step.newsLine))) {
			t.Fatalf("step %d: %q instead of %q", index, typed, step.newsLine)
		}
	}
}

func TestPullRequestConflictNeedsALaterReadEvenOnANewWatch(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	change := &computer.RepositoryChange{ChangeURL: kitchenRepository + "/pull/12", ChangeChecksState: computer.ChangeChecksRunning, ChangeState: computer.ChangeStateOpen}
	firstReadAt := time.Now().Add(-time.Minute)
	fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, AskedChange: change}
	for index, step := range []struct {
		shouldStartWatch bool
		hasConflict      bool
		readNumber       int
		newsLine         string
	}{
		{true, true, 0, ""},
		{true, true, 0, ""},
		{false, true, 0, ""},
		{false, false, 1, ""},
		{false, true, 2, ""},
		{false, false, 3, ""},
		{false, true, 4, ""},
		{false, true, 5, "has a conflict"},
		{false, true, 6, ""},
	} {
		if step.shouldStartWatch {
			if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Sink", ChangeURL: change.ChangeURL}); err != nil {
				t.Fatal(err)
			}
		}
		fixture.world.change(func() {
			change.HasConflict = step.hasConflict
			fixture.world.work.ReadAt = firstReadAt.Add(time.Duration(step.readNumber) * time.Minute)
		})
		fixture.look(firstReadAt.Add(time.Duration(index+1) * time.Minute))
		typed := fixture.world.said()
		if (step.newsLine == "" && len(typed) != 0) || (step.newsLine != "" && (len(typed) != 1 || !strings.Contains(typed[0], step.newsLine))) {
			t.Errorf("step %d: %q instead of %q", index, typed, step.newsLine)
		}
	}
}

func TestPullRequestAlreadyPassedWhenWatchStartsIsToldAtOnce(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	change := &computer.RepositoryChange{ChangeURL: kitchenRepository + "/pull/9", ChangeChecksState: computer.ChangeChecksPassed, ChangeState: computer.ChangeStateOpen}
	fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, AskedChange: change, ReadAt: time.Now()}
	if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Sink", ChangeURL: change.ChangeURL}); err != nil {
		t.Fatal(err)
	}
	fixture.look(time.Now())
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "passed") {
		t.Fatalf("already passed: %q", typed)
	}
}

func TestACommandPromptIsAnsweredOnlyWhereThePersonSaidSo(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	prompt := func(command string) *computer.HerdrSession {
		question := &computer.HerdrQuestion{QuestionFingerprint: "f", HerdrQuestionKind: computer.HerdrQuestionKindToolApproval, QuestionText: "Bash command\n" + command + "\nDo you want to proceed?",
			Options: []computer.HerdrQuestionOption{{OptionNumber: 1, OptionLabel: "Yes", HerdrOptionKind: computer.HerdrOptionKindChoice}, {OptionNumber: 2, OptionLabel: "No", HerdrOptionKind: computer.HerdrOptionKindChoice}}}
		fixture.world.change(func() {
			session := fixture.world.session("p3")
			session.HerdrSessionState, session.Question = computer.HerdrSessionStateAsking, question
		})
		fixture.worker.forgetTeamReports(fixture.agent.ID)
		return fixture.world.session("p3")
	}
	attached := fixture.worker.sessions.Computers(fixture.agent.ID)[0].Name
	if fixture.worker.AnswerCommandPrompt(fixture.agent.ID, attached, prompt("go test ./...")) {
		t.Fatal("nothing is answered by itself until the person turns it on")
	}
	if _, err := fixture.worker.SaveCodingProject(t.Context(), fixture.agent.ID, "KIT", &CodingProjectChange{CommandPromptPolicy: pointerTo(string(models.CodingCommandPromptAlwaysYes))}, false); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("only the person's own tap turns it on: %v", err)
	}
	if _, err := fixture.worker.SaveCodingProject(t.Context(), fixture.agent.ID, "KIT", &CodingProjectChange{CommandPromptPolicy: pointerTo(" always_yes\n")}, false); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("nor with a space around it: %v", err)
	}
	// Turned on while a prompt waits: that one is answered too.
	fixture.change(t, &CodingProjectChange{CommandPromptPolicy: pointerTo(string(models.CodingCommandPromptAlwaysYes))})
	if len(fixture.world.answered) != 1 {
		t.Fatalf("the prompt that waited is answered: %+v", fixture.world.answered)
	}
	for command, isAnswered := range map[string]bool{
		"go build ./...": true, "rm -rf build": true, "rm -rf ~/elsewhere": false, "rm -rf $HOME": false, "sudo reboot": false, "git push --force origin main": false, "git push origin main": true,
		"cd && rm -rf Documents": false, "cd - ; rm -rf old": false, `\rm -rf ~/elsewhere`: false, `git push origin "+main"`: false, `git push origin ':old'`: false, `\sudo reboot`: false,
	} {
		if fixture.worker.AnswerCommandPrompt(fixture.agent.ID, attached, prompt(command)) != isAnswered {
			t.Errorf("%q answered by itself: should be %v", command, isAnswered)
		}
	}
	if _, err := fixture.worker.SaveCodingProject(t.Context(), fixture.agent.ID, "KIT", &CodingProjectChange{IsAskingBeforeDelete: pointerTo(false)}, false); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("nor may an assistant loosen it: %v", err)
	}
	// The lead's place decides who gets the yes, so it is the person's as well.
	if _, err := fixture.worker.SaveCodingProject(t.Context(), fixture.agent.ID, "KIT", &CodingProjectChange{LeadPaneID: pointerTo("p1"), LeadComputerName: pointerTo("desk")}, false); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("the same pane on another computer is another lead: %v", err)
	}
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "Shed", FromPaneID: "Planner"}); !errors.Is(err, ErrTeamRefused) || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("a handoff brings nobody in: %v", err)
	}
	prompts, count, err := fixture.worker.CodingPrompts(t.Context(), fixture.agent.ID, "Kitchen", 10, 0)
	if err != nil || count != 4 || len(prompts) != 4 {
		t.Fatalf("each one is written down: %d %v", count, err)
	}
}

func TestTheLeadIsAskedForItsStatusAndTheCardHasIt(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.acceptFeed = true
	fixture.change(t, &CodingProjectChange{StatusUpdateMinutes: pointerTo(15)})
	if _, err := fixture.worker.PublishCodingFacts(t.Context(), fixture.agent.ID, "KIT", []models.FeedFactRow{{FactLabel: "Cupboards hung", FactValue: "4 of 9"}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	fixture.look(now)
	if typed := fixture.world.said(); len(typed) != 1 || !strings.HasPrefix(typed[0], "p1: ") || !strings.Contains(typed[0], "Status:") {
		t.Fatalf("the lead is asked: %q", typed)
	}
	saidAt := now.Add(time.Second)
	fixture.world.change(func() {
		fixture.world.turns["p1"] = []*computer.HerdrTurn{{HerdrTurnRole: computer.HerdrTurnRoleAgent, TurnText: "Status:\n- the oven is in", TurnAt: &saidAt}}
	})
	fixture.look(now.Add(time.Minute))
	var items []*models.AgentFeedItem
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		page, _, err := tx.ListAgentFeedItems(fixture.owner.ID, nil, 10, false, now.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		items = page
	})
	if len(items) != 1 || !strings.Contains(items[0].Body, "the oven is in") || items[0].FeedSourceKind != models.FeedSourceCodingProject || items[0].FeedSourceID != fixture.project.ID {
		t.Fatalf("a card with the lead's own words: %+v", items)
	}
	if !slices.ContainsFunc(items[0].FactRows, func(row models.FeedFactRow) bool {
		return row.FactLabel == "Cupboards hung" && row.FactValue == "4 of 9"
	}) {
		t.Fatalf("with the project's own figure: %+v", items[0].FactRows)
	}
	// Nothing was written since: not asked again.
	fixture.look(now.Add(time.Hour))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("a quiet project is left alone: %q", typed)
	}
}

func TestALeadThatIsGoneIsOpenedAgain(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.change(t, &CodingProjectChange{IsLeadKeptRunning: pointerTo(true)})
	now := time.Now()
	fixture.look(now)
	fixture.world.change(func() { fixture.world.sessions = fixture.world.sessions[1:] })
	fixture.look(now.Add(2 * time.Minute))
	if len(fixture.world.opened) != 0 {
		t.Fatal("not at once: herdr may only be restarting")
	}
	fixture.look(now.Add(5 * time.Minute))
	if len(fixture.world.opened) != 1 || fixture.world.opened[0].ResumeCodingSessionID != "session-p1" || fixture.world.opened[0].Directory != "/srv/robin/kitchen" {
		t.Fatalf("opened with its conversation, where it was: %+v", fixture.world.opened)
	}
	fixture.look(now.Add(10 * time.Minute))
	if len(fixture.world.opened) != 1 {
		t.Fatal("once")
	}
}

func TestWhatIsLeftSaysWhoWorksOnIt(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	mergedAt := time.Now().Add(-time.Hour)
	fixture.world.change(func() {
		fixture.world.reports["p2"].ChangeURLs = []string{kitchenRepository + "/pull/7"}
		fixture.world.reports["p3"].TaskName = "Sink #21"
		fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository,
			OpenChanges:   []*computer.RepositoryChange{{ChangeURL: kitchenRepository + "/pull/7", ChangeTitle: "Hang the door"}, {ChangeURL: kitchenRepository + "/pull/8", ChangeTitle: "Light", IsMergingItself: true}},
			MergedChanges: []*computer.RepositoryChange{{ChangeURL: kitchenRepository + "/pull/5", ChangeTitle: "Floor", MergedAt: &mergedAt}},
			OpenIssues:    []*computer.RepositoryIssue{{IssueNumber: 21, IssueTitle: "Fit the sink"}, {IssueNumber: 22, IssueTitle: "Paint"}}}
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	page, err := fixture.worker.CodingProjectPage(t.Context(), fixture.agent.ID, "kitchen", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, item := range page.WorkItems {
		said = append(said, item.TeamWorkState+" "+item.ItemLabel+" "+item.SessionName)
	}
	if want := []string{"merging #8 ", "open #7 Oven", "in_work #21 Sink #21", "not_started #22 ", "merged #5 "}; !slices.Equal(said, want) {
		t.Fatalf("%q instead of %q", said, want)
	}
}

// A screen is shown the work as it was read last, and the new one the next
// time; whoever does not say so waits for the new one.
func TestAScreenIsShownTheWorkReadLast(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	open := func(title string) {
		fixture.world.change(func() {
			fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, OpenChanges: []*computer.RepositoryChange{{ChangeURL: kitchenRepository + "/pull/7", ChangeTitle: title}}}
		})
	}
	age := func(by time.Duration) {
		fixture.worker.teamMutex.Lock()
		defer fixture.worker.teamMutex.Unlock()
		for _, kept := range fixture.worker.teamWork {
			kept.readAt = kept.readAt.Add(-by)
		}
	}
	shown := func(since *time.Time, isKeptWorkEnough bool) string {
		t.Helper()
		page, err := fixture.worker.CodingProjectPage(t.Context(), fixture.agent.ID, "KIT", since, isKeptWorkEnough)
		if err != nil || len(page.WorkItems) != 1 {
			t.Fatalf("%+v, %v", page, err)
		}
		return page.WorkItems[0].ItemTitle
	}
	fixture.worker.waitGroup.Wait()
	open("Hang the door")
	clearKeptWork := func() {
		fixture.worker.teamMutex.Lock()
		defer fixture.worker.teamMutex.Unlock()
		fixture.worker.teamWork = nil
	}
	clearKeptWork()
	if title := shown(nil, true); title != "Hang the door" {
		t.Fatalf("nothing was kept, so it is read: %q", title)
	}
	open("Paint the door")
	age(10 * time.Minute)
	// Looked at last long before the work was read.
	if title := shown(pointerTo(time.Now().Add(-6*24*time.Hour)), true); title != "Hang the door" {
		t.Fatalf("the work read last: %q", title)
	}
	fixture.worker.waitGroup.Wait()
	if title := shown(nil, true); title != "Paint the door" {
		t.Fatalf("read again behind the screen: %q", title)
	}
	open("Oil the door")
	age(10 * time.Minute)
	if title := shown(nil, false); title != "Oil the door" {
		t.Fatalf("whoever wants the latest gets it: %q", title)
	}
	open("Close the door")
	age(2 * time.Hour)
	if title := shown(nil, true); title != "Close the door" {
		t.Fatalf("work of two hours ago is shown to nobody: %q", title)
	}
}

func TestASessionIsToldItsPartAsItStarts(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	role := func(paneId string) string {
		sessionId := "session-" + paneId
		if paneId == "session-p1" {
			sessionId = paneId
		}
		return fixture.worker.Role(t.Context(), fixture.agent.ID, &RoleRequest{ComputerName: "laptop", PaneID: paneId, SessionID: sessionId})
	}
	if said := role("p1"); !strings.HasPrefix(said, "You lead the project Kitchen (KIT)") {
		t.Fatalf("the lead: %q", said)
	}
	if said := role("p2"); !strings.Contains(said, "Its lead is Planner on laptop (pane p1)") || !strings.Contains(said, "teanode team ask") {
		t.Fatalf("one that works for it: %q", said)
	}
	if said := role("p8"); !strings.Contains(said, "cannot match") {
		t.Fatalf("an unlisted conversation: %q", said)
	}
	if said := role("session-p1"); !strings.HasPrefix(said, "You lead the project Kitchen (KIT)") {
		t.Fatalf("the lead, by its coding session: %q", said)
	}
	if said := role("p4"); said != "" {
		t.Fatalf("one in no project: %q", said)
	}
	if said := role(""); said != "" {
		t.Fatalf("one outside herdr: %q", said)
	}
}

func TestNumbersInWhatIsSaidBecomeLinks(t *testing.T) {
	t.Parallel()
	const gitlab = "https://gitlab.example.com/group/kitchen"
	for _, each := range []struct{ text, repositoryUrl, want string }{
		{"see #7 and (#8)", kitchenRepository, "see [#7](" + kitchenRepository + "/issues/7) and ([#8](" + kitchenRepository + "/issues/8))"},
		{"see !7", gitlab, "see [!7](" + gitlab + "/-/merge_requests/7)"},
		{"example/garden#3", kitchenRepository, "[example/garden#3](https://github.com/example/garden/issues/3)"},
		{"`#7` and [#7](https://example.com) and https://example.com/#7", kitchenRepository, "`#7` and [#7](https://example.com) and https://example.com/#7"},
		{"see #7", "", "see #7"}, {"color #123abc", kitchenRepository, "color #123abc"},
	} {
		if linked := LinkNumbers(each.text, each.repositoryUrl); linked != each.want {
			t.Errorf("%q became %q, not %q", each.text, linked, each.want)
		}
	}
}

func TestSessionsAreNotGoneWhileHerdrIsDown(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Sink", TargetPaneID: "Oven"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	fixture.look(now)
	fixture.world.change(func() { fixture.world.isHerdrDown = true })
	for minute := 1; minute < 20; minute++ {
		fixture.look(now.Add(time.Duration(minute) * time.Minute))
	}
	team, err := fixture.worker.CodingTeam(t.Context(), fixture.agent.ID)
	if err != nil || !team.Computers[0].IsAnswering || team.Projects[0].IsLeadMissing {
		t.Fatalf("the computer answers, and its lead is not missing: %+v %v", team, err)
	}
	fixture.world.change(func() {
		fixture.world.isHerdrDown = false
		fixture.world.session("p2").HerdrSessionState = computer.HerdrSessionStateIdle
	})
	fixture.look(now.Add(30 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.HasPrefix(typed[0], "p3: ") || !strings.Contains(typed[0], "Oven") || strings.Contains(typed[0], "gone") {
		t.Fatalf("the watch outlived it: %q", typed)
	}
}

func TestWhatMayHaveBeenTypedIsNotTypedAgain(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.change(func() { fixture.world.isTypingUncertain = true })
	if _, err := fixture.worker.AskCodingQuestion(t.Context(), fixture.agent.ID, &CodingQuestionAsk{PaneID: "Sink", QuestionText: "Tiles or wood?"}); err != nil {
		t.Fatal(err)
	}
	answered, err := fixture.worker.AnswerCodingQuestion(t.Context(), fixture.agent.ID, "KIT-1", "Tiles", "the phone")
	if err != nil || !strings.Contains(answered.Question.Question.DeliveryError, "look at it") {
		t.Fatalf("the person is told to look: %+v %v", answered, err)
	}
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "Sink", InstructionText: "Tile\r\nthe \x1b[31mwall\x1b[0m.", CodingWorkStart: models.CodingWorkStartContinue}); err != nil {
		t.Fatal(err)
	}
	fixture.worker.waitGroup.Wait()
	for minute := 2; minute < 6; minute++ {
		fixture.look(time.Now().Add(time.Duration(minute) * time.Minute))
	}
	typed := fixture.world.said()
	if len(typed) != 2 || !strings.HasSuffix(typed[0], "Tiles") || typed[1] != "p3: Tile\nthe wall." {
		t.Fatalf("each once, as words: %q", typed)
	}
}

func TestAReusedPaneIsNotTheLead(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.change(func() {
		planner := fixture.world.session("p1")
		planner.CodingSessionID, planner.WorkingDirectory = "another", "/srv/robin/garden"
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	team, err := fixture.worker.CodingTeam(t.Context(), fixture.agent.ID)
	if err != nil || !team.Projects[0].IsLeadMissing {
		t.Fatalf("another conversation elsewhere in its pane: %+v %v", team, err)
	}
}

func TestASessionSaysHowFarItIs(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	progress := func() *TeamSession {
		t.Helper()
		fixture.worker.forgetTeamReports(fixture.agent.ID)
		team, err := fixture.worker.CodingTeam(t.Context(), fixture.agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, project := range team.Projects {
			for _, session := range project.Sessions {
				if session.PaneID == "p3" {
					return session
				}
			}
		}
		t.Fatal("no such session")
		return nil
	}
	report := func(fraction float64) error {
		_, err := fixture.worker.ReportCodingProgress(t.Context(), fixture.agent.ID, "", "p3", "", &fraction, " Half the\ntiles ")
		return err
	}
	if session := progress(); session.ProgressFraction != nil {
		t.Fatalf("nothing said yet: %v", *session.ProgressFraction)
	}
	if _, err := fixture.worker.ReportCodingProgress(t.Context(), fixture.agent.ID, "", "session-gone", "", nil, ""); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("a coding session that is not there: %v", err)
	}
	if session, err := fixture.worker.ReportCodingProgress(t.Context(), fixture.agent.ID, "", "session-p3", "", nil, ""); err != nil || session.PaneID != "p3" {
		t.Fatalf("named by its coding session: %+v %v", session, err)
	}
	for _, fraction := range []float64{-0.1, 1.2, 60, math.NaN()} {
		if err := report(fraction); !errors.Is(err, ErrTeamRefused) {
			t.Fatalf("%v is not from 0 to 1: %v", fraction, err)
		}
	}
	fraction := 0.5
	for _, status := range []string{"", " \n", strings.Repeat("tile ", 40)} {
		if _, err := fixture.worker.ReportCodingProgress(t.Context(), fixture.agent.ID, "", "p3", "", &fraction, status); !errors.Is(err, ErrTeamRefused) {
			t.Fatalf("a short status goes with it, not %q: %v", status, err)
		}
	}
	for _, fraction := range []float64{0.6, 0.5} {
		if err := report(fraction); err != nil {
			t.Fatal(err)
		}
		if session := progress(); session.ProgressFraction == nil || *session.ProgressFraction != fraction || session.ProgressText != "Half the tiles" {
			t.Fatalf("the last word counts, also when it goes down: %+v", session)
		}
	}
	// Another conversation in the pane does other work.
	kept := *fixture.world.session("p3")
	fixture.world.change(func() { fixture.world.session("p3").CodingSessionID = "another" })
	if session := progress(); session.ProgressFraction != nil {
		t.Fatalf("said by the conversation before: %+v", session)
	}
	fixture.world.change(func() { *fixture.world.session("p3") = kept })
	// New work begins it over.
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "p3", InstructionText: "Paint the door.", CodingWorkStart: models.CodingWorkStartContinue}); err != nil {
		t.Fatal(err)
	}
	fixture.worker.waitGroup.Wait()
	if session := progress(); session.ProgressFraction != nil {
		t.Fatalf("new work begins at nothing: %+v", session)
	}
	if err := report(1); err != nil {
		t.Fatal(err)
	}
	if session, err := fixture.worker.ReportCodingProgress(t.Context(), fixture.agent.ID, "", "p3", "", nil, ""); err != nil || session.ProgressFraction != nil || progress().ProgressFraction != nil {
		t.Fatalf("taken away: %+v %v", session, err)
	}
}

func TestABlockedGoalIsItsLeadsToPutRight(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	saidAt := time.Now().Add(-time.Minute)
	block := func() {
		fixture.world.change(func() {
			fixture.world.session("p2").HerdrSessionState = computer.HerdrSessionStateIdle
			report := fixture.world.reports["p2"]
			report.GoalText, report.CodingGoalState, report.GoalReason = "The oven is in", computer.CodingGoalStateFailed, "the wall is not dry"
			report.LastAgentText, report.LastAgentTextAt = "I cannot go on.", &saidAt
		})
	}
	block()
	now := time.Now()
	fixture.look(now)
	typed := fixture.world.said()
	if len(typed) != 1 || !strings.HasPrefix(typed[0], "p1: TeaNode, to you as the lead: Oven (laptop, pane p2) says its goal cannot be met: the wall is not dry.") || !strings.Contains(typed[0], "put it right yourself") {
		t.Fatalf("the lead is told, though it watches nothing: %q", typed)
	}
	fixture.look(now.Add(10 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatalf("told once: %q", typed)
	}
	team, err := fixture.worker.CodingTeam(t.Context(), fixture.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range team.Projects[0].Sessions {
		if session.PaneID == "p2" && (session.TeamAttention != "" || session.LeadAttention != TeamAttentionGoalFailed) {
			t.Fatalf("the person need not look, the lead does: %+v", session)
		}
	}
	// Blocked again after more was said is told again.
	saidAt = saidAt.Add(time.Minute)
	block()
	fixture.look(now.Add(20 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 {
		t.Fatalf("told of the next time: %q", typed)
	}
	// What a lead is told without asking is not among what it waits for.
	if watches, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Planner"}); err != nil || len(watches) != 1 || watches[0].WatchKind != models.CodingWatchProject {
		t.Fatalf("only the one it asked for: %+v %v", watches, err)
	}

	// With no lead running, it is the person's to see.
	fixture.world.change(func() { fixture.world.sessions = fixture.world.sessions[1:] })
	fixture.look(now.Add(30 * time.Minute))
	if team, err = fixture.worker.CodingTeam(t.Context(), fixture.agent.ID); err != nil {
		t.Fatal(err)
	}
	for _, session := range team.Projects[0].Sessions {
		if session.PaneID == "p2" && session.TeamAttention != TeamAttentionGoalFailed {
			t.Fatalf("nobody else would look: %+v", session)
		}
	}
}

func TestSessionsKeepTheirPlaceWhateverTheyDo(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	order := func() []string {
		t.Helper()
		fixture.worker.forgetTeamReports(fixture.agent.ID)
		team, err := fixture.worker.CodingTeam(t.Context(), fixture.agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, session := range team.Projects[0].Sessions {
			names = append(names, session.SessionName)
		}
		return names
	}
	expected := []string{"Planner", "Oven", "Sink"}
	if names := order(); !slices.Equal(names, expected) {
		t.Fatalf("the lead, then by name: %v", names)
	}
	fixture.world.change(func() {
		fixture.world.session("p2").HerdrSessionState = computer.HerdrSessionStateIdle
		fixture.world.session("p3").HerdrSessionState = computer.HerdrSessionStateAsking
	})
	if names := order(); !slices.Equal(names, expected) {
		t.Fatalf("the same when others work or ask: %v", names)
	}
}

func TestASessionOpensWhereItsProjectWorksAndTheLeadIsTold(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	open := func(open *CodingOpen) error {
		_, err := fixture.worker.OpenCodingSession(t.Context(), fixture.agent.ID, open)
		return err
	}
	team, err := fixture.worker.CodingTeam(t.Context(), fixture.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	folders := team.Projects[0].ProjectFolders
	if len(folders) != 1 || folders[0].WorkingDirectory != "/srv/robin/kitchen" || folders[0].SessionCount != 3 {
		t.Fatalf("one folder, of three sessions: %+v", folders)
	}
	if err := open(&CodingOpen{ProjectID: fixture.project.ID, CodingAgentKind: "abacus"}); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("only what can be opened is: %v", err)
	}
	if err := open(&CodingOpen{ProjectID: fixture.project.ID, CodingAgentKind: computer.CodingAgentKindCodex}); err != nil {
		t.Fatalf("OpenCodingSession: %s", err)
	}
	fixture.world.change(func() {
		if len(fixture.world.opened) != 1 || fixture.world.opened[0].Directory != "/srv/robin/kitchen" || fixture.world.opened[0].CodingAgentKind != computer.CodingAgentKindCodex {
			t.Errorf("opened in the project's folder: %+v", fixture.world.opened)
		}
		fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateAsking
	})
	now := time.Now()
	fixture.look(now)
	if said := fixture.world.said(); len(said) != 0 {
		t.Fatalf("a lead that waits for an answer is told later: %q", said)
	}
	fixture.world.change(func() { fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateIdle })
	fixture.look(now.Add(90 * time.Second))
	said := fixture.world.said()
	if len(said) != 1 || !strings.HasPrefix(said[0], "p1: TeaNode, to you as the lead:\n- TeaNode, 1 min ago: a new Codex session was opened for Kitchen") || !strings.Contains(said[0], "pane p9") {
		t.Fatalf("the lead is told: %q", said)
	}
	fixture.look(now.Add(10 * time.Minute))
	if said := fixture.world.said(); len(said) != 0 {
		t.Fatalf("once: %q", said)
	}
	if err := open(&CodingOpen{ProjectID: fixture.project.ID, SenderPaneID: "p1"}); err != nil {
		t.Fatal(err)
	}
	fixture.look(now.Add(20 * time.Minute))
	if said := fixture.world.said(); len(said) != 0 {
		t.Fatalf("a lead is not told of what it did itself: %q", said)
	}
}

func TestASessionRetiresOnceItIsDone(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	retire := func(paneId string) (*models.CodingAssignment, error) {
		assignment, err := fixture.worker.RetireCodingSession(t.Context(), fixture.agent.ID, "", paneId, "")
		fixture.worker.waitGroup.Wait()
		return assignment, err
	}
	isThere := func(paneId string) bool {
		isThere := false
		fixture.world.change(func() { isThere = fixture.world.session(paneId) != nil })
		return isThere
	}
	if _, err := retire("p1"); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("the lead does not retire: %v", err)
	}
	retiring, err := retire("p2")
	if err != nil || retiring.AssignmentStatus != models.CodingAssignmentWaitingToRetire {
		t.Fatalf("RetireCodingSession: %+v, %v", retiring, err)
	}
	if again, err := retire("p2"); err != nil || again.ID != retiring.ID {
		t.Fatalf("asked twice it is the same: %+v, %v", again, err)
	}
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "p2", TaskName: "Grill"}); !errors.Is(err, ErrTeamRefused) {
		t.Fatalf("it is given no more work: %v", err)
	}
	now := time.Now()
	fixture.look(now)
	if said := fixture.world.said(); len(said) != 1 || !strings.Contains(said[0], "Oven (") || !strings.Contains(said[0], "Give it no more work") {
		t.Fatalf("the lead is told that it retires: %q", said)
	}
	longAgo := now.Add(-time.Hour)
	// Each of these keeps it open; the last change leaves nothing to do.
	for index, change := range []func(session *computer.HerdrSession, report *computer.CodingSessionReport){
		func(session *computer.HerdrSession, report *computer.CodingSessionReport) {},
		func(session *computer.HerdrSession, report *computer.CodingSessionReport) {
			session.HerdrSessionState, report.LastWrittenAt, report.CodingGoalState = computer.HerdrSessionStateIdle, &longAgo, computer.CodingGoalStateActive
		},
		func(_ *computer.HerdrSession, report *computer.CodingSessionReport) {
			report.CodingGoalState, report.RunningCommandCount = computer.CodingGoalStateMet, 1
		},
		func(_ *computer.HerdrSession, report *computer.CodingSessionReport) {
			report.RunningCommandCount, report.RunningSubagentCount = 0, 1
		},
		func(_ *computer.HerdrSession, report *computer.CodingSessionReport) {
			report.RunningSubagentCount, report.LastWrittenAt = 0, &now
		},
	} {
		fixture.world.change(func() { change(fixture.world.session("p2"), fixture.world.reports["p2"]) })
		fixture.look(now)
		if !isThere("p2") {
			t.Fatalf("closed before it was done, at %d", index)
		}
	}
	fixture.world.change(func() { fixture.world.reports["p2"].LastWrittenAt = &longAgo })
	fixture.world.said()

	// Work on its way to it, or a note it still owes, keeps it open too.
	done := &TeamSession{ComputerName: "maple", PaneID: "p2", HerdrSessionState: computer.HerdrSessionStateIdle, LastWrittenAt: &longAgo, isReported: true}
	for name, each := range map[string]*models.CodingAssignment{
		"work": {AgentID: "a", AssignmentStatus: models.CodingAssignmentWaitingForHandoff, ComputerName: done.ComputerName, PaneID: "p2"},
		"note": {AgentID: "a", AssignmentStatus: models.CodingAssignmentWaitingForHandoff, SourceComputerName: done.ComputerName, SourcePaneID: "p2"},
	} {
		if isSessionDone("a", done, []*models.CodingAssignment{each}, nil, now) || !isSessionDone("b", done, []*models.CodingAssignment{each}, nil, now) {
			t.Errorf("%s keeps the session open, of the same agent only", name)
		}
	}
	fixture.look(now.Add(20 * time.Minute))
	if isThere("p2") {
		t.Fatal("done, it is closed")
	}
	fixture.look(now.Add(40 * time.Minute))
	if said := fixture.world.said(); len(said) != 1 || !strings.HasPrefix(said[0], "p1: ") || !strings.Contains(said[0], "is retired") {
		t.Fatalf("the lead is told that it is closed: %q", said)
	}

	// Taken back, it stays.
	fixture.world.change(func() { fixture.world.session("p3").HerdrSessionState = computer.HerdrSessionStateWorking })
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	if retiring, err = retire("p3"); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.worker.CancelCodingAssignment(t.Context(), fixture.agent.ID, retiring.ID); err != nil {
		t.Fatal(err)
	}
	fixture.world.change(func() {
		fixture.world.session("p3").HerdrSessionState, fixture.world.reports["p3"].LastWrittenAt = computer.HerdrSessionStateIdle, &longAgo
	})
	fixture.look(now.Add(time.Hour))
	if !isThere("p3") {
		t.Fatal("taken back, it is not closed")
	}
}

func TestProjectNeighborPrefersFolderThenLeadOnTheChosenComputer(t *testing.T) {
	t.Parallel()
	sessions := []*TeamSession{
		{ComputerName: "other", PaneID: "away", WorkingDirectory: "/work/copy"},
		{ComputerName: "desk", PaneID: "first"},
		{ComputerName: "desk", PaneID: "lead", IsLead: true},
		{ComputerName: "desk", PaneID: "same", WorkingDirectory: "/work/copy"},
	}
	for index, expected := range []string{"", "", "first", "lead", "same"} {
		if paneId := projectNeighbor(sessions[:index], "desk", "/work/copy"); paneId != expected {
			t.Errorf("with %d sessions got %q, want %q", index, paneId, expected)
		}
	}
}

func TestAutomaticYesLeavesAntigravityAndGrokToThePerson(t *testing.T) {
	t.Parallel()
	for _, each := range []struct{ kind, prompt, label string }{
		{computer.CodingAgentKindAntigravity, "Accessing workspace:\n/example/orchard\nDo you trust the contents of this project?", "Yes, I trust this folder"},
		{computer.CodingAgentKindGrok, "Do you trust the contents of this directory?\n/example/orchard", "Yes, proceed"},
		{computer.CodingAgentKindAntigravity, "Requesting permission for: date\nRun this command?", "Yes"},
		{computer.CodingAgentKindGrok, "Run this command?\ndate", "Yes, allow once"},
		{computer.CodingAgentKindAntigravity, "Bash command\ndate", "Yes"},
		{computer.CodingAgentKindGrok, "Would you like to run the following command?\n$ date", "Yes, proceed"},
	} {
		question := &computer.HerdrQuestion{HerdrQuestionKind: computer.HerdrQuestionKindToolApproval, QuestionText: each.prompt, Options: []computer.HerdrQuestionOption{{OptionNumber: 1, OptionLabel: each.label, HerdrOptionKind: computer.HerdrOptionKindChoice}}}
		if _, ok := oneTimeYes(each.kind, question); ok {
			t.Errorf("%s would automatically answer %q", each.kind, each.prompt)
		}
	}
}
