package codingteam

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestWatchDoesNotFollowAReusedPane(t *testing.T) {
	watch := &models.CodingWatch{WatcherComputerName: "orchard", WatcherPaneID: "p1", WatcherCodingSessionID: "conversation-1"}
	if isWatchOf(watch, &TeamSession{ComputerName: "orchard", PaneID: "p1", CodingSessionID: "conversation-2"}) {
		t.Fatal("a different conversation inherited the watch")
	}
	if !isWatchOf(watch, &TeamSession{ComputerName: "orchard", PaneID: "p2", CodingSessionID: "conversation-1"}) {
		t.Fatal("the original conversation lost the watch")
	}
}

func TestHookDoesNotTakeTheRoleOfAPreviousConversation(t *testing.T) {
	fixture := newTeamFixture(t)
	role := fixture.worker.Role(t.Context(), fixture.agent.ID, &RoleRequest{ComputerName: "laptop", PaneID: "p1", SessionID: "another"})
	if strings.Contains(role, "You lead") || role == "" {
		t.Fatalf("expected a refusal, got %q", role)
	}
}

func TestCallerRequiresAnExactLocalConversation(t *testing.T) {
	local := &TeamSession{ComputerName: "orchard", PaneID: "w1:p1", CodingSessionID: "conversation-a", SessionName: "conversation-b", PaneName: "conversation-c"}
	other := &TeamSession{ComputerName: "garden", PaneID: local.PaneID, CodingSessionID: "conversation-b"}
	view := &teamView{sessions: []*TeamSession{other, local}, computers: []*TeamComputer{{ComputerName: "orchard", IsAnswering: true, areSessionsKnown: true}}}
	if got, err := view.caller("ORCHARD", "", "conversation-a"); err != nil || got != local {
		t.Fatalf("local conversation: %v %v", got, err)
	}
	for _, id := range []string{other.CodingSessionID, local.PaneName, local.PaneID, "unknown"} {
		if got, err := view.caller("orchard", "", id); got != nil || err == nil {
			t.Errorf("%q matched %v", id, got)
		}
	}
	if got, err := view.caller("", "", local.CodingSessionID); got != nil || err == nil {
		t.Error("accepted a missing computer")
	}
	view.computers[0].IsAnswering = false
	if got, err := view.caller("orchard", "", local.CodingSessionID); got != nil || err == nil {
		t.Error("accepted a stale report")
	}
	view.computers[0].IsAnswering = true
	view.sessions = append(view.sessions, &TeamSession{ComputerName: "orchard", PaneID: "w1:p3", CodingSessionID: local.CodingSessionID})
	if got, err := view.caller("orchard", "", local.CodingSessionID); got != nil || err == nil {
		t.Error("accepted a duplicate conversation")
	}
}

func TestTeamWritesRejectAnotherSessionEvenWhenItsNameMatches(t *testing.T) {
	fixture := newTeamFixture(t)
	worker, agentId := fixture.worker, fixture.agent.ID
	const computerName = "laptop"
	const missingId = "Planner"
	if _, err := worker.ReportCodingProgress(t.Context(), agentId, computerName, "", missingId, pointerTo(0.5), "checking"); err == nil {
		t.Error("progress used the task name")
	}
	if _, err := worker.AskCodingQuestion(t.Context(), agentId, &CodingQuestionAsk{ComputerName: computerName, CodingSessionID: missingId, QuestionText: "Ready?"}); err == nil {
		t.Error("ask used the task name")
	}
	if _, err := worker.ReportCodingProject(t.Context(), agentId, &CodingProjectReport{ComputerName: computerName, CodingSessionID: missingId, ProjectSaid: "KIT", HeadlineText: pointerTo("checking")}); err == nil {
		t.Error("report used the named project to bypass the identity check")
	}
	if _, err := worker.WatchCodingTeam(t.Context(), agentId, &CodingWatchAsk{ComputerName: computerName, CodingSessionID: missingId, TargetPaneID: "Sink"}); err == nil {
		t.Error("watch used the task name")
	}
	if got, err := worker.ReportCodingProgress(t.Context(), agentId, computerName, "", "session-p3", pointerTo(0.5), "checking"); err != nil || got.PaneID != "p3" {
		t.Fatalf("progress: %v %v", got, err)
	}
	fixture.world.change(func() { fixture.world.session("p3").CodingSessionID = "replacement" })
	if _, err := worker.ReportCodingProgress(t.Context(), agentId, computerName, "", "session-p3", pointerTo(0.6), "checking"); err == nil {
		t.Error("progress used the previous occupant of the pane")
	}
}

func TestAReplacementInTheSameDirectoryCannotReportAsTheLead(t *testing.T) {
	fixture := newTeamFixture(t)
	fixture.world.change(func() { fixture.world.session("p1").CodingSessionID = "replacement" })
	if _, err := fixture.worker.ReportCodingProgress(t.Context(), fixture.agent.ID, "laptop", "", "replacement", pointerTo(0.3), "checking"); err == nil {
		t.Error("the new conversation reported on the previous lead's project")
	}
}

func TestProjectWatchFollowsTheLeadAfterClear(t *testing.T) {
	fixture := newTeamFixture(t)
	fixture.change(t, &CodingProjectChange{IsLeadKeptRunning: pointerTo(true)})
	for _, target := range []string{"", "Oven"} {
		if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Planner", TargetPaneID: target}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	fixture.look(now)
	fixture.world.change(func() { fixture.world.session("p1").CodingSessionID = "new-conversation" })
	fixture.look(now.Add(2 * time.Minute))
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		watches, err := tx.ListCodingWatches(fixture.agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, watch := range watches {
			if watch.WatchKind == models.CodingWatchSession {
				t.Error("the new conversation inherited a personal watch")
			}
			if watch.WatchKind == models.CodingWatchProject && watch.ProjectID == fixture.project.ID && watch.WatcherCodingSessionID == "new-conversation" {
				found = true
			}
		}
		if !found {
			t.Error("the lead lost its project watch")
		}
	})
	fixture.world.change(func() {
		fixture.world.session("p2").HerdrSessionState = computer.HerdrSessionStateIdle
		fixture.world.reports["p2"].LastAgentText = "Ready to check."
		fixture.world.reports["p2"].LastAgentTextAt = &now
	})
	fixture.look(now.Add(3 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.HasPrefix(typed[0], "p1: ") || !strings.Contains(typed[0], "Ready to check.") {
		t.Fatalf("expected the new lead conversation to hear the update once: %q", typed)
	}
}
