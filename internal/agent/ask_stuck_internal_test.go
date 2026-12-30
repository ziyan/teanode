package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// failingTool is a tool that fails the same way every time.
func failingTool(name string, runCount *atomic.Int32) *Tool {
	return &Tool{
		Name: name, Family: FamilyGeneral, Core: true, Risk: RiskWrite,
		Description: "a tool for a test that always fails", Parameters: tools.Object(map[string]any{}),
		Run: func(context.Context, *Call) (*Result, error) {
			runCount.Add(1)
			return nil, errorprefix.New("agent: there is no such shelf")
		},
	}
}

// stuckRequest is what a round of a scripted model was sent.
type stuckRequest struct {
	rawMessages []json.RawMessage
	Model       string `json:"model"`
	Stream      bool   `json:"stream"`
	ToolChoice  any    `json:"tool_choice"`
	Messages    []struct {
		Content any `json:"content"`
	} `json:"messages"`
}

func (self *stuckRequest) says(words string) bool {
	raw, _ := json.Marshal(self.Messages)
	return strings.Contains(string(raw), words)
}

// stuckWorld is an agent with a quick model and a larger one, whose rounds
// answer decides from what it was sent.
func stuckWorld(t *testing.T, database db.Database, answer func(request *stuckRequest) string, extraTools ...*Tool) (*Agent, *Run, *models.AgentConversation, func() []*stuckRequest) {
	t.Helper()
	var mutex sync.Mutex
	var asked []*stuckRequest
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		if answerReactionChoice(writer, raw) {
			return
		}
		body := &stuckRequest{}
		_ = json.Unmarshal(raw, body)
		if !body.Stream {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{}"},"finish_reason":"stop"}],"usage":{}}`))
			return
		}
		var said string
		func() {
			mutex.Lock()
			defer mutex.Unlock()
			var wire struct {
				Messages []json.RawMessage `json:"messages"`
			}
			if err := json.Unmarshal(raw, &wire); err != nil {
				t.Error(err)
			}
			body.rawMessages = wire.Messages
			asked = append(asked, body)
			said = answer(body)
		}()
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = writer.Write([]byte("data: " + said + "\n\ndata: [DONE]\n\n"))
	}))
	t.Cleanup(provider.Close)
	worker, run := digestSplitWorldWith(t, database, provider.URL, func(configuration *config.Configuration) {
		configuration.Agent.Models.Quick = "p:quick"
	})
	for _, tool := range extraTools {
		worker.catalog.Register(tool)
	}
	var conversation *models.AgentConversation
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: run.Agent.ID, Kind: models.AgentConversationMain, LastAt: time.Now()}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
	})
	return worker, run, conversation, func() []*stuckRequest {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]*stuckRequest{}, asked...)
	}
}

func lastMessageOf(events []Event) string {
	said := ""
	for _, event := range events {
		if event.Kind == EventMessage {
			said = event.Text
		}
	}
	return said
}

// A call that fails three times no longer ends the turn in silence: the
// model is asked once more, with no tool to call, and its words are the
// answer. A model that says nothing even then leaves a note.
func TestATurnWhoseCallKeepsFailingEndsWithAnAnswer(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct{ name, last, wantSaid string }{
		{"with words", saidByModel("The shelf is not there, so nothing was moved."), "The shelf is not there, so nothing was moved."},
		{"without", callsRound([2]string{"call_more", "shelf_move"}), ""},
	} {
		database, closeDatabase := dbtest.AcquireDatabase(t)
		defer closeDatabase()
		var runCount atomic.Int32
		worker, run, conversation, asked := stuckWorld(t, database, func(request *stuckRequest) string {
			if request.says("has now failed three times") {
				return testCase.last
			}
			return callsRound([2]string{"call_shelf", "shelf_move"})
		}, failingTool("shelf_move", &runCount))
		turn, err := worker.Ask(&AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{}, Conversation: conversation, Message: "move the shelf", Surface: "cli", Short: true})
		if err != nil {
			t.Fatalf("%s: Ask: %s", testCase.name, err)
		}
		events := collectEvents(turn)
		if runCount.Load() != 3 {
			t.Errorf("%s: the call ran %d times, not 3", testCase.name, runCount.Load())
		}
		requests := asked()
		if last := requests[len(requests)-1]; len(requests) != 4 || last.ToolChoice != "none" {
			t.Errorf("%s: %d rounds, the last with the choice %v", testCase.name, len(requests), last.ToolChoice)
		}
		noteCount := 0
		for _, event := range events {
			if event.Kind == EventNote && event.NoteKind == string(models.NoteRepeatedFailure) {
				noteCount++
			}
		}
		if testCase.wantSaid != "" && (lastMessageOf(events) != testCase.wantSaid || noteCount != 0) {
			t.Errorf("%s: said %q with %d notes", testCase.name, lastMessageOf(events), noteCount)
		}
		if testCase.wantSaid == "" && noteCount != 1 {
			t.Errorf("%s: %d notes, not 1", testCase.name, noteCount)
		}
	}
}

// A small model still going after its rounds, or failing the same way twice,
// is taken off the turn without having asked for it.
func TestASmallModelThatFloundersIsReplacedByTheLargerOne(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		name            string
		tool            func(*atomic.Int32) *Tool
		wantQuickRounds int
	}{
		{"many rounds", func(count *atomic.Int32) *Tool { return sameAnswerTool("shelf_look", RiskRead, count) }, smallModelRounds},
		{"the same failure twice", func(count *atomic.Int32) *Tool { return failingTool("shelf_look", count) }, 2},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			database, closeDatabase := dbtest.AcquireDatabase(t)
			defer closeDatabase()
			var runCount atomic.Int32
			worker, run, conversation, asked := stuckWorld(t, database, func(request *stuckRequest) string {
				if request.Model == "quick" {
					return callsRound([2]string{"call_shelf", "shelf_look"})
				}
				return saidByModel("Here is how the shelf stands.")
			}, testCase.tool(&runCount))
			turn, err := worker.Ask(&AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{}, Conversation: conversation, Message: "tidy the shelf", Surface: "drawer"})
			if err != nil {
				t.Fatalf("Ask: %s", err)
			}
			events := collectEvents(turn)
			requests := asked()
			if len(requests) != testCase.wantQuickRounds+1 {
				t.Fatalf("%d rounds, want %d and the larger model's", len(requests), testCase.wantQuickRounds)
			}
			last := requests[len(requests)-1]
			if last.Model != "thinker" || !last.says("a larger model carries on") {
				t.Errorf("the last round went to %q", last.Model)
			}
			if lastMessageOf(events) != "Here is how the shelf stands." {
				t.Errorf("said %q", lastMessageOf(events))
			}
		})
	}
}

// A call the person declined is refused when it is sent again, without
// another card; a call that cannot work gets no card at all.
func TestAPersonIsAskedOnceAndOnlyAboutWhatCanWork(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	var runCount atomic.Int32
	demolish := sameAnswerTool("shed_demolish", RiskDestructive, &runCount)
	missing := sameAnswerTool("shed_missing", RiskDestructive, &runCount)
	missing.Precheck = func(context.Context, json.RawMessage) error { return errorprefix.New("agent: there is no such shed") }
	worker, run, conversation := batchWorld(t, database,
		[]string{
			callsRound([2]string{"call_missing", "shed_missing"}),
			callsRound([2]string{"call_a", "shed_demolish"}),
			callsRound([2]string{"call_b", "shed_demolish"}),
			saidByModel("I left the shed alone."),
		}, demolish, missing)
	turn, err := worker.Ask(&AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{}, Conversation: conversation, Message: "about the shed", Surface: "drawer"})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	events, unsubscribe := turn.Subscribe()
	defer unsubscribe()
	var cards []string
	for event := range events {
		if event.Kind == EventConfirmation {
			cards = append(cards, event.CallID)
			turn.Resolve(event.CallID, false)
		}
	}
	if strings.Join(cards, ",") != "call_a" {
		t.Errorf("the cards were %v, want only the first try", cards)
	}
	if runCount.Load() != 0 {
		t.Errorf("nothing runs: %d", runCount.Load())
	}
	answers := storedToolAnswers(t, database, conversation.ID)
	if len(answers) != 3 || !strings.Contains(answers[0], "there is no such shed") || !strings.Contains(answers[1], `"declined": true`) || answers[2] != "call_b="+declinedCallRefusal {
		t.Errorf("the answers were %v", answers)
	}
}

func TestHandoffPrefixSurvivesAReactionAndRestart(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	worker, run, conversation, asked := stuckWorld(t, database, func(request *stuckRequest) string {
		if request.Model == "quick" {
			return callsRound([2]string{"call_plan", "think_harder"})
		}
		return saidByModel("Take the early train.")
	})
	ask := func(question, surface string) {
		turn, err := worker.Ask(&AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{}, Conversation: conversation, Message: question, Surface: surface})
		if err != nil {
			t.Fatal(err)
		}
		collectEvents(turn)
	}
	ask("Plan the trip.", "drawer")
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		rows, err := tx.ListAgentMessages(conversation.ID, nil)
		if err != nil || len(rows) < 4 {
			t.Fatalf("handoff rows %d: %v", len(rows), err)
		}
		if _, err := tx.SetAgentMessageReaction(run.Agent.ID, conversation.ID, rows[len(rows)-1].ID, models.ReactorPerson, "👍"); err != nil {
			t.Fatal(err)
		}
	})
	worker = New(worker.settings)
	ask("What time?", "cli")
	requests := asked()
	if len(requests) != 3 || requests[1].Model != "thinker" || requests[2].Model != "thinker" {
		t.Fatalf("expected a handoff then a follow-up, got %d rounds", len(requests))
	}
	before, after := requests[1].rawMessages, requests[2].rawMessages
	if len(before) < 5 || len(after) <= len(before) || !strings.Contains(string(after[len(after)-1]), "👍") {
		t.Fatalf("missing handoff or reaction, message counts %d and %d", len(before), len(after))
	}
	for index, raw := range before[:len(before)-1] {
		if string(raw) != string(after[index]) {
			t.Errorf("message %d changed after restart", index)
		}
	}
}

func TestTurnFilesStayInThePrefixUntilTheTurnEnds(t *testing.T) {
	t.Parallel()
	for _, steering := range []bool{false, true} {
		t.Run(fmt.Sprintf("steering=%t", steering), func(t *testing.T) {
			database, closeDatabase := dbtest.AcquireDatabase(t)
			defer closeDatabase()
			firstRound := make(chan struct{})
			proceed := make(chan struct{})
			release := sync.OnceFunc(func() { close(proceed) })
			round := 0
			names := []string{"first_check", "share_file", "second_check", "third_check"}
			worker, run, conversation, asked := stuckWorld(t, database, func(request *stuckRequest) string {
				if round == 0 {
					close(firstRound)
					<-proceed
				}
				if round < len(names) {
					name := names[round]
					round++
					return callsRound([2]string{"call_" + name, name})
				}
				return saidByModel("Done.")
			})
			defer release()
			worker.catalog = tools.NewCatalog()
			picture := llm.ContentPart{Type: "image", MediaType: "image/png", Data: []byte("picture")}
			for _, name := range names {
				worker.catalog.Register(&Tool{Name: name, Family: FamilyGeneral, Core: true, Risk: RiskRead, Description: "read", Parameters: tools.Object(map[string]any{}), Run: func(context.Context, *Call) (*Result, error) {
					answer := tools.TextResult("found")
					if name == "share_file" {
						answer.Images = []llm.ContentPart{picture}
					}
					return answer, nil
				}})
			}
			settings := func(text string) *AskSettings {
				return &AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{}, Conversation: conversation, Message: text, Surface: "cli"}
			}
			document := settings("Read the file.")
			document.Attachments = []*models.AgentAttachment{{ID: "document", Name: "notes.txt", ContentType: "text/plain", Text: "Two green cups."}}
			document.Pictures = []llm.ContentPart{picture}
			opening := document
			if steering {
				opening = settings("Look at the picture.")
			}
			turn, err := worker.Ask(opening)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-firstRound:
			case <-time.After(10 * time.Second):
				t.Fatal("no first request")
			}
			if steering && !turn.steer(&AskRun{ctx: t.Context(), settings: document}) {
				t.Fatal("steering refused")
			}
			release()
			collectEvents(turn)
			next, err := worker.Ask(settings("Thanks."))
			if err != nil {
				t.Fatal(err)
			}
			collectEvents(next)
			requests := asked()
			if len(requests) != 6 {
				t.Fatalf("got %d requests", len(requests))
			}
			for index := 0; index < 4; index++ {
				before, after := requests[index].rawMessages, requests[index+1].rawMessages
				if len(after) <= len(before) {
					t.Fatalf("round %d did not grow", index)
				}
				for position, raw := range before[:len(before)-1] {
					if string(raw) != string(after[position]) {
						t.Fatalf("round %d changed message %d", index, position)
					}
				}
			}
			last := requests[4].rawMessages
			following := requests[5].rawMessages
			fileIndex, toolPictureIndex := -1, -1
			for index, raw := range last {
				if strings.Contains(string(raw), "Two green cups.") && strings.Contains(string(raw), "image_url") {
					fileIndex = index
				}
				if strings.Contains(string(raw), "share_file fetched") && strings.Contains(string(raw), "image_url") {
					toolPictureIndex = index
				}
			}
			if fileIndex < 1 || toolPictureIndex < 1 || !strings.Contains(string(last[fileIndex-1]), "Read the file.") || !strings.Contains(string(last[toolPictureIndex-1]), "call_share_file") {
				t.Fatalf("file at %d, fetched picture at %d", fileIndex, toolPictureIndex)
			}
			if requests[5].says("Two green cups.") || requests[5].says("image_url") {
				t.Fatal("turn files repeated on the next turn")
			}
			if fileIndex >= toolPictureIndex || len(following) < fileIndex {
				t.Fatal("the file moved away from the first user message that carried it")
			}
			for index, raw := range last[:fileIndex] {
				if string(raw) != string(following[index]) {
					t.Fatalf("follow-up changed message %d", index)
				}
			}
		})
	}
}

func TestIdleCompactionReadsFileNamesOnly(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	worker, run, conversation, asked := stuckWorld(t, database, func(*stuckRequest) string { return saidByModel("Done.") })
	defer worker.cancel()
	file := &models.AgentAttachment{ID: "document", Name: "inventory.txt", ContentType: "text/plain", Text: strings.Repeat("12345", 10000)}
	turn, err := worker.Ask(&AskSettings{Agent: run.Agent, Owner: run.Owner, Operations: &digestSplitOperations{}, Conversation: conversation, Message: "Check the file.", Surface: "cli", Attachments: []*models.AgentAttachment{file}})
	if err != nil {
		t.Fatal(err)
	}
	collectEvents(turn)
	if !turn.isIdleCompactionDue() || len(asked()) != 1 || !asked()[0].says(file.Text) {
		t.Fatal("the active turn did not count and read the whole file")
	}
	if compacted, err := turn.compactQuietly(); err != nil || compacted || len(asked()) != 1 {
		t.Fatalf("the file alone caused an idle summary: %v, %v", compacted, err)
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		history, err := turn.loadHistory(tx)
		if err != nil {
			t.Fatal(err)
		}
		rendered := renderHistory(turn.withTurnFiles(history))
		if !strings.Contains(rendered, file.Name) || strings.Contains(rendered, file.Text) {
			t.Fatal("the finished turn should keep only the file name")
		}
	})
}
