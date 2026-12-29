package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

// An embedding model out of allowance stops the pass and says so, so that the
// source waits for the reset: a source with chunks lacking vectors is due
// again within twenty seconds, and each look would otherwise ask the model
// and be refused. Once the provider is held, the next pass asks nothing.
func TestEmbeddingChunksReturnsTheLimitAndThenAsksNothing(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()

	var asked int32
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		atomic.AddInt32(&asked, 1)
		writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached"}}`))
	}))
	defer provider.Close()

	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Features.Dreaming = new(bool)
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: provider.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	configuration.Agent.Models.Embedding = "fake:embedder"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		test.Fatalf("llm.Open: %s", err)
	}
	worker := New(&Settings{
		Database: database, Registry: registry,
		Configuration: func() *config.Configuration { return configuration },
		Instance:      "test", Tick: time.Hour,
	})
	var person *models.Agent
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		owner, err := tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example"})
		if err != nil {
			test.Fatalf("CreateUser: %s", err)
		}
		if person, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true}); err != nil {
			test.Fatalf("CreateAgent: %s", err)
		}
		source, err := tx.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: person.ID, Kind: models.SourceArchive, Name: "chat records", Enabled: true,
			Specification: models.AgentKnowledgeSpecification{Computer: "laptop", Path: "~/records", Format: models.FormatRecords},
		})
		if err != nil {
			test.Fatalf("PutAgentSource: %s", err)
		}
		document, err := tx.PutAgentDocument(&models.AgentDocument{AgentID: person.ID, SourceID: source.ID, ExternalID: "monday.jsonl", Kind: models.DocumentChat, Title: "Monday", Hash: "hash-of-monday"})
		if err != nil {
			test.Fatalf("PutAgentDocument: %s", err)
		}
		if err := tx.ReplaceAgentChunks(document, []*models.AgentChunk{{Text: "what was said on Monday", Segmented: true}}); err != nil {
			test.Fatalf("ReplaceAgentChunks: %s", err)
		}
	})

	_, _, err = worker.embedChunks(context.Background(), person, 100)
	limit, isLimit := llm.LimitOf(err)
	if !isLimit || !limit.Until.After(time.Now()) {
		test.Fatalf("embedChunks should return the LimitError with a time to wait for: %v", err)
	}
	if rounds := atomic.LoadInt32(&asked); rounds != 1 {
		test.Fatalf("the provider is asked once: %d", rounds)
	}
	// The next pass, twenty seconds later, is refused by the hold itself.
	if _, _, err = worker.embedChunks(context.Background(), person, 100); err == nil {
		test.Fatal("the held provider should still be a LimitError")
	}
	if rounds := atomic.LoadInt32(&asked); rounds != 1 {
		test.Fatalf("a held provider must not be asked again: %d", rounds)
	}
}

// A source waits for the embedding model's reset only when embedding is all it
// has left: with pages still to read, or after a failure, its normal schedule
// stands, or a scan would be paused for hours by a model it does not need.
func TestASourceWaitsForTheEmbeddingResetOnlyWhenEmbeddingIsAllThatIsLeft(test *testing.T) {
	test.Parallel()
	now := time.Now()
	soon := now.Add(20 * time.Second)
	reset := now.Add(3 * time.Hour)
	limit := &llm.LimitError{Until: reset}
	for name, testCase := range map[string]struct {
		isLimit, hasUnreadPages, hasFailed bool
		want                               time.Time
	}{
		"only embedding is left": {true, false, false, reset},
		"pages are still unread": {true, true, false, soon},
		"the run failed":         {true, false, true, soon},
		"no limit":               {false, false, false, soon},
	} {
		if got := nextRunAfterEmbeddingLimit(soon, limit, testCase.isLimit, testCase.hasUnreadPages, testCase.hasFailed); !got.Equal(testCase.want) {
			test.Errorf("%s: next run %s, want %s", name, got, testCase.want)
		}
	}
}
