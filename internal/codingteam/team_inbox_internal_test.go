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
				if line != fmt.Sprintf("- worker: report %d", toldCount) {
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
	longEntry := tell(longText, false)
	tell("next", false)
	tell("urgent", true)
	fixture.look(now.Add(time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "urgent") || strings.Contains(typed[0], "next") {
		t.Fatal(typed)
	}
	fixture.world.change(func() { fixture.world.session("p1").HerdrSessionState = computer.HerdrSessionStateAsking })
	fixture.look(now.Add(10 * time.Minute))
	fixture.world.change(func() { fixture.world.sessions = fixture.world.sessions[1:] })
	fixture.look(now.Add(11 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 0 {
		t.Fatal(typed)
	}
	fixture.change(t, &CodingProjectChange{LeadPaneID: pointerTo("Sink"), LeadComputerName: pointerTo("laptop")})
	fixture.look(now.Add(12 * time.Minute))
	typed := fixture.world.said()
	if len(typed) != 1 || !strings.HasPrefix(typed[0], "p3:") || !strings.Contains(typed[0], "401 characters") || !strings.Contains(typed[0], "teanode team inbox "+longEntry.ID) || !strings.Contains(typed[0], "Oven: next") {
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

func TestLeadInboxRetriesUnrecordedDelivery(t *testing.T) {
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
	if len(first) != 1 || len(retry) != 2 || first[0] != retry[0] {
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
	forecast := forecastWindow("plan", window, history, now, now)
	if forecast.IsAverage || forecast.ProjectedPercent != 90 || !forecast.ProjectedAt.Equal(reset) || forecast.IsWarning {
		t.Fatal(forecast)
	}
	history[0].ResetsAt = reset.Add(time.Hour)
	forecast = forecastWindow("plan", window, history, now, now)
	if !forecast.IsAverage || !forecast.IsWarning || !forecast.ProjectedAt.Equal(now.Add(8*time.Hour)) || len(forecast.Samples) != 1 {
		t.Fatal(forecast)
	}
	forecast = forecastWindow("plan", window, history, now, now.Add(7*time.Hour))
	if !forecast.IsStale || forecast.IsWarning {
		t.Fatal(forecast)
	}
	if forecastWindow("plan", window, nil, now, reset) != nil {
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
		samples, err := tx.ListUsageSamples(fixture.agent.ID)
		if err != nil {
			return err
		}
		if len(samples) != 1 {
			t.Fatalf("%d samples", len(samples))
		}
		if err := tx.PruneCodingHistory(now.Add(16 * 24 * time.Hour)); err != nil {
			return err
		}
		samples, err = tx.ListUsageSamples(fixture.agent.ID)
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
	fixture.look(now.Add(10 * time.Minute))
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "Sink") {
		t.Fatal(typed)
	}
}
