package codingteam

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func TestLeadFreshStart(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	worker, agentId := fixture.worker, fixture.agent.ID
	sender := CodingSender{Computer: "laptop", CodingSessionID: "session-p2"}
	if _, err := worker.FreshStartCodingLead(t.Context(), agentId, sender, "note", false); err == nil {
		t.Fatal("non-lead could clear")
	}
	sender.CodingSessionID = "session-p1"
	if _, err := worker.AskCodingQuestion(t.Context(), agentId, &CodingQuestionAsk{PaneID: "Planner", QuestionText: "Which color?"}); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.WatchCodingTeam(t.Context(), agentId, &CodingWatchAsk{PaneID: "Planner", TargetPaneID: "Oven"}); err != nil {
		t.Fatal(err)
	}
	fixture.world.change(func() {
		fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateWorking
		fixture.world.reports["p1"].RunningCommandCount = 1
	})
	if notice, err := worker.FreshStartCodingLead(t.Context(), agentId, sender, "keep working", false); err != nil || !strings.Contains(notice, "background") {
		t.Fatalf("%s %v", notice, err)
	}
	if _, err := worker.AnswerCodingQuestion(t.Context(), agentId, "KIT-1", "Green", "the phone"); err != nil {
		t.Fatal(err)
	}
	fixture.look(time.Now())
	if len(fixture.world.said()) != 0 {
		t.Fatal("cleared a working session")
	}
	fixture.world.change(func() { fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateIdle })
	fixture.look(time.Now())
	fixture.look(time.Now())
	if typed := fixture.world.said(); len(typed) != 2 || typed[0] != "p1: /clear" || !strings.Contains(typed[1], "keep working") {
		t.Fatal(typed)
	}
	worker.deliverCodingAnswers(t.Context(), time.Now().Add(2*time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "Green") {
		t.Fatalf("lost answer during fresh start: %q", typed)
	}
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		project, err := tx.GetCodingProject(agentId, fixture.project.ID)
		if err != nil {
			return err
		}
		watches, err := tx.ListCodingWatches(agentId)
		if err != nil {
			return err
		}
		if project.LeadCodingSessionID != "session-p1-cleared" || len(watches) != 1 || watches[0].WatcherCodingSessionID != project.LeadCodingSessionID {
			t.Fatalf("lost lead or watch: %s %+v", project.LeadCodingSessionID, watches)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestExhaustedHandoffWaitsForDestination(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.change(func() {
		fixture.world.accounts[0].UsageWindows[0].UsedPercent = 100
		fixture.world.session("p1").TranscriptPath = "/workspace/notes/session.jsonl"
		fixture.world.session("p3").HerdrSessionState = computer.HerdrSessionStateWorking
		fixture.world.reports["p3"].AccountKey = "second"
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	if _, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: "Sink", FromPaneID: "Planner", CodingWorkStart: models.CodingWorkStartContinue}); err != nil {
		t.Fatal(err)
	}
	fixture.worker.waitGroup.Wait()
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatal(typed)
	}
	checkLead := func(pane string) {
		if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
			project, err := tx.GetCodingProject(fixture.agent.ID, fixture.project.ID)
			if err == nil && project.LeadPaneID != pane {
				t.Fatalf("expected %s, got %s", pane, project.LeadPaneID)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	checkLead("p1")
	fixture.world.change(func() { fixture.world.session("p3").HerdrSessionState = computer.HerdrSessionStateIdle })
	fixture.look(time.Now())
	if typed := fixture.world.said(); len(typed) != 2 || !strings.Contains(typed[1], "No handoff note") || !strings.Contains(typed[1], "session.jsonl") {
		t.Fatal(typed)
	}
	checkLead("p3")
}

func TestCodingTransferReservesBothEnds(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	handoff := func(from, to string) error {
		_, err := fixture.worker.AssignCodingWork(t.Context(), fixture.agent.ID, &CodingAssign{PaneID: to, FromPaneID: from, CodingWorkStart: models.CodingWorkStartContinue})
		fixture.worker.waitGroup.Wait()
		return err
	}
	if err := handoff("Planner", "Sink"); err != nil {
		t.Fatal(err)
	}
	if handoff("Sink", "Planner") == nil || handoff("Sink", "Oven") == nil || handoff("Oven", "Planner") == nil {
		t.Fatal("overlapping handoffs accepted")
	}
	if _, err := fixture.worker.FreshStartCodingLead(t.Context(), fixture.agent.ID, CodingSender{Computer: "laptop", CodingSessionID: "session-p1"}, "note", false); err == nil {
		t.Fatal("fresh start during transfer")
	}
}

func TestCodingTransferUncertainNoteKeepsGoal(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.change(func() {
		fixture.world.reports["p1"].CodingGoalState = computer.CodingGoalStateActive
		fixture.world.reports["p1"].GoalText = "Check the order."
		fixture.world.isTypingUncertain = true
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	view, err := fixture.worker.viewTeam(t.Context(), fixture.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	source, target := view.session("laptop", "p1"), view.session("laptop", "p3")
	assignment := &models.CodingAssignment{AgentID: fixture.agent.ID, ComputerName: "laptop", PaneID: "p3", SourceComputerName: "laptop", SourcePaneID: "p1", GoalText: source.GoalText, InstructionText: "Take over.", SentStepCount: 1, Transfer: transferOf(view, source, target), AssignmentStatus: models.CodingAssignmentWaitingForIdle}
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error { _, err := tx.CreateCodingAssignment(assignment); return err }); err != nil {
		t.Fatal(err)
	}
	fixture.look(time.Now())
	if typed := fixture.world.said(); len(typed) != 1 || typed[0] != "p3: Take over." {
		t.Fatalf("unexpected sends: %q", typed)
	}
}
