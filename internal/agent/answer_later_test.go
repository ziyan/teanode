package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

// A person writes while the model's provider is out of allowance. The turn
// is refused, the person is told when it will be answered, and a job queued
// for that time answers without the message being sent again.

// limitedModel answers every round with a 429 asking to be left alone for a
// second, until it is set to answer normally.
func limitedModel(t *testing.T) (*httptest.Server, *atomic.Bool) {
	t.Helper()
	var isLimited atomic.Bool
	isLimited.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if isLimited.Load() {
			writer.Header().Set("Retry-After", "1")
			writer.WriteHeader(http.StatusTooManyRequests)
			_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached","type":"rate_limit"}}`))
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		for _, line := range strings.Split(answerRound, "\n") {
			_, _ = writer.Write([]byte("data: " + line + "\n\n"))
		}
		_, _ = writer.Write([]byte("data: [DONE]\n\n"))
	}))
	t.Cleanup(server.Close)
	return server, &isLimited
}

func (self *resumeWorld) ask(t *testing.T, conversation *models.AgentConversation, message string) {
	t.Helper()
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
	if _, err := self.worker.Ask(&agent.AskSettings{
		Agent: self.found, Owner: self.owner, Operations: operations, Conversation: conversation,
		Message: message, Surface: "drawer",
	}); err != nil {
		t.Fatalf("Ask: %s", err)
	}
	self.worker.Wait()
}

func (self *resumeWorld) answerLaterJobs(t *testing.T) []*models.AgentJob {
	t.Helper()
	var jobs []*models.AgentJob
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		var err error
		jobs, err = tx.ListAgentJobs(&db.AgentJobFilter{AgentID: self.found.ID, Kinds: []models.AgentJobKind{models.AgentJobAnswerLater}}, nil)
		if err != nil {
			t.Fatalf("ListAgentJobs: %s", err)
		}
	})
	return jobs
}

func newLimitedWorld(t *testing.T) (*resumeWorld, *atomic.Bool) {
	t.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	t.Cleanup(closeDatabase)
	model, isLimited := limitedModel(t)
	requests := &[]map[string]any{}
	return newResumeWorldOn(t, database, model, requests), isLimited
}

// Wait until the actual hold expires, even when the request took part of it.
func (self *resumeWorld) waitForAllowance(t *testing.T) {
	t.Helper()
	for _, limit := range self.registry.ProviderLimits(time.Now()) {
		remaining := time.Until(limit.Until)
		if remaining > time.Second {
			t.Fatalf("model asked for a second but was held for %s", remaining)
		}
		<-time.After(remaining)
	}
}

func TestAMessageRefusedForWantOfAllowanceIsAnsweredAfterTheLimit(t *testing.T) {
	t.Parallel()
	world, isLimited := newLimitedWorld(t)
	conversation := world.conversation(t, models.AgentConversationMain)
	asked := time.Now()

	world.ask(t, conversation, "Find the invoice from the plumber.")
	// Written again while the provider is held back: it fails at once and
	// shares the one job.
	world.ask(t, conversation, "And the one from the roofer.")

	jobs := world.answerLaterJobs(t)
	if len(jobs) != 1 || jobs[0].SubjectID != conversation.ID || jobs[0].Status != models.AgentJobQueued {
		t.Fatalf("one answer_later job for the conversation: %+v", jobs)
	}
	if jobs[0].NotBefore == nil || jobs[0].NotBefore.Before(asked.Add(900*time.Millisecond)) || jobs[0].NotBefore.After(asked.Add(time.Minute+10*time.Second)) {
		t.Fatalf("the job waits for the provider's time plus a spread under a minute: %v", jobs[0].NotBefore)
	}
	var told []string
	for _, message := range world.messages(t, conversation.ID) {
		if message.Role == models.AgentMessageNote {
			if message.Name != "" {
				t.Fatalf("the note is prose the server worded, not a kind: %+v", message)
			}
			told = append(told, message.Content)
		}
	}
	if len(told) != 2 || !strings.Contains(told[0], "out of allowance until") || !strings.Contains(told[0], "I will answer then.") || strings.ContainsAny(told[0], "\u2013\u2014") {
		t.Fatalf("the person is told when it will be answered: %q", told)
	}

	// Still held: the job is deferred to the provider's time and starts nothing.
	job := jobs[0]
	err := world.worker.RunAnswerLater(context.Background(), job, world.found, world.owner)
	if _, isLimit := llm.LimitOf(err); !isLimit {
		t.Fatalf("a provider still held back defers the job: %v", err)
	}
	before := len(world.messages(t, conversation.ID))

	isLimited.Store(false)
	world.waitForAllowance(t)
	if err := world.worker.RunAnswerLater(context.Background(), job, world.found, world.owner); err != nil {
		t.Fatalf("RunAnswerLater: %s", err)
	}
	world.worker.Wait()

	messages := world.messages(t, conversation.ID)
	if len(messages) != before+2 {
		t.Fatalf("one carried-on turn answered both messages: %d then %d", before, len(messages))
	}
	opening, answer := messages[len(messages)-2], messages[len(messages)-1]
	if opening.Role != "user" || !strings.HasPrefix(opening.Content, models.RestartResumeMarker) || !models.IsOwnTurn(opening.Content) {
		t.Fatalf("the turn opens with the marker the clients know: %+v", opening)
	}
	if answer.Role != "assistant" || answer.Content == "" {
		t.Fatalf("the turn answered in the same conversation: %+v", answer)
	}
}

func TestAMessageAlreadyAnsweredIsNotAnsweredAgainAfterTheLimit(t *testing.T) {
	t.Parallel()
	world, isLimited := newLimitedWorld(t)
	conversation := world.conversation(t, models.AgentConversationMain)
	world.ask(t, conversation, "Find the invoice from the plumber.")
	jobs := world.answerLaterJobs(t)
	if len(jobs) != 1 {
		t.Fatalf("a job was queued: %+v", jobs)
	}

	// The provider is back and the person writes again before the job's time.
	isLimited.Store(false)
	world.waitForAllowance(t)
	world.ask(t, conversation, "Never mind, what is the date?")
	before := len(world.messages(t, conversation.ID))

	if err := world.worker.RunAnswerLater(context.Background(), jobs[0], world.found, world.owner); err != nil {
		t.Fatalf("RunAnswerLater: %s", err)
	}
	world.worker.Wait()
	if after := len(world.messages(t, conversation.ID)); after != before {
		t.Fatalf("an answered conversation is left alone: %d then %d messages", before, after)
	}
}

// A turn the agent began itself is not answered by this job: nothing is queued.
func TestATurnTheAgentBeganRefusedForWantOfAllowanceQueuesNoAnswer(t *testing.T) {
	t.Parallel()
	world, _ := newLimitedWorld(t)
	conversation := world.conversation(t, models.AgentConversationMain)
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
	if _, err := world.worker.Ask(&agent.AskSettings{
		Agent: world.found, Owner: world.owner, Operations: operations, Conversation: conversation,
		Message: models.SpeakFirstMarker + " introduce yourself", Surface: "drawer", Headless: true,
	}); err != nil {
		t.Fatalf("Ask: %s", err)
	}
	world.worker.Wait()
	if jobs := world.answerLaterJobs(t); len(jobs) != 0 {
		t.Fatalf("a turn the agent began is not answered later by this job: %+v", jobs)
	}
}

// stagedModel answers the rounds of a script in order. After serveBeforeLimit
// of them it refuses with a 429 asking to be left alone for a second until
// release is called; with isHoldingOpen set it takes a request and never
// answers it, until the caller gives up.
type stagedModel struct {
	server *httptest.Server

	mutex            sync.Mutex
	script           []string
	served           int
	serveBeforeLimit int
	isReleased       bool
	isHoldingOpen    bool
	holding          chan struct{}
	requests         []map[string]any
}

func newStagedModel(t *testing.T, serveBeforeLimit int, script ...string) *stagedModel {
	t.Helper()
	model := &stagedModel{holding: make(chan struct{}, 1), script: script, serveBeforeLimit: serveBeforeLimit}
	model.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		if strings.Contains(string(raw), "Choose the one emoji") {
			writer.Header().Set("Content-Type", "text/event-stream")
			_, _ = writer.Write([]byte("data: {\"id\":\"r1\",\"model\":\"m\",\"choices\":[{\"delta\":{\"content\":\"\U0001F440\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
			return
		}
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		var isLimited bool
		var isHoldingOpen bool
		var round int
		func() {
			model.mutex.Lock()
			defer model.mutex.Unlock()
			isLimited = !model.isReleased && model.served >= model.serveBeforeLimit
			isHoldingOpen = model.isHoldingOpen
			model.requests = append(model.requests, body)
			round = min(model.served, len(model.script)-1)
			if !isLimited && !isHoldingOpen {
				model.served++
			}
		}()
		if isHoldingOpen {
			select {
			case model.holding <- struct{}{}:
			case <-request.Context().Done():
				return
			}
			<-request.Context().Done()
			return
		}
		if isLimited {
			writer.Header().Set("Retry-After", "1")
			writer.WriteHeader(http.StatusTooManyRequests)
			_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached","type":"rate_limit"}}`))
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		for _, line := range strings.Split(model.script[round], "\n") {
			_, _ = writer.Write([]byte("data: " + line + "\n\n"))
		}
		_, _ = writer.Write([]byte("data: [DONE]\n\n"))
	}))
	t.Cleanup(model.server.Close)
	return model
}

// release lets the model answer again, once the second it asked for has passed.
func (self *stagedModel) release(t *testing.T, world *resumeWorld) {
	t.Helper()
	func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		self.isReleased = true
	}()
	world.waitForAllowance(t)
}

func (self *stagedModel) setHoldingOpen(isHoldingOpen bool) {
	func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		self.isHoldingOpen = isHoldingOpen
	}()
}

func (self *stagedModel) requestCount() int {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return len(self.requests)
}

// toolNamesOfLastRequest is the names of the tools the last request offered.
func (self *stagedModel) toolNamesOfLastRequest() map[string]bool {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	names := map[string]bool{}
	if len(self.requests) == 0 {
		return names
	}
	offered, _ := self.requests[len(self.requests)-1]["tools"].([]any)
	for _, entry := range offered {
		function, _ := entry.(map[string]any)["function"].(map[string]any)
		if name, isName := function["name"].(string); isName {
			names[name] = true
		}
	}
	return names
}

func (self *stagedModel) lastRequestModel() string {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if len(self.requests) == 0 {
		return ""
	}
	name, _ := self.requests[len(self.requests)-1]["model"].(string)
	return name
}

// newStagedWorld is a world whose model is staged, and whose owner, when the
// job comes to act as them, has every mail permission: wider than any
// request of the tests below.
func newStagedWorld(t *testing.T, model *stagedModel) *resumeWorld {
	t.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	t.Cleanup(closeDatabase)
	world := newConfiguredResumeWorldOn(t, database, model.server, &[]map[string]any{}, func(configuration *config.Configuration) {
		configuration.Agent.Models.Choices = []string{"fake:chosen"}
	})
	owner := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{
		{Permission: models.PermissionAgentUse}, {Permission: models.PermissionMailRead}, {Permission: models.PermissionMailWrite},
	})}
	world.worker.SetOperationsFactory(func(context.Context, *models.User) (agent.Operations, error) { return owner, nil })
	return world
}

func (self *resumeWorld) askWith(t *testing.T, conversation *models.AgentConversation, message string, permissions []models.Grant, isReadOnly bool) {
	t.Helper()
	operations := &fakeOperations{permissions: models.NewEffectivePermissions(permissions)}
	if _, err := self.worker.Ask(&agent.AskSettings{
		Agent: self.found, Owner: self.owner, Operations: operations, Conversation: conversation,
		Message: message, Surface: "drawer", ReadOnly: isReadOnly,
	}); err != nil {
		t.Fatalf("Ask: %s", err)
	}
	self.worker.Wait()
}

var allMailGrants = []models.Grant{
	{Permission: models.PermissionAgentUse}, {Permission: models.PermissionMailRead}, {Permission: models.PermissionMailWrite},
}

// The answer after a limit has the rights the refused request had, and no more.
func TestAnAnswerAfterTheLimitHasNoMoreRightsThanTheRequestHad(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		grants       []models.Grant
		isChangeKept bool
		isReadKept   bool
	}{
		{name: "the request had every right", grants: allMailGrants, isChangeKept: true, isReadKept: true},
		{name: "the credential could read mail but not change it", grants: []models.Grant{{Permission: models.PermissionAgentUse}, {Permission: models.PermissionMailRead}}, isReadKept: true},
		{name: "the credential could not touch mail", grants: []models.Grant{{Permission: models.PermissionAgentUse}}},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			model := newStagedModel(t, 0, answerRound)
			world := newStagedWorld(t, model)
			conversation := world.conversation(t, models.AgentConversationMain)
			world.askWith(t, conversation, "Find the invoice from the plumber.", each.grants, false)
			jobs := world.answerLaterJobs(t)
			if len(jobs) != 1 {
				t.Fatalf("a job was queued: %+v", jobs)
			}

			model.release(t, world)
			if err := world.worker.RunAnswerLater(context.Background(), jobs[0], world.found, world.owner); err != nil {
				t.Fatalf("RunAnswerLater: %s", err)
			}
			world.worker.Wait()

			offered := model.toolNamesOfLastRequest()
			if offered["mail_act"] != each.isChangeKept || offered["mail_search"] != each.isReadKept {
				t.Fatalf("the answer was offered the tools the request could use: change %v, look %v, got %v", each.isChangeKept, each.isReadKept, offered)
			}
		})
	}
}

// A credential that could only look has its answer held to looking: the call
// that would change something is turned back, as it was for the request.
func TestAnAnswerAfterTheLimitOfAReadOnlyRequestCannotChangeAnything(t *testing.T) {
	t.Parallel()
	const markReadRound = `{"id":"m1","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_m","function":{"name":"mail_act","arguments":"{\"action\":\"mark_read\",\"item_ids\":[\"item1\"]}"}}]},"finish_reason":"tool_calls"}]}`
	for _, isReadOnly := range []bool{true, false} {
		model := newStagedModel(t, 0, markReadRound, answerRound)
		world := newStagedWorld(t, model)
		conversation := world.conversation(t, models.AgentConversationMain)
		world.askWith(t, conversation, "Mark the plumber's invoice read.", allMailGrants, isReadOnly)
		jobs := world.answerLaterJobs(t)

		model.release(t, world)
		if err := world.worker.RunAnswerLater(context.Background(), jobs[0], world.found, world.owner); err != nil {
			t.Fatalf("RunAnswerLater: %s", err)
		}
		world.worker.Wait()
		var answered string
		for _, message := range world.messages(t, conversation.ID) {
			if message.Role == "tool" {
				answered = message.Content
			}
		}
		if isRefused := strings.Contains(answered, "this conversation may only read"); isRefused != isReadOnly {
			t.Fatalf("a read-only request is held to reading, another is not (read only %v): %q", isReadOnly, answered)
		}
	}
}

// A message that could not be told how it was restricted is not answered by
// guessing: the person is told to ask again.
func TestAMessageWithNoKeptRestrictionsIsNotAnsweredAfterTheLimit(t *testing.T) {
	t.Parallel()
	model := newStagedModel(t, 0, answerRound)
	world := newStagedWorld(t, model)
	// The note an older server wrote, with the words and no record.
	conversation := world.conversation(t, models.AgentConversationMain,
		&models.AgentMessage{Role: "user", Content: "Find the invoice from the plumber."},
		models.NewAgentNote("", "", "The model is out of allowance until 3:04 PM. I will answer then."),
	)
	var job *models.AgentJob
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		var err error
		job, err = tx.EnqueueAgentJob(&models.AgentJob{AgentID: world.found.ID, Kind: models.AgentJobAnswerLater, SubjectID: conversation.ID})
		if err != nil {
			t.Fatalf("EnqueueAgentJob: %s", err)
		}
	})
	model.release(t, world)
	before := model.requestCount()
	if err := world.worker.RunAnswerLater(context.Background(), job, world.found, world.owner); err != nil {
		t.Fatalf("RunAnswerLater: %s", err)
	}
	world.worker.Wait()
	if model.requestCount() != before {
		t.Fatal("nothing was asked of the model")
	}
	messages := world.messages(t, conversation.ID)
	last := messages[len(messages)-1]
	if last.Role != models.AgentMessageNote || !strings.Contains(last.Content, "Please ask again.") || strings.ContainsAny(last.Content, "\u2013\u2014") {
		t.Fatalf("the person is told to ask again: %+v", last)
	}
}

// A turn that called a tool and was then refused ends in the tool's result.
// It is carried on from there, and the call is not made again.
func TestATurnRefusedAfterAToolCallIsCarriedOnWithoutCallingItAgain(t *testing.T) {
	t.Parallel()
	model := newStagedModel(t, 1, timeCallRound, answerRound)
	world := newStagedWorld(t, model)
	conversation := world.conversation(t, models.AgentConversationMain)
	world.askWith(t, conversation, "What time is it?", allMailGrants, false)

	messages := world.messages(t, conversation.ID)
	var toolResults int
	for _, message := range messages {
		if message.Role == "tool" {
			toolResults++
		}
	}
	jobs := world.answerLaterJobs(t)
	if toolResults != 1 || len(jobs) != 1 || messages[len(messages)-1].Role != models.AgentMessageNote {
		t.Fatalf("the turn ran the tool and was refused: %d results, %d jobs, last %+v", toolResults, len(jobs), messages[len(messages)-1])
	}

	model.release(t, world)
	if err := world.worker.RunAnswerLater(context.Background(), jobs[0], world.found, world.owner); err != nil {
		t.Fatalf("RunAnswerLater: %s", err)
	}
	world.worker.Wait()

	messages = world.messages(t, conversation.ID)
	toolResults = 0
	var opening string
	for _, message := range messages {
		if message.Role == "tool" {
			toolResults++
		}
		if message.Role == "user" && strings.HasPrefix(message.Content, models.RestartResumeMarker) {
			opening = message.Content
		}
	}
	last := messages[len(messages)-1]
	if toolResults != 1 || last.Role != "assistant" || last.Content == "" || !strings.Contains(opening, "Do not repeat a tool call whose result is already there") {
		t.Fatalf("the turn went on from the result and answered: %d results, opening %q, last %+v", toolResults, opening, last)
	}
}

// The server stopping, or the job's time running out, while the answer is
// being written puts the job back instead of finishing it.
func TestAnAnswerAfterTheLimitInterruptedIsPutBackAndAnsweredNextTime(t *testing.T) {
	t.Parallel()
	model := newStagedModel(t, 0, answerRound)
	world := newStagedWorld(t, model)
	conversation := world.conversation(t, models.AgentConversationMain)
	world.askWith(t, conversation, "Find the invoice from the plumber.", allMailGrants, false)
	jobs := world.answerLaterJobs(t)
	model.release(t, world)
	model.setHoldingOpen(true)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- world.worker.RunAnswerLater(ctx, jobs[0], world.found, world.owner) }()
	select {
	case <-model.holding:
	case <-time.After(10 * time.Second):
		t.Fatal("the answer did not begin")
	}
	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("the job is given back to the queue: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the job did not end")
	}
	world.worker.Wait()
	for _, message := range world.messages(t, conversation.ID) {
		if message.Role == models.AgentMessageNote && message.Name == string(models.NoteStopped) {
			t.Fatalf("the person did not stop it, and is not told so: %+v", message)
		}
	}

	model.setHoldingOpen(false)
	if err := world.worker.RunAnswerLater(context.Background(), jobs[0], world.found, world.owner); err != nil {
		t.Fatalf("RunAnswerLater: %s", err)
	}
	world.worker.Wait()
	messages := world.messages(t, conversation.ID)
	if last := messages[len(messages)-1]; last.Role != "assistant" || last.Content == "" {
		t.Fatalf("the next time it is answered: %+v", last)
	}
}

// A local budget that is spent defers the job to its reset instead of
// finishing it unanswered.
func TestAnAnswerAfterTheLimitWaitsForTheBudgetToReset(t *testing.T) {
	t.Parallel()
	model := newStagedModel(t, 0, answerRound)
	world := newStagedWorld(t, model)
	conversation := world.conversation(t, models.AgentConversationMain)
	world.askWith(t, conversation, "Find the invoice from the plumber.", allMailGrants, false)
	jobs := world.answerLaterJobs(t)
	model.release(t, world)
	agent.RecordUsage(world.database, world.found.ID, "", "fake:thinker", "ask", llm.Usage{PromptTokens: 100, CompletionTokens: 10})
	spent := *world.found
	spent.DailyTokens = 10

	before := model.requestCount()
	err := world.worker.RunAnswerLater(context.Background(), jobs[0], &spent, world.owner)
	var deferral *agent.Deferral
	if !errors.As(err, &deferral) || !deferral.Until.After(time.Now()) {
		t.Fatalf("the job is deferred to the reset: %v", err)
	}
	if model.requestCount() != before {
		t.Fatal("nothing was asked of the model")
	}
}

// The answer goes to the model that refused the message, not the one the
// operator would choose now: the person decided to wait.
func TestAnAnswerAfterTheLimitIsGivenByTheModelThatRefusedIt(t *testing.T) {
	t.Parallel()
	model := newStagedModel(t, 0, answerRound)
	world := newStagedWorld(t, model)
	// The person's own choice of model, which is not the default.
	world.found.AskModel = "fake:chosen"
	conversation := world.conversation(t, models.AgentConversationMain)
	world.askWith(t, conversation, "Find the invoice from the plumber.", allMailGrants, false)
	jobs := world.answerLaterJobs(t)
	if requested := model.lastRequestModel(); requested != "chosen" {
		t.Fatalf("the refused turn asked for the person's model: %q", requested)
	}

	// The choice is withdrawn while the message waits: the default would
	// now answer, and must not.
	world.found.AskModel = ""
	model.release(t, world)
	if err := world.worker.RunAnswerLater(context.Background(), jobs[0], world.found, world.owner); err != nil {
		t.Fatalf("RunAnswerLater: %s", err)
	}
	world.worker.Wait()
	if requested := model.lastRequestModel(); requested != "chosen" {
		t.Fatalf("the answer was asked of the model that refused: %q", requested)
	}
}
