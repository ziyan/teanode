package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

type recallTestDatabase struct {
	db.Database
	wordsStarted    chan struct{}
	secondStarted   chan struct{}
	sectionsStarted chan struct{}
	lessonsStarted  chan struct{}
	active          atomic.Int32
	test            *testing.T
}

func (self *recallTestDatabase) Transaction(run func(db.Transaction) error) error {
	return self.TransactionContext(context.Background(), run)
}

func (self *recallTestDatabase) TransactionContext(ctx context.Context, run func(db.Transaction) error) error {
	if self.active.Add(1) > 4 {
		self.test.Error("more than four concurrent transactions")
	}
	defer self.active.Add(-1)
	return self.Database.TransactionContext(ctx, func(tx db.Transaction) error {
		return run(&recallTestTransaction{Transaction: tx, database: self})
	})
}

type recallTestTransaction struct {
	db.Transaction
	database *recallTestDatabase
}

func (self *recallTestTransaction) SearchAgentGraph(agentId, words string, limit int) ([]*models.AgentNode, []*models.AgentFact, error) {
	switch words {
	case "pigment":
		select {
		case <-self.database.secondStarted:
		case <-time.After(5 * time.Second):
			self.database.test.Error("planned searches ran serially")
		}
	case "primer":
		close(self.database.secondStarted)
	default:
		self.database.wordsStarted <- struct{}{}
	}
	return self.Transaction.SearchAgentGraph(agentId, words, limit)
}

func (self *recallTestTransaction) Nearest(table db.VectorTable, scope, model string, query []float32, limit int, narrow db.VectorQuery) ([]db.Scored, error) {
	if query[0] == 1 {
		switch table.Table {
		case db.AgentOverviewSectionTable.Table:
			close(self.database.sectionsStarted)
		case db.AgentFactTable.Table:
			if limit == recallLessons {
				close(self.database.lessonsStarted)
			}
		case db.AgentNodeTable.Table:
			for _, started := range []chan struct{}{self.database.sectionsStarted, self.database.lessonsStarted} {
				select {
				case <-started:
				case <-time.After(5 * time.Second):
					self.database.test.Error("sections or lessons waited for the nodes")
				}
			}
		}
	}
	return self.Transaction.Nearest(table, scope, model, query, limit, narrow)
}

// The two planned searches match different sections of the same page.
// The first search in the plan wins, whichever finishes first.
func TestParallelRecallKeepsTheSerialPrompt(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	tracked := &recallTestDatabase{
		Database: database, test: t,
		wordsStarted: make(chan struct{}, 1), secondStarted: make(chan struct{}),
		sectionsStarted: make(chan struct{}), lessonsStarted: make(chan struct{}),
	}
	const question = "Outdoor shade?"
	vectors := map[string][]float32{
		question: {1, 0, 0}, "pigment": {0, 1, 0}, "primer": {0, 0, 1},
	}
	type promptMessage struct{ Role, Content string }
	requests := make(chan []promptMessage, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Input    []string
			Stream   bool
			Messages []promptMessage
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if len(body.Input) > 0 {
			if body.Input[0] != question && !slices.Equal(body.Input, []string{"pigment", "primer"}) {
				t.Errorf("unexpected embedding batch %q", body.Input)
			}
			var embeddings []map[string]any
			for index, text := range body.Input {
				embeddings = append(embeddings, map[string]any{"index": index, "embedding": vectors[text]})
			}
			_ = json.NewEncoder(writer).Encode(map[string]any{"data": embeddings})
			return
		}
		if !body.Stream {
			select {
			case <-tracked.wordsStarted:
			case <-time.After(5 * time.Second):
				t.Error("message search waited for depth judgement")
			}
			judgement, _ := json.Marshal(`{"depth":"look","reason":"choose a finish","searches":["pigment","primer"],"isBroad":true}`)
			_, _ = fmt.Fprintf(writer, `{"choices":[{"message":{"role":"assistant","content":%s},"finish_reason":"stop"}]}`, judgement)
			return
		}
		select {
		case requests <- body.Messages:
		default:
			t.Error("unexpected second answer request")
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(writer, "data: "+`{"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer provider.Close()
	worker, run := digestSplitWorldWith(t, tracked, provider.URL, func(configuration *config.Configuration) {
		configuration.Agent.Models.Embedding = "p:embed"
		configuration.Agent.Effort = "auto"
	})
	_, _, model, _, _ := worker.embedderFor()
	document := digestSplitDocuments(t, database, run, 1)[0]
	passage := &models.AgentChunk{Text: "Outdoor shade requires two coats.", Segmented: true}
	var conversation *models.AgentConversation
	var page *models.AgentNode
	var lesson *models.AgentFact
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	agentId := run.Agent.ID
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: agentId, Kind: models.AgentConversationMain, LastAt: time.Now()})
		must(err)
		page, err = tx.PutAgentNode(&models.AgentNode{AgentID: agentId, Path: "projects/gate", Name: "Gate", Kind: models.NodeProject})
		must(err)
		lesson, err = tx.AddAgentFact(&models.AgentFact{AgentID: agentId, NodeID: page.ID, Kind: models.FactLesson, Text: "Test a small patch first."})
		must(err)
		must(tx.PutAgentNodeVector(agentId, page.ID, model, vectors[question]))
		must(tx.PutAgentFactVector(agentId, lesson.ID, model, vectors[question]))
		page.Overview = "## Finish\nGloss.\n## Color\nDeep blue.\n## Base\nWhite."
		must(tx.SetAgentNodeOverview(agentId, page.ID, page.Overview, nil, "", time.Now()))
		sections := overviewSectionsOf(page)
		must(tx.PutAgentOverviewSectionVector(agentId, page.ID, sections[1].ID, model, vectors["pigment"]))
		must(tx.PutAgentOverviewSectionVector(agentId, page.ID, sections[2].ID, model, vectors["primer"]))
		must(tx.ReplaceAgentChunks(document, []*models.AgentChunk{passage}))
		must(tx.PutAgentChunkVector(agentId, document.SourceID, passage.ID, model, vectors[question]))
	})
	settings := &AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{}, Conversation: conversation, Message: question, Surface: "cli", Allow: map[string]bool{"memory": true}}
	asked, err := worker.Ask(settings)
	must(err)
	<-asked.done
	var got []promptMessage
	select {
	case got = <-requests:
	default:
		t.Fatal("no answer request")
	}

	// Assemble the same turn in the old order against the same prompt snapshot.
	serial := &AskRun{agent: worker, settings: settings, modelName: asked.modelName, promptData: asked.promptData, ctx: t.Context()}
	sent, deferred := Split(asked.Offered(), asked.Loaded(), false)
	system, err := serial.systemPrompt(t.Context(), worker.settings.Configuration(), sent, deferred, false)
	must(err)
	serial.Recall(broadAreaNote)
	serial.writeRecalled(t.Context(), []*models.AgentNode{page}, []*models.AgentFact{lesson}, map[string]string{page.ID: overviewSectionsOf(page)[1].ID})
	serial.Recall(lessonsHeading + "\n- " + lesson.Reference(page.Path) + " " + lesson.Line())
	serial.Recall(document.Cite() + "  [" + document.ID + "#1]\n  " + passage.Text)
	overlays := serial.overlays(t.Context(), worker.settings.Configuration(), sent)
	want := []promptMessage{{"system", system}, {"user", question}, {"system", overlays}}
	if !strings.Contains(overlays, "Deep blue.") {
		t.Fatal("missing matched section in serial prompt")
	}
	if len(got) != len(want) {
		t.Fatalf("got %d prompt messages, want %d", len(got), len(want))
	}
	for index := range want {
		if index == len(want)-1 {
			for _, messages := range [][]promptMessage{got, want} {
				before, clock, hasClock := strings.Cut(messages[index].Content, "<now>\n")
				if !hasClock || !strings.HasSuffix(clock, "\n</now>") {
					t.Fatal("missing final clock")
				}
				messages[index].Content = before
			}
		}
		if got[index] != want[index] {
			t.Fatalf("prompt message %d differs from serial recall:\ngot %v\nwant %v", index, got[index], want[index])
		}
	}
}
