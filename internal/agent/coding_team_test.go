package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ziyan/teanode/internal/codingteam"
	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func TestCommandPromptRecordsTheReturnedAnswer(t *testing.T) {
	t.Parallel()
	fixture := newAlertFixtureWith(t, "", "UTC")
	worker, agentId := fixture.worker, fixture.agent.ID
	team := worker.Team()
	session := &computer.HerdrSession{PaneID: "p1", PaneName: "Planner", CodingAgentKind: computer.CodingAgentKindClaude, CodingSessionID: "session-one", HerdrSessionState: computer.HerdrSessionStateAsking, WorkingDirectory: "/workspace/project",
		Question: &computer.HerdrQuestion{QuestionFingerprint: "f", HerdrQuestionKind: computer.HerdrQuestionKindToolApproval, QuestionText: "Bash command\ngo test ./...\nDo you want to proceed?",
			Options: []computer.HerdrQuestionOption{{OptionNumber: 1, OptionLabel: "Yes", HerdrOptionKind: computer.HerdrOptionKindChoice}, {OptionNumber: 2, OptionLabel: "No", HerdrOptionKind: computer.HerdrOptionKindChoice}}}}
	listed, _ := json.Marshal([]*computer.HerdrSession{session})
	answers := func(action string, _ json.RawMessage) (bool, string) {
		switch action {
		case "herdr_list":
			return true, string(listed)
		case "herdr_answer":
			if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) error {
				projects, err := tx.ListCodingProjects(agentId)
				if err != nil {
					return err
				}
				if len(projects) != 1 || projects[0].CommandPromptPolicy != models.CodingCommandPromptAlwaysYes {
					t.Error("the person must enable automatic answers first")
					return nil
				}
				_, count, err := tx.ListCodingPrompts(agentId, projects[0].ID, 1, 0)
				if count != 0 {
					t.Error("the computer has not returned its answer yet")
				}
				return err
			}); err != nil {
				t.Error(err)
			}
			answer, _ := json.Marshal(&computer.HerdrAnswerResult{HerdrSession: session, IsAnswerAccepted: true, AnsweredWith: "Yes, once"})
			return true, string(answer)
		}
		return false, "unknown action"
	}
	worker.AttachComputer(agentId, &fakeComputer{agent: worker, agentId: agentId, answers: answers}, ComputerIdentity{Name: "laptop", Features: []string{computer.FeatureHerdr}})
	name, computerName, policy := "Kitchen", "laptop", string(models.CodingCommandPromptAlwaysYes)
	change := &codingteam.CodingProjectChange{ProjectName: &name, LeadComputerName: &computerName, LeadPaneID: &session.PaneID, CommandPromptPolicy: &policy}
	if _, err := team.SaveCodingProject(t.Context(), agentId, "", change, false); !errors.Is(err, codingteam.ErrTeamRefused) {
		t.Fatalf("without a personal tap: %v", err)
	}
	project, err := team.SaveCodingProject(t.Context(), agentId, "", change, true)
	if err != nil {
		t.Fatal(err)
	}
	worker.waitGroup.Wait()
	prompts, count, err := team.CodingPrompts(t.Context(), agentId, project.ID, 10, 0)
	if err != nil || count != 1 || len(prompts) != 1 || prompts[0].AnsweredWith != "Yes, once" {
		t.Fatalf("recorded prompts: %+v, %v", prompts, err)
	}
}

func TestOnlyCodingProjectsCanPostProjectCards(t *testing.T) {
	t.Parallel()
	fixture := newAlertFixtureWith(t, "", "UTC")
	fixture.useFeed(t)
	item := &models.AgentFeedItem{FeedCardLayout: models.FeedLayoutProject, FeedSourceKind: models.FeedSourceCodingProject, FeedSourceID: "project", FeedItemKind: models.FeedItemUpdate, LayoutContent: "{}", Title: "Kitchen", Body: "Work started"}
	if err := (teamBridge{worker: fixture.worker}).Post(t.Context(), fixture.agent.ID, item); err != nil {
		t.Fatal(err)
	}
	forged := &models.AgentFeedItem{FeedCardLayout: models.FeedLayoutProject, FeedSourceKind: models.FeedSourceAgent, LayoutContent: item.LayoutContent}
	if err := normalizeFeedLayout(forged); err == nil {
		t.Fatal("a status card made by somebody else is refused")
	}
}

// Hold a transaction open after cancellation so Stop has to wait for the tick.
type heldTeamDatabase struct {
	db.Database
	release chan struct{}
}

func (self *heldTeamDatabase) TransactionContext(ctx context.Context, _ func(db.Transaction) error) error {
	<-ctx.Done()
	<-self.release
	return ctx.Err()
}

func TestStopWaitsForTheCodingTeamTick(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		database := &heldTeamDatabase{release: make(chan struct{})}
		worker := New(&Settings{Database: database})
		worker.Team().Tick(worker.ctx, time.Now())
		synctest.Wait()
		stopped := make(chan struct{})
		go func() {
			worker.Stop()
			close(stopped)
		}()
		synctest.Wait()
		if worker.ctx.Err() == nil {
			t.Error("Stop must cancel the tick before waiting")
		}
		select {
		case <-stopped:
			t.Error("Stop returned before the tick finished")
		default:
		}
		close(database.release)
		<-stopped
	})
}
