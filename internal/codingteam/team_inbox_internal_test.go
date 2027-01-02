package codingteam

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func TestLeadInboxBusyDay(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	lead := &TeamSession{ComputerName: fixture.project.LeadComputerName, PaneID: fixture.project.LeadPaneID}
	start := time.Now()
	listCount, toldCount := 0, 0
	var previous time.Time
	deliver := func(now time.Time) {
		fixture.worker.deliverLeadMessages(t.Context(), fixture.project, lead, now)
		for _, typed := range fixture.world.said() {
			if !previous.IsZero() && now.Sub(previous) < 10*time.Minute {
				t.Fatal("interrupted early")
			}
			previous = now
			listCount++
			for _, line := range strings.Split(typed, "\n")[1:] {
				if !strings.HasPrefix(line, "- worker") || !strings.HasSuffix(line, fmt.Sprintf(": report %d", toldCount)) {
					t.Fatalf("out of order or lost: %s", line)
				}
				toldCount++
			}
		}
	}
	for index := range 1000 {
		now := start.Add(time.Duration(index) * 24 * time.Hour / 1000)
		if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
			return tx.CreateLeadMessage(fixture.agent.ID, &models.CodingLeadMessage{ProjectID: fixture.project.ID, SenderName: "worker", MessageText: fmt.Sprintf("report %d", index), CreatedAt: now})
		}); err != nil {
			t.Fatal(err)
		}
		deliver(now)
	}
	deliver(start.Add(24*time.Hour + 10*time.Minute))
	if listCount > 145 || toldCount != 1000 {
		t.Fatalf("%d lists, %d messages", listCount, toldCount)
	}
	t.Logf("%d lists, %d messages", listCount, toldCount)
}

func TestLeadInboxDelivery(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	worker, agentId := fixture.worker, fixture.agent.ID
	tell := func(messageText string, isUrgent bool) *models.CodingLeadMessage {
		entry, err := worker.TellCodingLead(t.Context(), agentId, CodingSender{Pane: "Oven"}, "", messageText, isUrgent)
		if err != nil {
			t.Fatal(err)
		}
		return entry
	}
	if fixture.project.LeadMessageMinutes != 10 {
		t.Fatal("missing default")
	}
	now := time.Now()
	tell("first", false)
	fixture.look(now)
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "Oven: first") {
		t.Fatal(typed)
	}
	longText := strings.Repeat("文", 401)
	tell("next", false)
	tell("urgent", true)
	fixture.look(now.Add(time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "Oven: urgent\n- Oven: next") {
		t.Fatal(typed)
	}
	longEntry := tell(longText, false)
	tell("next", false)
	fixture.look(now.Add(10 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatal("urgent delivery did not restart the interval", typed)
	}
	fixture.world.change(func() { fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateAsking })
	fixture.look(now.Add(11 * time.Minute))
	fixture.world.change(func() { fixture.world.sessions = fixture.world.sessions[1:] })
	fixture.look(now.Add(11 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatal(typed)
	}
	fixture.change(t, &CodingProjectChange{LeadPaneID: pointerTo("Sink"), LeadComputerName: pointerTo("laptop")})
	fixture.look(now.Add(12 * time.Minute))
	typed := fixture.world.said()
	if len(typed) != 1 || !strings.HasPrefix(typed[0], "p3:") || !strings.Contains(typed[0], "401 characters") || !strings.Contains(typed[0], "teanode team inbox "+longEntry.ID) || !strings.Contains(typed[0], "min ago: next") {
		t.Fatal(typed)
	}
	full, err := worker.CodingInbox(t.Context(), agentId, CodingSender{}, longEntry.ID, false)
	if err != nil || len(full) != 1 || full[0].MessageText != longText || full[0].ToldAt == nil {
		t.Fatalf("full message: %v %v", full, err)
	}
	tell("collect", false)
	if _, err := worker.CodingInbox(t.Context(), agentId, CodingSender{Pane: "Oven"}, "", false); err == nil {
		t.Fatal("worker emptied the inbox")
	}
	for _, expectedCount := range []int{1, 0} {
		entries, err := worker.CodingInbox(t.Context(), agentId, CodingSender{Pane: "Sink"}, "", false)
		if err != nil || len(entries) != expectedCount {
			t.Fatalf("collect: %v %v", entries, err)
		}
	}
}

func TestLeadInboxMarksUncertainDeliveryTold(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.change(t, &CodingProjectChange{LeadMessageMinutes: pointerTo(0)})
	now := time.Now()
	for _, report := range []string{"first", "second"} {
		if _, err := fixture.worker.TellCodingLead(t.Context(), fixture.agent.ID, CodingSender{Project: "KIT"}, "script", report, false); err != nil {
			t.Fatal(err)
		}
	}
	fixture.world.change(func() { fixture.world.isTypingUncertain = true })
	fixture.look(now)
	first := fixture.world.said()
	fixture.world.change(func() { fixture.world.isTypingUncertain = false })
	fixture.look(now.Add(time.Second))
	retry := fixture.world.said()
	if len(first) != 2 || len(retry) != 0 {
		t.Fatalf("first %q retry %q", first, retry)
	}
	fixture.look(now.Add(time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatal(typed)
	}
}

func TestCodingForecast(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	reset := now.Add(12 * time.Hour)
	window := &computer.CodingUsageWindow{WindowMinutes: 1440, ResetsAt: &reset, UsedPercent: 60}
	history := []*models.CodingUsageSample{{AccountKey: "plan", WindowMinutes: 1440, ResetsAt: reset.Add(time.Minute), ObservedAt: now.Add(-4 * time.Hour), UsedPercent: 50}}
	forecast := forecastWindow("plan", window, history, now, now, true)
	if forecast.IsAverage || forecast.ProjectedPercent != 90 || !forecast.ProjectedAt.Equal(reset) || forecast.IsWarning {
		t.Fatal(forecast)
	}
	history[0].ResetsAt = reset.Add(time.Hour)
	forecast = forecastWindow("plan", window, history, now, now, true)
	if !forecast.IsAverage || !forecast.IsWarning || !forecast.ProjectedAt.Equal(now.Add(8*time.Hour)) || len(forecast.Samples) != 1 {
		t.Fatal(forecast)
	}
	forecast = forecastWindow("plan", window, history, now, now.Add(7*time.Hour), true)
	if !forecast.IsStale || forecast.IsWarning {
		t.Fatal(forecast)
	}
	if forecastWindow("plan", window, nil, now, reset, true) != nil {
		t.Fatal("expired window")
	}
}

func TestCodingUsageStoredOnce(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	if err := fixture.worker.DeleteCodingProject(t.Context(), fixture.agent.ID, fixture.project.ID); err != nil {
		t.Fatal(err)
	}
	fixture.world.change(func() { fixture.world.isHerdrDown = true })
	now := time.Now()
	fixture.look(now)
	fixture.look(now.Add(10 * time.Minute))
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		samples, err := tx.ListUsageSamples(fixture.agent.ID, "account", now.Add(-usageHistory))
		if err != nil {
			return err
		}
		if len(samples) != 1 {
			t.Fatalf("%d samples", len(samples))
		}
		if err := tx.PruneCodingHistory(now.Add(16 * 24 * time.Hour)); err != nil {
			return err
		}
		samples, err = tx.ListUsageSamples(fixture.agent.ID, "account", now.Add(-usageHistory))
		if len(samples) != 0 {
			t.Fatal("old readings remain")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestLeadInboxDropsCancelledStatusRequest(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	now := time.Now()
	fixture.world.change(func() { fixture.world.isDraftOpen = true })
	fixture.change(t, &CodingProjectChange{StatusUpdateMinutes: pointerTo(15)})
	fixture.look(now)
	fixture.look(now.Add(time.Minute))
	entries, err := fixture.worker.CodingInbox(t.Context(), fixture.agent.ID, CodingSender{Project: "KIT"}, "", true)
	if err != nil || len(entries) != 1 || !entries[0].IsStatusRequest || entries[0].ToldAt != nil {
		t.Fatalf("pending requests: %v %v", entries, err)
	}
	fixture.change(t, &CodingProjectChange{StatusUpdateMinutes: pointerTo(0)})
	fixture.world.change(func() { fixture.world.isDraftOpen = false })
	fixture.look(now.Add(2 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatal(typed)
	}
}

func TestLeadInboxKeepsSuccessfulIndividualSends(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.change(t, &CodingProjectChange{LeadMessageMinutes: pointerTo(0)})
	now := time.Now()
	for _, report := range []string{"sent", "waiting"} {
		if _, err := fixture.worker.TellCodingLead(t.Context(), fixture.agent.ID, CodingSender{Project: "KIT"}, "script", report, false); err != nil {
			t.Fatal(err)
		}
	}
	fixture.worker.sessions = &failSecondSend{Sessions: fixture.worker.sessions}
	fixture.look(now)
	fixture.look(now.Add(time.Second))
	typed := fixture.world.said()
	if len(typed) != 2 || !strings.Contains(typed[0], "sent") || !strings.Contains(typed[1], "waiting") {
		t.Fatal(typed)
	}
}

type failSecondSend struct {
	Sessions
	sendCount int
}

func (self *failSecondSend) Send(ctx context.Context, agentId, computerName string, arguments *computer.HerdrArguments) (bool, error) {
	self.sendCount++
	if self.sendCount == 2 {
		return false, fmt.Errorf("draft open")
	}
	return self.Sessions.Send(ctx, agentId, computerName, arguments)
}

func TestLeadWatchUrgency(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	change := &computer.RepositoryChange{ChangeURL: kitchenRepository + "/pull/5", ChangeChecksState: computer.ChangeChecksRunning, ChangeState: computer.ChangeStateOpen, HasConflict: true}
	fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, AskedChange: change}
	for _, address := range []string{"", change.ChangeURL} {
		if _, err := fixture.worker.WatchCodingTeam(t.Context(), fixture.agent.ID, &CodingWatchAsk{PaneID: "Planner", ChangeURL: address}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := fixture.worker.TellCodingLead(t.Context(), fixture.agent.ID, CodingSender{Pane: "Sink"}, "", "start", false); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	fixture.look(now)
	if typed := fixture.world.said(); len(typed) != 1 {
		t.Fatal(typed)
	}
	fixture.world.change(func() {
		change.ChangeChecksState = computer.ChangeChecksFailed
		fixture.world.session("p2").HerdrSessionState = computer.HerdrSessionStateAsking
		fixture.world.session("p3").HerdrSessionState = computer.HerdrSessionStateWorking
	})
	fixture.look(now.Add(time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "failed") || !strings.Contains(typed[0], "waits for an answer") {
		t.Fatal(typed)
	}
	fixture.world.change(func() { fixture.world.session("p3").HerdrSessionState = computer.HerdrSessionStateIdle })
	fixture.look(now.Add(2 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatal(typed)
	}
	fixture.look(now.Add(11 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "Sink") {
		t.Fatal(typed)
	}
}

func TestLeadInboxUrgentFirstAndAge(t *testing.T) {
	now := time.Now()
	waiting := []*models.CodingLeadMessage{
		{SenderName: "worker", MessageText: "old", CreatedAt: now.Add(-7 * time.Minute)},
		{SenderName: "script", MessageText: "first", CreatedAt: now.Add(-time.Minute), IsUrgent: true},
		{SenderName: "worker", MessageText: "new", CreatedAt: now},
		{SenderName: "script", MessageText: "second", CreatedAt: now, IsUrgent: true},
	}
	if individual := dueMessages(waiting, 0, &now, now); len(individual) != 1 || individual[0] != waiting[1] {
		t.Fatal("urgent message should be first with individual delivery")
	}
	expected := leadOpening + "\n- script: first\n- script: second\n- worker, 7 min ago: old\n- worker: new"
	if typed := leadMessageText(dueMessages(waiting, 10, &now, now), now); typed != expected {
		t.Fatal(typed)
	}
}

type collectDuringSend struct {
	Sessions
	worker       *Team
	collected    []*models.CodingLeadMessage
	collectError error
}

func (self *collectDuringSend) Send(ctx context.Context, agentId, computerName string, arguments *computer.HerdrArguments) (bool, error) {
	duringSend, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	self.collected, self.collectError = self.worker.CodingInbox(duringSend, agentId, CodingSender{Pane: "Planner"}, "", false)
	return self.Sessions.Send(ctx, agentId, computerName, arguments)
}

func TestLeadInboxCollectionDuringSend(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	sender := &collectDuringSend{Sessions: fixture.worker.sessions, worker: fixture.worker}
	fixture.worker.sessions = sender
	if _, err := fixture.worker.TellCodingLead(t.Context(), fixture.agent.ID, CodingSender{Project: "KIT"}, "script", "report", false); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Minute)
	fixture.look(now)
	if sender.collectError != nil || len(sender.collected) != 1 {
		t.Fatalf("collection blocked during send: %v %v", sender.collected, sender.collectError)
	}
	entry, err := fixture.worker.CodingInbox(t.Context(), fixture.agent.ID, CodingSender{}, sender.collected[0].ID, false)
	if err != nil || len(entry) != 1 || entry[0].ToldAt == nil || !entry[0].ToldAt.After(now) {
		t.Fatalf("send overwrote collection: %v %v", entry, err)
	}
}

func TestLeadGoalAdvicePreservesUrgency(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	agentId := fixture.agent.ID
	watch := &models.CodingWatch{AgentID: agentId, ProjectID: fixture.project.ID, WatchKind: models.CodingWatchGoals, WatcherComputerName: "laptop", WatcherPaneID: "p1", TargetName: "Kitchen"}
	look := &watchLook{watch: watch, seenStates: map[string]string{}, newsLines: []string{"question"}, urgentLines: []string{"question"}}
	if err := fixture.worker.queueWatchNews(t.Context(), agentId, fixture.project, []*watchLook{look}, time.Now()); err != nil {
		t.Fatal(err)
	}
	entries, err := fixture.worker.CodingInbox(t.Context(), agentId, CodingSender{Project: "KIT"}, "", true)
	if err != nil || len(entries) != 1 || !entries[0].IsUrgent || !strings.Contains(entries[0].MessageText, goalAdvice) {
		t.Fatalf("missing urgent goal advice: %v %v", entries, err)
	}
}

func TestCodingForecastHistoryOnlyOnAccount(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	agentId := fixture.agent.ID
	now := time.Now()
	reset := *fixture.world.accounts[0].UsageWindows[0].ResetsAt
	sample := func(key string, age time.Duration) *models.CodingUsageSample {
		return &models.CodingUsageSample{AgentID: agentId, AccountKey: key, WindowMinutes: 10080, ResetsAt: reset, ObservedAt: now.Add(-age), UsedPercent: 80}
	}
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
		if err := tx.SaveUsageSamples([]*models.CodingUsageSample{sample("account", 48*time.Hour), sample("account", 4*time.Hour), sample("other", time.Hour)}); err != nil {
			return err
		}
		recent, err := tx.ListUsageSamples(agentId, "", now.Add(-24*time.Hour))
		if err != nil || len(recent) != 2 || recent[0].ObservedAt.Before(now.Add(-24*time.Hour)) {
			t.Fatalf("overview: %v %v", recent, err)
		}
		history, err := tx.ListUsageSamples(agentId, "account", now.Add(-usageHistory))
		if err != nil || len(history) != 2 || history[1].AccountKey != "account" {
			t.Fatalf("account: %v %v", history, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	team, err := fixture.worker.CodingTeam(t.Context(), agentId)
	if err != nil {
		t.Fatal(err)
	}
	overview := team.Accounts[0].UsageWindows[0].Forecast
	account, err := fixture.worker.CodingAccount(t.Context(), agentId, "account")
	if err != nil {
		t.Fatal(err)
	}
	graph := account.UsageWindows[0].Forecast
	if overview == nil || graph == nil || len(overview.Samples) != 0 || len(graph.Samples) != 3 || overview.ProjectedPercent != graph.ProjectedPercent || !overview.ProjectedAt.Equal(graph.ProjectedAt) {
		t.Fatalf("overview %+v graph %+v", overview, graph)
	}
}

func TestCodingLeadHint(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	agentId := fixture.agent.ID
	for _, pane := range []string{"p1", "p2"} {
		isLead, err := fixture.worker.IsCodingLead(t.Context(), agentId, "laptop", pane)
		if err != nil || isLead != (pane == "p1") {
			t.Fatalf("lead %s: %t %v", pane, isLead, err)
		}
	}
}

func TestLeadInboxRecoversAfterTypingBeforeRecording(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	project := fixture.project
	entry, err := fixture.worker.TellCodingLead(t.Context(), fixture.agent.ID, CodingSender{Project: project.ID}, "script", "report", false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	// Simulate the process stopping after the pane accepted the text.
	if _, err := fixture.worker.typeIntoSession(t.Context(), fixture.agent.ID, project.LeadComputerName, project.LeadPaneID, leadMessageText([]*models.CodingLeadMessage{entry}, now)); err != nil {
		t.Fatal(err)
	}
	fixture.look(now)
	fixture.look(now.Add(time.Second))
	if typed := fixture.world.said(); len(typed) != 2 || typed[0] != typed[1] {
		t.Fatal(typed)
	}
}

func TestWorkerKeepsGoingAfterReport(t *testing.T) {
	role := teamRoleText(&models.CodingProject{ProjectKey: "KIT"}, nil, &TeamSession{SessionName: "Oven"})
	if !strings.Contains(role, "teanode team tell") || !strings.Contains(role, "Keep working without waiting for an answer") {
		t.Fatal(role)
	}
}
