package codingteam

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func suggestionFixture(t *testing.T) *teamFixture {
	t.Helper()
	fixture := newTeamFixture(t)
	now := time.Now().Add(-time.Minute)
	fixture.world.change(func() {
		fixture.world.health = &computer.ComputerHealth{CoreCount: 8, CPUUsedPercent: pointerTo(20.0), MemoryUsedBytes: pointerTo(int64(100)), MemoryTotalBytes: pointerTo(int64(200)), Disks: []*computer.ComputerDisk{{FreeBytes: 12_000_000_000}}}
		fixture.world.accounts[0].UsageWindows = []*computer.CodingUsageWindow{{WindowMinutes: 1440, UsedPercent: 96, ResetsAt: pointerTo(now.Add(12 * time.Hour))}}
		fixture.world.accounts[0].UsageObservedAt = &now
		fixture.world.accounts = append(fixture.world.accounts, &computer.CodingAccount{AccountKey: "other", CodingAgentKind: computer.CodingAgentKindCodex, UsageObservedAt: &now, UsageWindows: []*computer.CodingUsageWindow{{WindowMinutes: 1440, UsedPercent: 10, ResetsAt: pointerTo(now.Add(6 * time.Hour))}}})
	})
	fixture.worker.forgetTeamReports(fixture.agent.ID)
	return fixture
}

func (self *teamFixture) suggestion(t *testing.T) *CodingSuggestion {
	t.Helper()
	self.worker.forgetTeamReports(self.agent.ID)
	page, err := self.worker.CodingProjectPage(t.Context(), self.agent.ID, self.project.ID, nil, false)
	if err != nil || len(page.Suggestions) != 1 {
		t.Fatalf("cannot read suggestion %v %+v", err, page)
	}
	return page.Suggestions[0]
}

func TestCodingMoveOnlyOnRequest(t *testing.T) {
	t.Parallel()
	fixture := suggestionFixture(t)
	first := fixture.suggestion(t)
	if first.SuggestionKind != "move" || len(first.SessionNames) != 0 || len(first.WaitingNames) != 2 {
		t.Fatalf("offered an unapproved account: %+v", first)
	}
	fixture.change(t, &CodingProjectChange{AllowedAccountKeys: &[]string{"account", "other"}})
	plan := fixture.suggestion(t)
	if !plan.IsUrgent || len(plan.moves) != 2 || plan.moves[0].Transfer.PaceShare != 0.5 || plan.moves[1].Transfer.PaceShare != 1 || plan.moves[0].Transfer.IsLead || !plan.moves[1].Transfer.IsLead || !slices.Contains(plan.PausedNames, "Sink") || plan.TargetProjectedPercent > 100 {
		t.Fatalf("unexpected plan %+v", plan)
	}
	if len(fixture.world.opened) != 0 || len(fixture.world.said()) != 0 {
		t.Fatal("acted on a suggestion")
	}
	fixture.world.change(func() { fixture.world.health.CPUUsedPercent = pointerTo(95.0) })
	apply := func() (bool, error) {
		return fixture.worker.ApplyCodingSuggestion(t.Context(), fixture.agent.ID, fixture.project.ID, plan.SuggestionID, false)
	}
	if _, err := apply(); err == nil {
		t.Fatal("stale suggestion applied on busy machine")
	}
	fixture.world.change(func() { fixture.world.health.CPUUsedPercent = pointerTo(20.0) })
	if applied, err := apply(); err != nil || !applied {
		t.Fatal(err)
	}
	if _, err := apply(); err == nil {
		t.Fatal("queued duplicate moves")
	}
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		work, err := tx.ListOpenCodingAssignments()
		if err != nil {
			return err
		}
		if len(work) != 2 || work[1].Transfer.PreviousAssignmentID != work[0].ID || work[1].SourcePaneID != "p1" {
			t.Fatalf("work out of order: %v", work)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	fixture.change(t, &CodingProjectChange{AllowedAccountKeys: &[]string{}})
	fixture.look(time.Now())
	if len(fixture.world.opened) != 0 {
		t.Fatal("opened after permission was withdrawn")
	}
}

func TestCodingMoveCapacityAndDismissal(t *testing.T) {
	t.Parallel()
	fixture := suggestionFixture(t)
	fixture.change(t, &CodingProjectChange{AllowedAccountKeys: &[]string{"other"}})
	fixture.world.change(func() { fixture.world.accounts[1].UsageWindows[0].UsedPercent = 50 })
	partial := fixture.suggestion(t)
	if len(partial.moves) != 1 || len(partial.WaitingNames) != 1 || !partial.moves[0].Transfer.IsLead {
		t.Fatalf("expected room for lead only: %+v", partial)
	}
	if _, err := fixture.worker.ApplyCodingSuggestion(t.Context(), fixture.agent.ID, fixture.project.ID, partial.SuggestionID, true); err != nil {
		t.Fatal(err)
	}
	if after := fixture.suggestion(t); after.SuggestionKind != "none" {
		t.Fatalf("dismissed: %+v", after)
	}
	fixture.world.change(func() { fixture.world.accounts[1].UsageWindows[0].UsedPercent = 90 })
	if after := fixture.suggestion(t); after.SuggestionKind != "move" || len(after.SessionNames) > 0 {
		t.Fatalf("unsafe destination: %+v", after)
	}
}

func TestCodingSizeCountsAndLimits(t *testing.T) {
	t.Parallel()
	fixture := suggestionFixture(t)
	view, err := fixture.worker.viewTeam(t.Context(), fixture.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	project := view.projects[0]
	project.AllowedAccountKeys = []string{"other"}
	view.accounts = view.accounts[1:]
	forecastAccounts(view.accounts, nil, view.observedAt, false)
	page := &CodingProjectPage{WorkItems: []*TeamWorkItem{{TeamWorkState: TeamWorkNotStarted}, {TeamWorkState: TeamWorkOpen, IsChange: true}}}
	view.suggestions(page, project, nil, nil)
	if one := page.Suggestions[0]; one.SuggestionKind != "open" || one.WaitingCount != 1 || one.OpenChangeCount != 1 || one.WorkingCount != 1 || one.IdleCount != 2 {
		t.Fatalf("%+v", one)
	}
	view.computers[0].ComputerHealth.Disks[0].FreeBytes = 10
	page.Suggestions = nil
	view.suggestions(page, project, nil, nil)
	if page.Suggestions[0].SuggestionKind != "none" {
		t.Fatal("suggested a full disk")
	}
	page = &CodingProjectPage{}
	view.observedAt = view.observedAt.Add(24 * time.Hour)
	view.suggestions(page, project, nil, nil)
	if one := page.Suggestions[0]; one.SuggestionKind != "retire" || one.retire.IsLead {
		t.Fatalf("%+v", one)
	}
}

func TestCodingMoveLeadToNewTab(t *testing.T) {
	t.Parallel()
	fixture := suggestionFixture(t)
	fixture.suggestion(t)
	fixture.world.change(func() {
		fixture.world.reports["p3"].AccountKey = "other"
		fixture.world.accounts[0].UsageWindows[0].UsedPercent = 100
		fixture.world.session("p2").HerdrSessionState = computer.HerdrSessionStateIdle
	})
	if plan := fixture.suggestion(t); len(plan.moves) != 0 {
		t.Fatal("a new session silently widened the account setting")
	}
	fixture.change(t, &CodingProjectChange{AllowedAccountKeys: &[]string{"other"}})
	plan := fixture.suggestion(t)
	if len(plan.moves) != 1 || plan.moves[0].PaneID != "" {
		t.Fatalf("expected to open a tab: %+v", plan)
	}
	if _, err := fixture.worker.ApplyCodingSuggestion(t.Context(), fixture.agent.ID, fixture.project.ID, plan.SuggestionID, false); err != nil {
		t.Fatal(err)
	}
	fixture.look(time.Now())
	if len(fixture.world.opened) != 1 || len(fixture.world.said()) != 0 {
		t.Fatal("expected one empty tab")
	}
	fixture.world.change(func() {
		fixture.world.session("p9").CodingSessionID = "session-p9"
		fixture.world.reports["p9"] = &computer.CodingSessionReport{PaneID: "p9", AccountKey: "other", RepositoryURL: kitchenRepository}
	})
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		_, err := tx.CreateCodingAssignment(&models.CodingAssignment{AgentID: fixture.agent.ID, ComputerName: "laptop", PaneID: "p1", InstructionText: "follow up", AssignmentStatus: models.CodingAssignmentWaitingForIdle})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	fixture.look(time.Now())
	fixture.look(time.Now())
	typed := fixture.world.said()
	if len(typed) != 3 || !strings.Contains(typed[1], "No handoff note") || typed[2] != "p9: follow up" {
		t.Fatalf("wrong recipient: %q", typed)
	}
}
