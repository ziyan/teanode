package db_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func newCodingAgent(t *testing.T, tx db.Transaction, username string) *models.Agent {
	t.Helper()
	owner, err := tx.CreateUser(&models.User{Username: username})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	return agent
}

func TestCodingQuestionsAreNumberedInTheirProjectAndComeInTheirTurn(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent, other := newCodingAgent(t, tx, "alice"), newCodingAgent(t, tx, "bob")
		project := func(name, key string) *models.CodingProject {
			created, err := tx.CreateCodingProject(&models.CodingProject{AgentID: agent.ID, ProjectName: name, ProjectKey: key, QuestionAsker: models.CodingQuestionAskerSession,
				CommandPromptPolicy: models.CodingCommandPromptAsk, SessionMatches: []string{"github.com/example/" + name}, QuestionsShownMost: 3})
			if err != nil {
				t.Fatal(err)
			}
			return created
		}
		kitchen, garden := project("kitchen", "KIT"), project("garden", "GAR")
		if _, err := tx.CreateCodingProject(&models.CodingProject{AgentID: agent.ID, ProjectName: "x", ProjectKey: "X", QuestionAsker: "everyone", CommandPromptPolicy: models.CodingCommandPromptAsk}); !errors.Is(err, db.ErrInvalidArguments) {
			t.Fatalf("who asks is one of three: %v", err)
		}
		ask := func(project *models.CodingProject, text string, isUrgent bool) *models.CodingQuestion {
			question, err := tx.CreateCodingQuestion(&models.CodingQuestion{AgentID: agent.ID, ProjectID: project.ID, QuestionText: text, IsUrgent: isUrgent, AnswerOptions: []string{"a", "b"}})
			if err != nil {
				t.Fatal(err)
			}
			return question
		}
		first, second, elsewhere, urgent := ask(kitchen, "first", false), ask(kitchen, "second", false), ask(garden, "elsewhere", false), ask(kitchen, "urgent", true)
		if first.QuestionNumber != 1 || second.QuestionNumber != 2 || elsewhere.QuestionNumber != 1 || urgent.QuestionNumber != 3 || len(first.AnswerOptions) != 2 {
			t.Fatalf("each project counts its own: %+v %+v %+v %+v", first, second, elsewhere, urgent)
		}
		now := time.Now()
		if _, err := tx.UpdateCodingQuestion(agent.ID, first.ID, func(question *models.CodingQuestion) error { question.PostponedAt = &now; return nil }); err != nil {
			t.Fatal(err)
		}
		waiting, err := tx.ListCodingQuestions(agent.ID, kitchen.ID, models.CodingQuestionWaiting, 0)
		if err != nil || len(waiting) != 3 || waiting[0].ID != urgent.ID || waiting[1].ID != second.ID || waiting[2].ID != first.ID {
			t.Fatalf("urgent first, put off last: %+v %v", waiting, err)
		}
		if _, err := tx.UpdateCodingQuestion(other.ID, first.ID, func(*models.CodingQuestion) error { return nil }); !errors.Is(err, db.ErrNotFound) {
			t.Fatalf("another person's question cannot be answered: %v", err)
		}
		if _, err := tx.UpdateCodingQuestion(agent.ID, second.ID, func(question *models.CodingQuestion) error {
			question.QuestionStatus, question.AnswerText, question.AnsweredAt = models.CodingQuestionAnswered, "b", &now
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if undelivered, err := tx.ListUndeliveredCodingQuestions(now.Add(-time.Hour)); err != nil || len(undelivered) != 1 || undelivered[0].ID != second.ID {
			t.Fatalf("the answer waits to be typed: %+v %v", undelivered, err)
		}
		if err := tx.DeleteCodingProject(agent.ID, kitchen.ID); err != nil {
			t.Fatal(err)
		}
		if left, err := tx.ListCodingQuestions(agent.ID, "", models.CodingQuestionWaiting, 0); err != nil || len(left) != 1 || left[0].ID != elsewhere.ID {
			t.Fatalf("a project takes its questions with it: %+v %v", left, err)
		}
	})
}

func TestCodingAssignmentsPromptsAndWatchesAreKept(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent := newCodingAgent(t, tx, "alice")
		project, err := tx.CreateCodingProject(&models.CodingProject{AgentID: agent.ID, ProjectName: "Kitchen", ProjectKey: "KIT", QuestionAsker: models.CodingQuestionAskerLead,
			CommandPromptPolicy: models.CodingCommandPromptAsk, FactRows: []models.FeedFactRow{{FactLabel: "Doors", FactValue: "2"}}})
		if err != nil || len(project.FactRows) != 1 {
			t.Fatalf("a project with a figure: %+v %v", project, err)
		}
		if tended, err := tx.ListCodingProjectsToTend(); err != nil || len(tended) != 0 {
			t.Fatalf("nothing on a clock: %+v %v", tended, err)
		}
		if _, err := tx.UpdateCodingProject(agent.ID, project.ID, func(project *models.CodingProject) error { project.StatusUpdateMinutes = 60; return nil }); err != nil {
			t.Fatal(err)
		}
		if tended, err := tx.ListCodingProjectsToTend(); err != nil || len(tended) != 1 || tended[0].HasWaitingMessages || tended[0].HasWaitingStatusRequest {
			t.Fatalf("one to ask every hour: %+v %v", tended, err)
		}
		request := &models.CodingLeadMessage{ProjectID: project.ID, SenderName: "TeaNode", MessageText: "Report", IsStatusRequest: true, CreatedAt: time.Now()}
		if err := tx.CreateLeadMessage(agent.ID, request); err != nil {
			t.Fatal(err)
		}
		if tended, err := tx.ListCodingProjectsToTend(); err != nil || len(tended) != 1 || !tended[0].HasWaitingMessages || !tended[0].HasWaitingStatusRequest {
			t.Fatalf("request already pending: %+v %v", tended, err)
		}

		assignment, err := tx.CreateCodingAssignment(&models.CodingAssignment{AgentID: agent.ID, ComputerName: "laptop", PaneID: "p1", GoalText: "Done.", AssignmentStatus: models.CodingAssignmentWaitingForIdle})
		if err != nil {
			t.Fatal(err)
		}
		if open, err := tx.ListOpenCodingAssignments(); err != nil || len(open) != 1 || open[0].ID != assignment.ID {
			t.Fatalf("on its way: %+v %v", open, err)
		}
		if _, err := tx.UpdateCodingAssignment(agent.ID, assignment.ID, func(assignment *models.CodingAssignment) error {
			assignment.AssignmentStatus = models.CodingAssignmentSent
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if open, err := tx.ListOpenCodingAssignments(); err != nil || len(open) != 0 {
			t.Fatalf("no more: %+v %v", open, err)
		}
		if recent, err := tx.ListCodingAssignments(agent.ID, time.Now().Add(-time.Hour)); err != nil || len(recent) != 1 {
			t.Fatalf("still listed for a while: %+v %v", recent, err)
		}

		for range 3 {
			if _, err := tx.CreateCodingPrompt(&models.CodingPrompt{AgentID: agent.ID, ProjectID: project.ID, ComputerName: "laptop", PaneID: "p1", PromptText: "make"}); err != nil {
				t.Fatal(err)
			}
		}
		if prompts, count, err := tx.ListCodingPrompts(agent.ID, project.ID, 2, 2); err != nil || count != 3 || len(prompts) != 1 {
			t.Fatalf("the second page of three: %d of %d %v", len(prompts), count, err)
		}

		if _, err := tx.CreateCodingWatch(&models.CodingWatch{AgentID: agent.ID, WatchKind: "weather"}); !errors.Is(err, db.ErrInvalidArguments) {
			t.Fatalf("not anything can be watched: %v", err)
		}
		watch, err := tx.CreateCodingWatch(&models.CodingWatch{AgentID: agent.ID, WatcherComputerName: "laptop", WatcherPaneID: "p1", WatchKind: models.CodingWatchProject, ProjectID: project.ID})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.UpdateCodingWatch(agent.ID, watch.ID, func(watch *models.CodingWatch) error { watch.SeenStates["laptop/p2"] = "idle"; return nil }); err != nil {
			t.Fatal(err)
		}
		if watches, err := tx.ListCodingWatches(""); err != nil || len(watches) != 1 || watches[0].SeenStates["laptop/p2"] != "idle" || watches[0].ProjectID != project.ID {
			t.Fatalf("how things stood is kept: %+v %v", watches, err)
		}
		if err := tx.DeleteCodingWatch(agent.ID, watch.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.UpdateCodingWatch(agent.ID, watch.ID, func(*models.CodingWatch) error { return nil }); !errors.Is(err, db.ErrNotFound) {
			t.Fatalf("gone: %v", err)
		}
	})
}

func TestTheLastProgressOfASessionIsKept(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent := newCodingAgent(t, tx, "alice")
		for _, each := range []models.CodingProgress{
			{PaneID: "p1", CodingSessionID: "one", ProgressFraction: 0.2},
			{PaneID: "p1", CodingSessionID: "one", ProgressFraction: 0.4, ProgressText: "Sanding"},
			{PaneID: "p2", CodingSessionID: "two", ProgressFraction: 1},
			// The first conversation went on in another pane.
			{PaneID: "p3", CodingSessionID: "one", ProgressFraction: 0.5},
		} {
			each.AgentID, each.ComputerName = agent.ID, "laptop"
			if _, err := tx.SetCodingProgress(&each); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := tx.SetCodingProgress(&models.CodingProgress{AgentID: agent.ID, ComputerName: "laptop", PaneID: "p4", ProgressFraction: 1.5}); !errors.Is(err, db.ErrInvalidArguments) {
			t.Fatalf("more than all: %v", err)
		}
		kept, err := tx.ListCodingProgress(agent.ID)
		if err != nil || len(kept) != 2 || kept[0].PaneID != "p3" || kept[1].PaneID != "p2" {
			t.Fatalf("one for each conversation: %+v %v", kept, err)
		}
		if err := tx.DeleteCodingProgress(agent.ID, "laptop", "p2"); err != nil {
			t.Fatal(err)
		}
		if kept, err := tx.ListCodingProgress(agent.ID); err != nil || len(kept) != 1 {
			t.Fatalf("forgotten: %+v %v", kept, err)
		}
	})
}

func TestHowAProjectStoodIsLookedBackAt(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent := newCodingAgent(t, tx, "alice")
		project, err := tx.CreateCodingProject(&models.CodingProject{AgentID: agent.ID, ProjectName: "Garden", ProjectKey: "GAR", QuestionAsker: models.CodingQuestionAskerLead,
			CommandPromptPolicy: models.CodingCommandPromptAsk, HeadlineText: "The beds are dug.", ProjectSteps: []models.CodingProjectStep{{StepLabel: "Beds", StepState: models.CodingStepDone}}})
		if err != nil || project.HeadlineText != "The beds are dug." || len(project.ProjectSteps) != 1 || project.ProjectSteps[0].StepState != models.CodingStepDone || project.ProgressFraction != nil {
			t.Fatalf("what the lead reports is kept: %+v %v", project, err)
		}
		now := time.Now()
		if sample, err := tx.GetCodingProjectSampleAt(project.ID, now); err != nil || sample != nil {
			t.Fatalf("nothing noted yet: %+v %v", sample, err)
		}
		for _, each := range []struct {
			before   time.Duration
			fraction float64
		}{{9 * 24 * time.Hour, 0.1}, {3 * time.Hour, 0.3}, {time.Hour, 0.5}} {
			if err := tx.CreateCodingProjectSample(&models.CodingProjectSample{ProjectID: project.ID, SampledAt: now.Add(-each.before), WorkingSessionCount: 2, ProgressFraction: &each.fraction}); err != nil {
				t.Fatal(err)
			}
		}
		for before, fraction := range map[time.Duration]float64{0: 0.5, 2 * time.Hour: 0.3, 5 * time.Hour: 0.3} {
			sample, err := tx.GetCodingProjectSampleAt(project.ID, now.Add(-before))
			if err != nil || sample == nil || sample.ProgressFraction == nil || *sample.ProgressFraction != fraction {
				t.Fatalf("%s ago it was at %v: %+v %v", before, fraction, sample, err)
			}
		}
		if samples, err := tx.ListCodingProjectSamples(project.ID, now.Add(-30*24*time.Hour)); err != nil || len(samples) != 2 || !samples[0].SampledAt.Before(samples[1].SampledAt) {
			t.Fatalf("the oldest first, and none from last week: %+v %v", samples, err)
		}
	})
}

func TestAProjectsPictureIsKeptWhileItIsShown(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent := newCodingAgent(t, tx, "alice")
		project, err := tx.CreateCodingProject(&models.CodingProject{AgentID: agent.ID, ProjectName: "Garden", ProjectKey: "GAR", QuestionAsker: models.CodingQuestionAskerLead, CommandPromptPolicy: models.CodingCommandPromptAsk})
		if err != nil {
			t.Fatal(err)
		}
		picture, err := tx.CreateAgentAttachment(&models.AgentAttachment{AgentID: agent.ID, MessageID: models.AttachmentMessageUploadCodingProject, Name: "beds.png", ContentType: "image/png"})
		if err != nil {
			t.Fatal(err)
		}
		if isFinished, err := tx.FinishAgentAttachmentUpload(picture.ID, "image/png", 12); err != nil || !isFinished {
			t.Fatalf("the bytes arrived: %t %v", isFinished, err)
		}
		if kept, err := tx.GetAgentAttachment(picture.ID); err != nil || kept.MessageID != models.AttachmentMessageCodingProject {
			t.Fatalf("it is the picture of a project: %+v %v", kept, err)
		}
		for _, shownId := range []string{picture.ID, ""} {
			if _, err := tx.UpdateCodingProject(agent.ID, project.ID, func(project *models.CodingProject) error { project.PictureAttachmentID = shownId; return nil }); err != nil {
				t.Fatal(err)
			}
			orphans, err := tx.ListOrphanAgentAttachments(time.Now().Add(time.Hour))
			if err != nil || (len(orphans) == 0) != (shownId != "") {
				t.Fatalf("cleaned up only once it is not shown (%q): %+v %v", shownId, orphans, err)
			}
		}
	})
}
