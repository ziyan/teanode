package codingteam

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// overview is the fixture's project as the page has it now.
func (self *teamFixture) overview(t *testing.T) (*CodingTeam, *TeamProject) {
	t.Helper()
	self.worker.forgetTeamReports(self.agent.ID)
	team, err := self.worker.CodingTeam(t.Context(), self.agent.ID)
	if err != nil || len(team.Projects) != 1 {
		t.Fatalf("CodingTeam: %+v %v", team, err)
	}
	self.worker.waitGroup.Wait()
	return team, team.Projects[0]
}

func (self *teamFixture) cards(t *testing.T) []*models.AgentFeedItem {
	t.Helper()
	var items []*models.AgentFeedItem
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		page, _, err := tx.ListAgentFeedItems(self.owner.ID, nil, 10, false, time.Now().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		items = page
	})
	return items
}

func TestALeadReportsItsProject(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	report := func(report CodingProjectReport) (*models.CodingProject, error) {
		return fixture.worker.ReportCodingProject(t.Context(), fixture.agent.ID, &report)
	}
	steps := []models.CodingProjectStep{{StepLabel: " Oven\n", StepState: models.CodingStepDone}, {StepLabel: "Sink", StepState: models.CodingStepInProgress}}
	project, err := report(CodingProjectReport{PaneID: "Planner", ProgressFraction: pointerTo(0.4), HeadlineText: pointerTo("The oven\nis in."), ProjectSteps: &steps, NextText: pointerTo("the lights")})
	if err != nil || project.ID != fixture.project.ID || project.HeadlineText != "The oven is in." || project.ProjectSteps[0].StepLabel != "Oven" || project.NextText != "the lights" || project.ReportedAt == nil {
		t.Fatalf("said by the lead of the project it leads: %+v %v", project, err)
	}
	project, err = report(CodingProjectReport{ProjectSaid: "KIT", NextText: pointerTo("")})
	if err != nil || project.NextText != "" || project.HeadlineText != "The oven is in." || len(project.ProjectSteps) != 2 || *project.ProgressFraction != 0.4 {
		t.Fatalf("what is left out stays: %+v %v", project, err)
	}
	for name, refused := range map[string]CodingProjectReport{
		"nothing":        {ProjectSaid: "KIT"},
		"no project":     {HeadlineText: pointerTo("x")},
		"another's":      {PaneID: "Oven", HeadlineText: pointerTo("x")},
		"not a fraction": {ProjectSaid: "KIT", ProgressFraction: pointerTo(math.NaN())},
		"percent":        {ProjectSaid: "KIT", ProgressFraction: pointerTo(40.0)},
		"long sentence":  {ProjectSaid: "KIT", HeadlineText: pointerTo(strings.Repeat("oven ", 40))},
		"unknown state":  {ProjectSaid: "KIT", ProjectSteps: &[]models.CodingProjectStep{{StepLabel: "Oven", StepState: "nearly"}}},
		"unnamed step":   {ProjectSaid: "KIT", ProjectSteps: &[]models.CodingProjectStep{{StepState: models.CodingStepDone}}},
		"many steps":     {ProjectSaid: "KIT", ProjectSteps: pointerTo(slices.Repeat([]models.CodingProjectStep{{StepLabel: "Oven", StepState: models.CodingStepDone}}, 9))},
	} {
		if _, err := report(refused); !errors.Is(err, ErrTeamRefused) {
			t.Errorf("%s is refused: %v", name, err)
		}
	}
	// What a lead says of its own work is said of the project too.
	if _, err := fixture.worker.ReportCodingProgress(t.Context(), fixture.agent.ID, "", "Planner", "", pointerTo(0.6), "sink next"); err != nil {
		t.Fatal(err)
	}
	if _, one := fixture.overview(t); one.ProgressFraction == nil || *one.ProgressFraction != 0.6 {
		t.Fatalf("how far the project is: %+v", one)
	}
}

func TestAProjectSaysWhatIsNewSinceThePersonLooked(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	if _, one := fixture.overview(t); one.ProgressFraction != nil || one.ProgressChange != nil {
		t.Fatalf("nothing was said of it: %+v", one)
	}
	now := time.Now()
	for _, each := range []struct {
		fraction float64
		at       time.Time
	}{{0.2, now.Add(-3 * time.Hour)}, {0.5, now.Add(-time.Hour)}} {
		if _, err := fixture.worker.ReportCodingProject(t.Context(), fixture.agent.ID, &CodingProjectReport{ProjectSaid: "KIT", ProgressFraction: &each.fraction}); err != nil {
			t.Fatal(err)
		}
		fixture.look(each.at)
		// Not noted again a moment later.
		fixture.look(each.at.Add(time.Minute))
	}
	if _, err := fixture.worker.ReportCodingProject(t.Context(), fixture.agent.ID, &CodingProjectReport{ProjectSaid: "KIT", ProgressFraction: pointerTo(0.6)}); err != nil {
		t.Fatal(err)
	}
	change := func() float64 {
		t.Helper()
		_, one := fixture.overview(t)
		if one.ProgressChange == nil || one.ChangeSinceAt == nil {
			t.Fatalf("no change: %+v", one)
		}
		return math.Round(*one.ProgressChange * 100)
	}
	if got := change(); got != 40 {
		t.Fatalf("since the first look back: %v", got)
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		if _, err := tx.UpdateCodingProject(fixture.agent.ID, fixture.project.ID, func(project *models.CodingProject) error {
			project.LastLookedAt = pointerTo(now.Add(-30 * time.Minute))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
	if got := change(); got != 10 {
		t.Fatalf("since the person looked: %v", got)
	}
	page, err := fixture.worker.CodingProjectPage(t.Context(), fixture.agent.ID, "KIT", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, count := range page.Activity.WorkingSessionCounts {
		if count != nil {
			seen++
			if *count != 1 {
				t.Errorf("one was at work: %v", *count)
			}
		}
	}
	if len(page.Activity.WorkingSessionCounts) != 49 || seen != 2 {
		t.Fatalf("two half hours of the day were seen: %+v", page.Activity)
	}
}

func TestProjectActivityWithoutALeadOrWatch(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.change(t, &CodingProjectChange{LeadPaneID: pointerTo("")})
	fixture.look(time.Now().Add(-time.Minute))
	page, err := fixture.worker.CodingProjectPage(t.Context(), fixture.agent.ID, "KIT", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(page.Activity.WorkingSessionCounts, func(count *float64) bool { return count != nil && *count == 1 }) {
		t.Fatal("the session working in the repository is missing from the graph")
	}
}

func TestProjectActivityIncludesMergesBeforeTheLastVisit(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	now := time.Now().Truncate(time.Second)
	earlier, later := now.Add(-2*time.Hour), now.Add(-time.Minute)
	fixture.world.change(func() {
		fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository,
			MergedChanges: []*computer.RepositoryChange{
				{ChangeURL: kitchenRepository + "/pull/1", MergedAt: &earlier},
				{ChangeURL: kitchenRepository + "/pull/2", MergedAt: &later},
			}}
	})
	page, err := fixture.worker.CodingProjectPage(t.Context(), fixture.agent.ID, "KIT", pointerTo(now.Add(-time.Hour)), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.WorkItems) != 1 || !page.WorkItems[0].MergedAt.Equal(later) {
		t.Fatalf("only the later merge belongs in the list: %+v", page.WorkItems)
	}
	if !slices.EqualFunc(page.Activity.MergedAts, []time.Time{earlier, later}, time.Time.Equal) {
		t.Fatalf("both merges belong on the graph: %v", page.Activity.MergedAts)
	}
	if items := page.Activity.MergedItems; len(items) != 2 || !items[0].MergedAt.Equal(later) || items[1].ItemURL != kitchenRepository+"/pull/1" {
		t.Fatalf("both changes belong on the graph, newest first: %+v", items)
	}
}

func TestProjectActivitySpansTheDayInClockHalfHours(t *testing.T) {
	t.Parallel()
	hour := time.Date(2025, time.June, 8, 12, 0, 0, 0, time.UTC)
	now := hour.Add(7 * time.Minute)
	since := now.Add(-24 * time.Hour)
	samples := []*models.CodingProjectSample{
		{SampledAt: since.Add(-time.Second), WorkingSessionCount: 9},
		{SampledAt: since.Add(time.Minute), WorkingSessionCount: 1},
		{SampledAt: hour, WorkingSessionCount: 4},
		{SampledAt: now, WorkingSessionCount: 8},
	}
	items := []*TeamWorkItem{{}, {MergedAt: &since}, {MergedAt: pointerTo(now.Add(time.Second))}}
	empty := activityOf(nil, items, now)
	if !empty.ActivityStartsAt.Equal(hour.Add(-24*time.Hour)) || empty.ActivityStepMinutes != 30 || len(empty.MergedAts) != 0 || len(empty.MergedItems) != 0 {
		t.Fatalf("empty day: %+v", empty)
	}
	for range 99 {
		items = append(items, &TeamWorkItem{MergedAt: &hour})
	}
	items = append(items, &TeamWorkItem{MergedAt: &now, ItemTitle: "Move the gate", ItemLabel: "#12", ItemURL: "https://example.org/pull/12"})
	activity := activityOf(samples, items, now)
	counts := activity.WorkingSessionCounts
	if len(counts) != 49 || counts[0] == nil || *counts[0] != 1 || counts[47] != nil || counts[48] == nil || *counts[48] != 6 {
		t.Fatalf("first and current half hours, with a gap: %v", counts)
	}
	if len(activity.MergedAts) != 100 || len(activity.MergedItems) != 100 || !activity.MergedAts[98].Equal(hour) || !activity.MergedAts[99].Equal(now) {
		t.Fatalf("coincident merges: %+v", activity)
	}
	if got := activity.MergedItems[0]; !got.MergedAt.Equal(now) || got.ItemLabel != "#12" || got.ItemTitle != "Move the gate" || got.ItemURL != "https://example.org/pull/12" {
		t.Fatalf("latest change: %+v", got)
	}
}

func TestAProjectIsPausedWhileItsPlanIsUsedUp(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	resetsAt := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	fixture.world.change(func() {
		fixture.world.accounts[0].UsageWindows = []*computer.CodingUsageWindow{{WindowMinutes: 300, UsedPercent: 100, ResetsAt: &resetsAt}, {WindowMinutes: 10080, UsedPercent: 40}}
	})
	team, one := fixture.overview(t)
	if one.IsPaused || !team.Accounts[0].IsUsedUp || !team.Accounts[0].UsedUpUntil.Equal(resetsAt) {
		t.Fatalf("a session is still at work: %+v %+v", one, team.Accounts[0])
	}
	fixture.world.change(func() { fixture.world.session("p2").HerdrSessionState = computer.HerdrSessionStateIdle })
	if _, one := fixture.overview(t); !one.IsPaused || one.PausedUntil == nil || !one.PausedUntil.Equal(resetsAt) {
		t.Fatalf("paused until the plan begins again: %+v", one)
	}
	fixture.world.change(func() { fixture.world.accounts[0].UsageWindows[0].UsedPercent = 80 })
	if _, one := fixture.overview(t); one.IsPaused {
		t.Fatalf("quiet, and not for the plan: %+v", one)
	}
}

func TestAProjectsChangesAreCountedBehindThePage(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	now := time.Now()
	fixture.world.change(func() {
		fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository,
			OpenChanges:   []*computer.RepositoryChange{{ChangeURL: kitchenRepository + "/pull/7", ChangeChecksState: computer.ChangeChecksFailed}, {ChangeURL: kitchenRepository + "/pull/8"}},
			MergedChanges: []*computer.RepositoryChange{{ChangeURL: kitchenRepository + "/pull/5", MergedAt: &now}, {ChangeURL: kitchenRepository + "/pull/4", MergedAt: pointerTo(now.Add(-48 * time.Hour))}}}
	})
	if _, one := fixture.overview(t); one.ChangeCounts != nil {
		t.Fatalf("the page does not wait for them: %+v", one.ChangeCounts)
	}
	if _, one := fixture.overview(t); one.ChangeCounts == nil || *one.ChangeCounts != (TeamChangeCounts{MergedTodayCount: 1, OpenCount: 2, FailingCount: 1}) {
		t.Fatalf("and has them the next time: %+v", one.ChangeCounts)
	}
}

func TestAComputersLoadIsKeptForAnHour(t *testing.T) {
	t.Parallel()
	worker := &Team{}
	begin := time.Date(2026, time.March, 2, 9, 0, 0, 0, time.UTC)
	for minute := range 90 {
		worker.noteComputerLoad("laptop", &computer.ComputerHealth{CPUUsedPercent: pointerTo(float64(10 + 20*(minute%2)))}, begin.Add(time.Duration(minute)*time.Minute))
	}
	worker.noteComputerLoad("laptop", &computer.ComputerHealth{}, begin.Add(2*time.Hour))
	samples := worker.computerSamplesOf("laptop")
	if len(samples) < 30 || len(samples) > 31 || samples[0].SampledAt.Before(begin.Add(29*time.Minute)) {
		t.Fatalf("an hour of it: %d from %s", len(samples), samples[0].SampledAt)
	}
	for _, sample := range samples {
		if sample.CPUUsedPercent != 20 {
			t.Fatalf("the average of each two minutes: %+v", sample)
		}
	}
	if samples := worker.computerSamplesOf("desk"); samples == nil || len(samples) != 0 {
		t.Fatalf("never seen: %v", samples)
	}
}

func TestTheStatusCardShowsWhatTheLeadReported(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	fixture.world.acceptFeed = true
	fixture.change(t, &CodingProjectChange{StatusUpdateMinutes: pointerTo(15)})
	asked, err := fixture.worker.AskCodingQuestion(t.Context(), fixture.agent.ID, &CodingQuestionAsk{ProjectSaid: "KIT", PaneID: "Planner", QuestionText: "Which tap?", IsUrgent: true, AnswerOptions: []string{"Brass", "Steel"}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	fixture.look(now)
	if typed := fixture.world.said(); len(typed) != 1 || !strings.Contains(typed[0], "teanode team report") || !strings.Contains(typed[0], "--project KIT") {
		t.Fatalf("the lead is asked to report: %q", typed)
	}
	steps := []models.CodingProjectStep{{StepLabel: "Oven", StepState: models.CodingStepDone}, {StepLabel: "Sink", StepState: models.CodingStepWaitingForPerson}}
	if _, err := fixture.worker.ReportCodingProject(t.Context(), fixture.agent.ID, &CodingProjectReport{ProjectSaid: "KIT", ProgressFraction: pointerTo(0.6), HeadlineText: pointerTo("The oven is in."), ProjectSteps: &steps, NextText: pointerTo("the lights, about 2 h")}); err != nil {
		t.Fatal(err)
	}
	fixture.look(now.Add(time.Minute))
	items := fixture.cards(t)
	if len(items) != 1 || items[0].FeedCardLayout != models.FeedLayoutProject || !strings.HasPrefix(items[0].Body, "The oven is in.") || !strings.Contains(items[0].Body, "Next: the lights, about 2 h") {
		t.Fatalf("one card, readable without its layout: %+v", items)
	}
	content := func() *ProjectLayout {
		t.Helper()
		var layout ProjectLayout
		dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
			encoded, err := CurrentProjectLayout(tx, items[0])
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(encoded), &layout); err != nil {
				t.Fatal(err)
			}
		})
		return &layout
	}
	layout := content()
	if *layout.ProgressFraction != 0.6 || layout.HeadlineText != "The oven is in." || len(layout.ProjectSteps) != 2 || layout.Question == nil || layout.Question.QuestionLabel != "KIT-1" || len(layout.Question.AnswerOptions) != 2 {
		t.Fatalf("drawn from %+v", layout)
	}
	if _, err := fixture.worker.PostponeCodingQuestion(t.Context(), fixture.agent.ID, asked.Question.QuestionLabel); err != nil {
		t.Fatal(err)
	}
	if layout := content(); layout.Question != nil || layout.HeadlineText == "" {
		t.Fatal("a postponed question should be off the card")
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		if _, err := tx.UpdateCodingQuestion(fixture.agent.ID, asked.Question.Question.ID, func(question *models.CodingQuestion) error {
			question.PostponedAt = pointerTo(time.Now().Add(-codingQuestionPutOff))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
	if layout := content(); layout.Question == nil || layout.Question.IsUrgent {
		t.Fatal("the question should return without urgency")
	}
	if _, err := fixture.worker.AnswerCodingQuestion(t.Context(), fixture.agent.ID, asked.Question.QuestionLabel, "Brass", "a test"); err != nil {
		t.Fatal(err)
	}
	if layout := content(); layout.Question != nil || layout.HeadlineText == "" {
		t.Fatalf("an answered question is off the card: %+v", layout)
	}

}

func TestARowShowsHowAMessageBegins(t *testing.T) {
	t.Parallel()
	long := strings.TrimSpace(strings.Repeat("The oven is in and warm. ", 6))
	for said, want := range map[string]string{
		long + "\n\n| Part | State |\n|---|---|\n| Oven | done |":                                                      long,
		"The oven is in:\n- warm\n- clean":                                                                             "The oven is in:",
		"## Today\n\nThe **oven** is in,\nsee [#12](https://github.com/example/kitchen/pull/12).\n\nThe sink is next.": "The **oven** is in, see [#12](https://github.com/example/kitchen/pull/12). The sink is next.",
		"| Part | State |\n|---|---|\n| Oven | done |":                                                                 "Part · State Oven · done",
		"": "",
	} {
		if got := messageOpeningOf(said); got != want {
			t.Errorf("%q begins with %q instead of %q", said, got, want)
		}
	}
	if got := messageOpeningOf(strings.Repeat("The [oven](https://github.com/example/kitchen/pull/12) is in. ", 20)); utf8.RuneCountInString(got) > openingCharacters+1 || strings.Contains(got, "](") {
		t.Errorf("a long one is cut in plain words: %q", got)
	}
}
