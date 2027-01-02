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
	fixture.world.change(func() { fixture.world.health.Disks[0].FreeBytes = 1000 })
	apply := func() (bool, error) {
		return fixture.worker.ApplyCodingSuggestion(t.Context(), fixture.agent.ID, fixture.project.ID, plan.SuggestionID, false)
	}
	if _, err := apply(); err == nil {
		t.Fatal("stale suggestion applied on full disk")
	}
	fixture.world.change(func() { fixture.world.health.Disks[0].FreeBytes = 12_000_000_000 })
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
	view.suggestions(page, project, nil, nil, "")
	if one := page.Suggestions[0]; one.SuggestionKind != "open" || one.WaitingCount != 1 || one.OpenChangeCount != 1 || one.WorkingCount != 1 || one.IdleCount != 2 {
		t.Fatalf("%+v", one)
	}
	view.computers[0].ComputerHealth.Disks[0].FreeBytes = 10
	page.Suggestions = nil
	view.suggestions(page, project, nil, nil, "")
	if page.Suggestions[0].SuggestionKind != "none" {
		t.Fatal("suggested a full disk")
	}
	page = &CodingProjectPage{}
	view.observedAt = view.observedAt.Add(24 * time.Hour)
	view.suggestions(page, project, nil, nil, "")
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
		if fixture.world.session("p9").CodingSessionID != "" {
			t.Fatal("expected no id until the first message")
		}
		fixture.world.reports["p9"] = &computer.CodingSessionReport{PaneID: "p9", AccountKey: "other", RepositoryURL: kitchenRepository}
	})
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		_, err := tx.CreateCodingAssignment(&models.CodingAssignment{AgentID: fixture.agent.ID, ComputerName: "laptop", PaneID: "p1", InstructionText: "follow up", AssignmentStatus: models.CodingAssignmentWaitingForIdle})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	checkLead := func(sessionId string) {
		t.Helper()
		if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
			project, err := tx.GetCodingProject(fixture.agent.ID, fixture.project.ID)
			if err != nil {
				return err
			}
			if project.LeadPaneID != "p9" || project.LeadCodingSessionID != sessionId {
				t.Fatalf("unexpected lead %q %q", project.LeadPaneID, project.LeadCodingSessionID)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	fixture.look(time.Now())
	checkLead("")
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		pending, err := tx.ListUnidentifiedCodingTransfers()
		if err != nil {
			return err
		}
		if len(pending) != 1 {
			t.Fatalf("expected one pending transfer, got %d", len(pending))
		}
		_, err = tx.UpdateCodingAssignment(fixture.agent.ID, pending[0].ID, func(current *models.CodingAssignment) error {
			current.SentAt = pointerTo(time.Now().Add(-2 * time.Hour))
			return nil
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	fixture.world.change(func() { fixture.world.session("p9").CodingSessionID = "session-p9" })
	fixture.look(time.Now())
	checkLead("session-p9")
	typed := fixture.world.said()
	if len(typed) != 3 || !strings.Contains(typed[1], "No handoff note") || typed[2] != "p9: follow up" {
		t.Fatalf("wrong recipient: %q", typed)
	}
}

func TestCodingMoveIdleAndResetAccounts(t *testing.T) {
	t.Parallel()
	now := time.Now()
	reading := now.Add(-48 * time.Hour)
	window := &computer.CodingUsageWindow{WindowMinutes: 10080, UsedPercent: 22, ResetsAt: pointerTo(now.Add(24 * time.Hour))}
	account := &TeamAccount{AccountKey: "other", UsageObservedAt: &reading, UsageWindows: []*computer.CodingUsageWindow{window}}
	source := &TeamAccount{UsageObservedAt: &now, UsageWindows: []*computer.CodingUsageWindow{{WindowMinutes: 10080, UsedPercent: 96, ResetsAt: pointerTo(now.Add(24 * time.Hour))}}}
	forecastAccounts([]*TeamAccount{account, source}, nil, now, false)
	session := &TeamSession{AccountKey: "other", LastWrittenAt: pointerTo(reading.Add(-time.Minute)), HerdrSessionState: computer.HerdrSessionStateIdle}
	view := &teamView{observedAt: now, sessions: []*TeamSession{session}}
	if projected, _, fits := view.fitsAccount(account, source, 1); !fits || projected < 37.99 || projected > 38.01 {
		t.Fatalf("idle account projection %f, fits %t", projected, fits)
	}
	session.LastWrittenAt = &now
	if _, _, fits := view.fitsAccount(account, source, 1); fits {
		t.Fatal("used a stale reading after activity")
	}
	session.LastWrittenAt = nil
	session.HerdrSessionState = computer.HerdrSessionStateWorking
	if _, _, fits := view.fitsAccount(account, nil, 0); fits {
		t.Fatal("working session treated as idle")
	}
	session.HerdrSessionState = computer.HerdrSessionStateIdle
	window.HasReset = true
	window.Forecast = nil
	window.UsedPercent = 100
	window.ResetsAt = pointerTo(now.Add(-time.Hour))
	if projected, reset, fits := view.fitsAccount(account, source, 0.5); !fits || projected < 55 || projected > 56 || !reset.Equal(now.Add(167*time.Hour)) {
		t.Fatalf("reset account projection %f, reset %v, fits %t", projected, reset, fits)
	}
}

func TestCodingMoveStableSuggestion(t *testing.T) {
	t.Parallel()
	fixture := suggestionFixture(t)
	fixture.change(t, &CodingProjectChange{AllowedAccountKeys: &[]string{"other"}})
	plan := fixture.suggestion(t)
	originalId, originalKey := plan.SuggestionID, plan.dismissalKey()
	plan.WorkingCount++
	plan.IdleCount++
	plan.WaitingCount++
	plan.OpenChangeCount++
	plan.TargetProjectedPercent += 20
	plan.UsedPercent++
	slices.Reverse(plan.moves)
	plan.identify()
	if plan.SuggestionID != originalId || plan.dismissalKey() != originalKey {
		t.Fatal("a small change invalidated a press or dismissal")
	}
	plan.IsUrgent = false
	if plan.dismissalKey() == originalKey {
		t.Fatal("urgency did not invalidate dismissal")
	}
	plan.IsUrgent = true
	plan.UsedPercent = 100
	if plan.dismissalKey() == originalKey {
		t.Fatal("usage band did not invalidate dismissal")
	}
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		_, err := tx.UpdateCodingProject(fixture.agent.ID, fixture.project.ID, func(current *models.CodingProject) error {
			current.DismissedSuggestions = make([]string, 50)
			current.DismissedSuggestions[0] = "oldest"
			current.DismissedSuggestions[1] = "next"
			return nil
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	fixture.world.change(func() {
		fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateWorking
		fixture.world.accounts[0].UsageWindows[0].UsedPercent = 97
	})
	if _, err := fixture.worker.ApplyCodingSuggestion(t.Context(), fixture.agent.ID, fixture.project.ID, originalId, true); err != nil {
		t.Fatal(err)
	}
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		project, err := tx.GetCodingProject(fixture.agent.ID, fixture.project.ID)
		if err != nil {
			return err
		}
		keys := project.DismissedSuggestions
		if len(keys) != 50 || keys[0] != "next" || keys[49] != originalKey {
			t.Fatalf("unexpected dismissal history %v", keys)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCodingMoveWaitsForLoad(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"recovers", "timeout"} {
		t.Run(scenario, func(t *testing.T) {
			fixture := suggestionFixture(t)
			fixture.change(t, &CodingProjectChange{AllowedAccountKeys: &[]string{"other"}})
			plan := fixture.suggestion(t)
			fixture.world.change(func() { fixture.world.health.CPUUsedPercent = pointerTo(99.0) })
			if after := fixture.suggestion(t); after.SuggestionID != plan.SuggestionID || after.CPUUsedPercent >= 80 {
				t.Fatal("single peak hid suggestion")
			}
			fixture.world.change(func() { fixture.world.health.MemoryUsedBytes = pointerTo(int64(190)) })
			if _, err := fixture.worker.ApplyCodingSuggestion(t.Context(), fixture.agent.ID, fixture.project.ID, plan.SuggestionID, false); err != nil {
				t.Fatalf("load at press time blocked queuing a move: %v", err)
			}
			now := time.Now()
			fixture.world.change(func() {
				fixture.world.health.MemoryUsedBytes = pointerTo(int64(190))
				fixture.world.health.CPUUsedPercent = pointerTo(20.0)
			})
			fixture.look(now)
			fixture.look(now.Add(28 * time.Minute))
			if len(fixture.world.opened) != 0 {
				t.Fatal("opened on a busy computer")
			}
			if scenario == "recovers" {
				fixture.world.change(func() {
					fixture.world.health.MemoryUsedBytes = pointerTo(int64(80))
					fixture.world.health.CPUUsedPercent = pointerTo(10.0)
				})
				fixture.look(now.Add(29 * time.Minute))
				if len(fixture.world.opened) != 1 {
					t.Fatal("move did not resume")
				}
				return
			}
			fixture.look(now.Add(30 * time.Minute))
			if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
				work, err := tx.ListCodingAssignments(fixture.agent.ID, now.Add(-time.Hour))
				if err != nil {
					return err
				}
				if len(work) != 2 || work[0].AssignmentStatus != models.CodingAssignmentFailed || !strings.Contains(work[0].FailureText, "memory") || !strings.Contains(work[1].FailureText, work[0].SourcePaneName) || !strings.Contains(work[1].FailureText, work[0].FailureText) {
					for _, item := range work {
						t.Log(item.AssignmentStatus, item.FailureText)
					}
					t.Fatal("missing load or chain failure")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCodingMoveRejectsUnverifiedTab(t *testing.T) {
	t.Parallel()
	for _, mismatch := range []string{"tool", "account", "existing pane"} {
		t.Run(mismatch, func(t *testing.T) {
			fixture := suggestionFixture(t)
			fixture.change(t, &CodingProjectChange{AllowedAccountKeys: &[]string{"other"}})
			plan := fixture.suggestion(t)
			if _, err := fixture.worker.ApplyCodingSuggestion(t.Context(), fixture.agent.ID, fixture.project.ID, plan.SuggestionID, false); err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			fixture.look(now)
			fixture.world.change(func() {
				report := &computer.CodingSessionReport{PaneID: "p9", AccountKey: "other", RepositoryURL: kitchenRepository}
				fixture.world.reports["p9"] = report
				switch mismatch {
				case "tool":
					fixture.world.session("p9").CodingAgentKind = computer.CodingAgentKindClaude
				case "account":
					report.AccountKey = "account"
				}
			})
			if mismatch == "existing pane" {
				if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
					work, err := tx.ListOpenCodingAssignments()
					if err != nil {
						return err
					}
					_, err = tx.UpdateCodingAssignment(fixture.agent.ID, work[0].ID, func(item *models.CodingAssignment) error {
						item.Transfer.IsAwaitingSessionID = false
						return nil
					})
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			fixture.look(now.Add(assignmentGoneAfter + time.Minute))
			if typed := fixture.world.said(); len(typed) > 0 {
				t.Fatalf("sent work without confirming the tab: %q", typed)
			}
		})
	}
}

func TestCodingOpenForecast(t *testing.T) {
	t.Parallel()
	fixture := suggestionFixture(t)
	view, err := fixture.worker.viewTeam(t.Context(), fixture.agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	now := view.observedAt
	reset := now.Add(10 * time.Hour)
	project := view.projects[0]
	project.AllowedAccountKeys = []string{"first", "second"}
	addAccount := func(key, kind string, used, projected float64) *computer.CodingUsageWindow {
		window := &computer.CodingUsageWindow{WindowMinutes: 10080, UsedPercent: used, ResetsAt: &reset,
			Forecast: &computer.CodingForecast{ObservedAt: now, ProjectedAt: reset, ProjectedPercent: projected}}
		view.accounts = append(view.accounts, &TeamAccount{AccountKey: key, CodingAgentKind: kind,
			ComputerNames: []string{view.computers[0].ComputerName}, UsageWindows: []*computer.CodingUsageWindow{window}})
		view.sessions = append(view.sessions, &TeamSession{AccountKey: key, HerdrSessionState: computer.HerdrSessionStateWorking})
		return window
	}
	check := func(key string, projected float64) {
		t.Helper()
		page := &CodingProjectPage{WorkItems: []*TeamWorkItem{{TeamWorkState: TeamWorkNotStarted}}}
		view.suggestions(page, project, nil, nil, "")
		one := page.Suggestions[0]
		if key == "" && one.SuggestionKind == "none" {
			return
		}
		if one.SuggestionKind != "open" || one.accountKey != key || one.TargetProjectedPercent != projected || one.TargetResetsAt == nil || !one.TargetResetsAt.Equal(reset) {
			t.Fatalf("wanted %q at %g%%, got %+v", key, projected, one)
		}
	}
	view.accounts = nil
	first := addAccount("first", computer.CodingAgentKindCodex, 80, 88)
	check("", 0)
	first.UsedPercent, first.Forecast.ProjectedPercent = 30, 40
	check("first", 50)
	addAccount("second", computer.CodingAgentKindClaude, 38, 42)
	check("second", 46)
	view.sessions = append(view.sessions, &TeamSession{AccountKey: "first", LastWrittenAt: pointerTo(now.Add(-time.Hour))},
		&TeamSession{AccountKey: "first", LastAgentTextAt: pointerTo(now.Add(-25 * time.Hour))})
	check("first", 45)
	view.accounts = view.accounts[:1]
	first.UsedPercent, first.Forecast.ProjectedPercent = 75, 85
	check("first", 90)
	first.UsedPercent = 85
	check("first", 85)
}

func TestCodingOpenIdleForecast(t *testing.T) {
	t.Parallel()
	now := time.Now()
	reset := now.Add(10 * time.Hour)
	view := &teamView{observedAt: now}
	window := &computer.CodingUsageWindow{WindowMinutes: 1440, ResetsAt: &reset, UsedPercent: 50}
	target := &TeamAccount{AccountKey: "idle", CodingAgentKind: computer.CodingAgentKindClaude, UsageObservedAt: pointerTo(now.Add(-8 * time.Hour)), UsageWindows: []*computer.CodingUsageWindow{window}}
	view.accounts = []*TeamAccount{target}
	check := func(expected float64, shouldFit bool) {
		t.Helper()
		if projected, _, fits := view.fitsAccount(target, nil, 0); fits != shouldFit || projected != expected {
			t.Fatalf("at %g%% used, got %g%%, fits %t", window.UsedPercent, projected, fits)
		}
	}
	check(0, false)
	window.UsedPercent = 49
	check(49, true)
	for index, key := range []string{"slow", "middle", "fast", "other"} {
		kind := target.CodingAgentKind
		if key == "other" {
			kind = computer.CodingAgentKindCodex
		}
		peer := &computer.CodingUsageWindow{WindowMinutes: 1440, ResetsAt: &reset, UsedPercent: 10,
			Forecast: &computer.CodingForecast{ObservedAt: now, ProjectedAt: reset, ProjectedPercent: []float64{12, 18, 70, 60}[index]}}
		view.accounts = append(view.accounts, &TeamAccount{AccountKey: key, CodingAgentKind: kind, UsageWindows: []*computer.CodingUsageWindow{peer}})
		view.sessions = append(view.sessions, &TeamSession{AccountKey: key, LastAgentTextAt: &now})
	}
	view.sessions = append(view.sessions, &TeamSession{AccountKey: "middle", LastWrittenAt: &now})
	check(53, true)
	window.UsedPercent = 87
	check(0, false)
}
