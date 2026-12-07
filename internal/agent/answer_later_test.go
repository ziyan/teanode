package agent_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent"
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

func TestAMessageRefusedForWantOfAllowanceIsAnsweredAfterTheLimit(t *testing.T) {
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
	time.Sleep(1200 * time.Millisecond)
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
		t.Fatalf("the turn opens with the marker the clients and relays know: %+v", opening)
	}
	if answer.Role != "assistant" || answer.Content == "" {
		t.Fatalf("the turn answered in the same conversation: %+v", answer)
	}
}

func TestAMessageAlreadyAnsweredIsNotAnsweredAgainAfterTheLimit(t *testing.T) {
	world, isLimited := newLimitedWorld(t)
	conversation := world.conversation(t, models.AgentConversationMain)
	world.ask(t, conversation, "Find the invoice from the plumber.")
	jobs := world.answerLaterJobs(t)
	if len(jobs) != 1 {
		t.Fatalf("a job was queued: %+v", jobs)
	}

	// The provider is back and the person writes again before the job's time.
	isLimited.Store(false)
	time.Sleep(1200 * time.Millisecond)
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
