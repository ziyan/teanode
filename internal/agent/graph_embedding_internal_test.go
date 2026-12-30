package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

func TestTurnSharesAnEmbeddingEvenWhenTheFirstSearchStops(t *testing.T) {
	t.Parallel()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch calls.Add(1) {
		case 1:
			close(started)
			select {
			case <-release:
			case <-request.Context().Done():
				return
			}
		case 2:
			http.Error(writer, "fixture refusal", http.StatusBadRequest)
			return
		}
		_, _ = fmt.Fprint(writer, `{"data":[{"index":0,"embedding":[1,0,0]}]}`)
	}))
	defer provider.Close()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Models.Default = "fixture:writer"
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fixture", Kind: "openai", BaseURL: provider.URL, APIKey: "fixture"}}
	configuration.Agent.Models.Embedding = "fixture:meaning"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	worker := &Agent{settings: &Settings{Registry: registry}}
	run := &AskRun{agent: worker, ctx: ctx, settings: &AskSettings{Agent: &models.Agent{}}}
	first, cancel := context.WithCancel(ctx)
	defer cancel()
	result := make(chan *meaning, 1)
	go func() { result <- run.meaningOfQuestion(first, "search", " garden gate ") }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("embedding did not start")
	}
	second, startedAgain := run.reserveMeaning("garden gate")
	cancel()
	select {
	case found := <-result:
		close(release)
		if startedAgain || found != nil {
			t.Fatal("the searches did not share one pending embedding")
		}
	case <-ctx.Done():
		close(release)
		t.Fatal("cancelled search waited for the provider")
	}
	found := second.wait(ctx)
	if found == nil || run.meaningOfQuestion(ctx, "recall", "garden gate") != found || calls.Load() != 1 {
		t.Fatal("the other search lost its vector")
	}
	if run.meaningOfQuestion(ctx, "search", "paint") != nil {
		t.Fatal("the provider refused this embedding")
	}
	if run.meaningOfQuestion(ctx, "recall", "paint") == nil || calls.Load() != 3 {
		t.Fatal("the turn did not retry a failed embedding")
	}
}

func TestCodingPromptSharesItsEmbeddingWithLessons(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		_, _ = fmt.Fprint(writer, `{"data":[{"index":0,"embedding":[1,0,0]}]}`)
	}))
	defer provider.Close()
	worker, run := digestSplitWorldWith(t, database, provider.URL, func(configuration *config.Configuration) {
		configuration.Agent.Models.Embedding = "p:meaning"
	})
	_, err := worker.CodingPromptRecall(t.Context(), run.Agent, run.Owner, &CodingRequest{Prompt: "Which paint for the gate?", IsEverywhere: true})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("got %d embedding calls, want one", calls.Load())
	}
}
