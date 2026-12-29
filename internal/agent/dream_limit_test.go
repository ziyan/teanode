package agent_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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

// A night whose provider is out of allowance stops asking at once, does not
// count as the night that was dreamed (the six hours between nights must not
// start), says so in its row, and returns the job to the queue for the reset.
func TestDreamWaitsForTheResetWhenTheProviderIsOutOfAllowance(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	requestCount := 0
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.Contains(request.URL.Path, "embeddings") {
			requestCount++
		}
		writer.Header().Set("Retry-After", "900")
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached for the fixture","type":"rate_limit_exceeded"}}`))
	}))
	defer provider.Close()

	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: provider.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:writer"
	configuration.Agent.Models.Scan = "fake:scan"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatalf("llm.Open: %s", err)
	}
	store, err := storage.Open(&storage.Settings{Directory: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.Open: %s", err)
	}
	worker := agent.New(&agent.Settings{
		Database: database, Storage: store, Registry: registry,
		Configuration: func() *config.Configuration { return configuration },
		Instance:      "test", Tick: time.Hour,
	})
	operations := &fakeOperations{permissions: models.NewEffectivePermissions(nil)}
	worker.SetOperationsFactory(func(context.Context, *models.User) (agent.Operations, error) { return operations, nil })

	var found *models.Agent
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, err := tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if found, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if err := tx.EnsureAgentRoots(found.ID); err != nil {
			t.Fatalf("EnsureAgentRoots: %s", err)
		}
		portal, err := tx.PutAgentNode(&models.AgentNode{AgentID: found.ID, Path: "projects/portal", Kind: models.NodeProject, Name: "Portal", Summary: "the customer-facing site"})
		if err != nil {
			t.Fatalf("PutAgentNode: %s", err)
		}
		if _, err := tx.AddAgentFact(&models.AgentFact{AgentID: found.ID, NodeID: portal.ID, Kind: models.FactPlain, Text: "the portal is the site customers log in to"}); err != nil {
			t.Fatalf("AddAgentFact: %s", err)
		}
		if _, err := worker.Enqueue(tx, models.AgentJobDream, found.ID, "", "tonight"); err != nil {
			t.Fatalf("Enqueue: %s", err)
		}
	})

	if err := worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	worker.Wait()

	if requestCount == 0 {
		t.Fatal("the night never asked the provider, so it proves nothing")
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		jobs, err := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: found.ID, Kinds: []models.AgentJobKind{models.AgentJobDream}}, nil)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("one dream job: %v %s", jobs, err)
		}
		if jobs[0].Status != models.AgentJobQueued || jobs[0].FailureCount != 0 || jobs[0].NotBefore == nil || jobs[0].NotBefore.Before(time.Now().Add(14*time.Minute)) {
			t.Fatalf("the job should wait for the reset with no failure: status %q, failures %d, not before %v", jobs[0].Status, jobs[0].FailureCount, jobs[0].NotBefore)
		}
		after, err := tx.GetAgent(found.ID)
		if err != nil || after.DreamedAt != nil {
			t.Fatalf("a night the limit cut short was counted as dreamed: %v %s", after.DreamedAt, err)
		}
		dreams, err := tx.ListAgentDreams(found.ID, 5)
		if err != nil || len(dreams) != 1 {
			t.Fatalf("the night's row: %v %s", dreams, err)
		}
		if !strings.Contains(dreams[0].LastError, "out of allowance until") || !strings.HasSuffix(dreams[0].LastError, "the reading stops here") {
			t.Fatalf("the row should say the provider was out of allowance until a time: %q", dreams[0].LastError)
		}
	})
}
