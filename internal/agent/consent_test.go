package agent_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

// consentFixture is an agent with a model behind it, for a person who has not
// agreed to the AI provider: every request the model receives is counted, so
// a test can say that nothing reached it.
type consentFixture struct {
	database      db.Database
	configuration *config.Configuration
	worker        *agent.Agent
	modelRequest  *[]map[string]any
	owner         *models.User
	found         *models.Agent
	conversation  *models.AgentConversation
}

func newConsentFixture(t *testing.T) *consentFixture {
	t.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	model, requests := fakeModel(t, []string{answerRound})
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Features.Dreaming = new(bool)
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: model.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatalf("llm.Open: %s", err)
	}
	store, err := storage.Open(&storage.Settings{Directory: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.Open: %s", err)
	}
	worker := agent.New(&agent.Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	fixture := &consentFixture{configuration: configuration, database: database, worker: worker, modelRequest: requests}
	t.Cleanup(func() { worker.Stop(); model.Close(); closeDatabase() })
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if fixture.owner, err = tx.CreateUser(&models.User{Username: dbtest.UnconsentedUsernamePrefix + "robin", Name: "Robin Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if fixture.found, err = tx.CreateAgent(&models.Agent{UserID: fixture.owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if fixture.conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: fixture.found.ID, Kind: models.AgentConversationMain, LastAt: time.Now()}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
	})
	return fixture
}

// agree records the person's agreement as the API does, and reads the
// account again, which is what every caller of Ask holds.
func (self *consentFixture) agree(t *testing.T) {
	t.Helper()
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		updated, err := tx.UpdateUser(self.owner.ID, func(user *models.User) error {
			now := time.Now()
			user.AIConsentAt = &now
			user.AIConsentProviders = self.configuration.Agent.ConsentProviderKeys()
			return nil
		})
		if err != nil {
			t.Fatalf("UpdateUser: %s", err)
		}
		self.owner = updated
	})
}

func (self *consentFixture) ask(message string) (*agent.AskRun, error) {
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}})}
	return self.worker.Ask(&agent.AskSettings{Agent: self.found, Owner: self.owner, Operations: operations, Conversation: self.conversation, Message: message, Surface: "cli"})
}

// A person who has not agreed has their turn refused with an error the
// clients recognize, before any model is asked; once they agree the same
// turn goes to the model.
func TestATurnIsRefusedUntilThePersonAgreesToTheAIProvider(t *testing.T) {
	fixture := newConsentFixture(t)

	if _, err := fixture.ask("what is on my calendar"); !errors.Is(err, agent.ErrAIConsentRequired) {
		t.Fatalf("a turn without agreement answered %v", err)
	} else if !strings.HasPrefix(err.Error(), models.AIConsentRequiredToken) {
		t.Errorf("the refusal %q does not begin with the token the clients look for", err)
	}
	if len(*fixture.modelRequest) != 0 {
		t.Fatalf("the model received %d requests without the person's agreement", len(*fixture.modelRequest))
	}

	fixture.agree(t)
	run, err := fixture.ask("what is on my calendar")
	if err != nil {
		t.Fatalf("a turn with agreement answered %v", err)
	}
	collect(run)
	if len(*fixture.modelRequest) == 0 {
		t.Fatal("the turn of a person who agreed never reached the model")
	}
}

// Background work of a person who has not agreed waits in the queue without a
// failure, and without calling anything; it runs once they agree. A job that
// sends a reply the person already approved calls no model and is not held.
func TestBackgroundJobsWaitForTheAgreementAndRunOnceItIsGiven(t *testing.T) {
	fixture := newConsentFixture(t)
	var handled, sent atomic.Int32
	fixture.worker.Register(models.AgentJobTriage, func(ctx context.Context, run *agent.Run) error {
		handled.Add(1)
		// What the real handlers do: ask the model through the registry.
		turn, err := fixture.worker.Ask(&agent.AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &fakeOperations{permissions: models.NewEffectivePermissions(nil)}, Conversation: fixture.conversation, Message: "sort this", Surface: "research", Headless: true})
		if err != nil {
			return err
		}
		collect(turn)
		return nil
	})
	fixture.worker.Register(models.AgentJobSend, func(ctx context.Context, run *agent.Run) error {
		sent.Add(1)
		return nil
	})
	var triageId, sendId string
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		triage, err := tx.EnqueueAgentJob(&models.AgentJob{AgentID: fixture.found.ID, Kind: models.AgentJobTriage})
		if err != nil {
			t.Fatal(err)
		}
		triageId = triage.ID
		send, err := tx.EnqueueAgentJob(&models.AgentJob{AgentID: fixture.found.ID, Kind: models.AgentJobSend})
		if err != nil {
			t.Fatal(err)
		}
		sendId = send.ID
	})

	now := time.Now()
	if err := fixture.worker.TickAt(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	fixture.worker.Wait()
	if handled.Load() != 0 || len(*fixture.modelRequest) != 0 {
		t.Fatalf("a job of a person who has not agreed ran: %d handled, %d model requests", handled.Load(), len(*fixture.modelRequest))
	}
	if sent.Load() != 1 {
		t.Errorf("sending an approved reply was held back: %d sent", sent.Load())
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		job, err := tx.GetAgentJob(triageId)
		if err != nil || job == nil {
			t.Fatalf("GetAgentJob: %v %v", job, err)
		}
		if job.Status != models.AgentJobQueued || job.FailureCount != 0 || job.ClaimID != "" || job.NotBefore == nil || !job.NotBefore.After(now) {
			t.Fatalf("the job did not wait without a failure: %+v", job)
		}
		if done, err := tx.GetAgentJob(sendId); err != nil || done == nil || done.Status != models.AgentJobDone {
			t.Fatalf("the approved send did not finish: %+v %v", done, err)
		}
	})

	fixture.agree(t)
	if err := fixture.worker.TickAt(context.Background(), now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	fixture.worker.Wait()
	if handled.Load() != 1 || len(*fixture.modelRequest) == 0 {
		t.Fatalf("the job did not run once the person agreed: %d handled, %d model requests", handled.Load(), len(*fixture.modelRequest))
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		if job, err := tx.GetAgentJob(triageId); err != nil || job == nil || job.Status != models.AgentJobDone {
			t.Fatalf("the job did not finish: %+v %v", job, err)
		}
	})
}

// A person who withdraws while a job is running does not put it on the retry
// ladder: the job that finds out waits, with no mark against it.
func TestAJobCaughtByAWithdrawalWaitsWithoutAFailure(t *testing.T) {
	fixture := newConsentFixture(t)
	fixture.agree(t)
	fixture.worker.Register(models.AgentJobTriage, func(ctx context.Context, run *agent.Run) error {
		return agent.ErrAIConsentRequired
	})
	var jobId string
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		job, err := tx.EnqueueAgentJob(&models.AgentJob{AgentID: fixture.found.ID, Kind: models.AgentJobTriage})
		if err != nil {
			t.Fatal(err)
		}
		jobId = job.ID
	})
	if err := fixture.worker.TickAt(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	fixture.worker.Wait()
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		job, err := tx.GetAgentJob(jobId)
		if err != nil || job == nil {
			t.Fatalf("GetAgentJob: %v %v", job, err)
		}
		if job.Status != models.AgentJobQueued || job.FailureCount != 0 || job.NotBefore == nil {
			t.Fatalf("the job was marked down: %+v", job)
		}
	})
}

// The paths that call a model without going through Ask or the worker all
// stop at the budget check, which refuses a person who has not agreed.
func TestTheBudgetCheckRefusesAPersonWhoHasNotAgreed(t *testing.T) {
	fixture := newConsentFixture(t)
	check := func() error {
		var err error
		dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
			err = agent.RequireBudget(tx, fixture.configuration, fixture.found, fixture.owner, time.Now())
		})
		return err
	}
	if err := check(); !errors.Is(err, agent.ErrAIConsentRequired) {
		t.Fatalf("a person who has not agreed passed the check: %v", err)
	}
	fixture.agree(t)
	if err := check(); err != nil {
		t.Fatalf("a person who agreed was refused: %v", err)
	}
}

// Agreeing is to the services there were. When the operator adds one the
// person has not agreed to, every turn waits for them to agree again, and
// nothing is sent to the old service meanwhile either; when they agree the
// turn goes through.
func TestAServiceAddedAfterTheAgreementAsksAgain(t *testing.T) {
	fixture := newConsentFixture(t)
	fixture.agree(t)
	run, err := fixture.ask("first")
	if err != nil {
		t.Fatalf("a turn after agreeing answered %v", err)
	}
	collect(run)
	before := len(*fixture.modelRequest)

	fixture.configuration.Agent.Providers = append(fixture.configuration.Agent.Providers,
		config.AgentProvider{Name: "second", Kind: "anthropic", APIKey: "k"})
	fixture.configuration.Agent.Models.Fast = "second:small"
	if _, err := fixture.ask("second"); !errors.Is(err, agent.ErrAIConsentRequired) {
		t.Fatalf("a turn with a service the person has not agreed to answered %v", err)
	}
	if len(*fixture.modelRequest) != before {
		t.Fatal("the model received a request while a new service waited for the person's agreement")
	}

	fixture.agree(t)
	run, err = fixture.ask("third")
	if err != nil {
		t.Fatalf("a turn after agreeing again answered %v", err)
	}
	collect(run)

	// Taking a service away asks nobody.
	fixture.configuration.Agent.Models.Fast = ""
	fixture.configuration.Agent.Providers = fixture.configuration.Agent.Providers[:1]
	if _, err := fixture.ask("fourth"); err != nil {
		t.Fatalf("removing a service asked again: %v", err)
	}
}
