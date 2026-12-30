package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

func newEmbeddingRun(t *testing.T, providerUrl string) *AskRun {
	t.Helper()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Models.Default = "fixture:writer"
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fixture", Kind: "openai", BaseURL: providerUrl, APIKey: "fixture"}}
	configuration.Agent.Models.Embedding = "fixture:meaning"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatal(err)
	}
	worker := &Agent{settings: &Settings{Registry: registry}}
	return &AskRun{agent: worker, ctx: t.Context(), settings: &AskSettings{Agent: &models.Agent{}}}
}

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
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	run := newEmbeddingRun(t, provider.URL)
	run.ctx = ctx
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

func TestPlannedEmbeddingsKeepInputOrderAndReuseTheMessage(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var body struct{ Input []string }
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil || !slices.Equal(body.Input, []string{"gate", "paint"}) {
			t.Errorf("embedding inputs %q, error %v", body.Input, err)
		}
		_, _ = fmt.Fprint(writer, `{"data":[{"index":1,"embedding":[0,1]},{"index":0,"embedding":[1,0]}]}`)
	}))
	defer provider.Close()
	run := newEmbeddingRun(t, provider.URL)
	previous := &meaning{ModelName: "fixture:meaning", Vector: []float32{1, 1}}
	run.meanings = map[string]*meaning{"garden": previous}
	ctx := t.Context()
	pending := run.startMeanings(ctx, "recall", []string{"garden", "gate", "paint", " gate "})
	garden, gate, paint, repeated := pending[0].wait(ctx), pending[1].wait(ctx), pending[2].wait(ctx), pending[3].wait(ctx)
	if calls.Load() != 1 || garden != previous || gate == nil || paint == nil || gate != repeated || !slices.Equal(gate.Vector, []float32{1, 0}) || !slices.Equal(paint.Vector, []float32{0, 1}) {
		t.Fatalf("got %d provider calls for %v %v %v %v", calls.Load(), garden, gate, paint, repeated)
	}
}
