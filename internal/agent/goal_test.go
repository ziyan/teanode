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

// A goal on a conversation makes the agent take turns of its own in it.
// What each turn decides is the goal tool's last call, and these are the
// four things it can leave behind: a note with a time, a wait for the
// person, the word that it is met, and nothing at all.

// The rounds of the fake model: the goal tool, then words.
const (
	goalNoteRound = `{"id":"g1","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"goal","arguments":"{\"action\":\"note\",\"text\":\"two of five filed\",\"minutes\":45}"}}]},"finish_reason":"tool_calls"}]}
{"id":"g1","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10}}`

	goalOneMinuteRound = `{"id":"g6","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_6","function":{"name":"goal","arguments":"{\"action\":\"note\",\"text\":\"looking again soon\",\"minutes\":1}"}}]},"finish_reason":"tool_calls"}]}
{"id":"g6","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10}}`

	goalWaitRound = `{"id":"g2","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_2","function":{"name":"goal","arguments":"{\"action\":\"wait\",\"text\":\"two drafts are ready; say send or edit\"}"}}]},"finish_reason":"tool_calls"}]}
{"id":"g2","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10}}`

	goalMetRound = `{"id":"g3","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_3","function":{"name":"goal","arguments":"{\"action\":\"met\",\"text\":\"all five are filed\"}"}}]},"finish_reason":"tool_calls"}]}
{"id":"g3","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10}}`

	goalSilentRound = `{"id":"g4","model":"m","choices":[{"delta":{"content":"Nothing to do yet."},"finish_reason":"stop"}]}
{"id":"g4","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":5}}`

	// The provider falling over in the middle of the round, which is the
	// ordinary way a goal turn fails.
	goalBrokenRound = `{"error":{"message":"the provider fell over"}}`
)

// goalWorld is a person with an agent, a mailbox to send from, a main
// conversation, and, unless the goal is empty, a goal of its own that is
// already due.
type goalWorld struct {
	operations   *fakeOperations
	database     db.Database
	worker       *agent.Agent
	owner        *models.User
	found        *models.Agent
	main         *models.AgentConversation
	conversation *models.AgentConversation
	sender       *fakeMailer
	requests     *[]map[string]any
	close        func()
}

func startGoalWorld(t *testing.T, script []string, goal string) *goalWorld {
	t.Helper()
	model, requests := fakeModel(t, script)
	world := startGoalWorldOn(t, model, goal)
	world.requests = requests
	return world
}

// startGoalWorldOn is startGoalWorld with the model server the caller made.
func startGoalWorldOn(t *testing.T, model *httptest.Server, goal string) *goalWorld {
	t.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(t)

	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: model.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	// The night is not what this is about, and whether one is due depends
	// on the wall clock; left on it would answer the canned script.
	off := false
	configuration.Agent.Features.Dreaming = &off
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatalf("llm.Open: %s", err)
	}
	store, err := storage.Open(&storage.Settings{Directory: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.Open: %s", err)
	}
	worker := agent.New(&agent.Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	sender := &fakeMailer{}
	worker.SetMailer(sender)
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}})}
	worker.SetOperationsFactory(func(context.Context, *models.User) (agent.Operations, error) { return operations, nil })

	world := &goalWorld{database: database, worker: worker, sender: sender, operations: operations}
	world.close = func() {
		worker.Stop()
		model.Close()
		closeDatabase()
	}
	due := time.Now().Add(-time.Minute)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if world.owner, err = tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example", Email: "alice@example.net", Timezone: "Europe/Berlin", TimezoneMode: "fixed"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if world.found, err = tx.CreateAgent(&models.Agent{UserID: world.owner.ID, Enabled: true, Name: "Bertie", FeedDestination: models.FeedDestinationMain}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		// A granted mailbox with an address, which is what the agent
		// sends the person's notice from.
		domain, err := tx.CreateDomain(&models.Domain{Domain: "example.com"})
		if err != nil {
			t.Fatalf("CreateDomain: %s", err)
		}
		mailbox, err := tx.CreateMailbox(&models.Mailbox{UserID: world.owner.ID, Name: "Personal", Agent: &models.AgentMailbox{Granted: true}})
		if err != nil {
			t.Fatalf("CreateMailbox: %s", err)
		}
		if _, err := tx.CreateAlias(&models.Alias{DomainID: domain.ID, Pattern: "alice", Kind: models.AliasKindMailbox, MailboxID: mailbox.ID}); err != nil {
			t.Fatalf("CreateAlias: %s", err)
		}
		if world.main, err = tx.CreateAgentConversation(&models.AgentConversation{
			AgentID: world.found.ID, Kind: models.AgentConversationMain, LastAt: time.Now(),
		}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
		world.conversation = world.main
		if goal == "" {
			return
		}
		if world.conversation, err = tx.CreateAgentConversation(&models.AgentConversation{
			AgentID: world.found.ID, Kind: models.AgentConversationGoal, LastAt: time.Now(),
			Goal: goal, GoalTitle: "The goal", GoalState: models.GoalWorking, GoalNextAt: &due,
		}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
	})
	return world
}

// runGoalTurn ticks the worker and waits for the goal job to finish.
func (self *goalWorld) runGoalTurn(t *testing.T, jobs int) {
	t.Helper()
	if err := self.worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	self.worker.Wait()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var done int
		dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
			found, _ := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: self.found.ID, Kinds: []models.AgentJobKind{models.AgentJobGoal}, Statuses: []models.AgentJobStatus{models.AgentJobDone}}, nil)
			done = len(found)
		})
		if done >= jobs || time.Now().After(deadline) {
			if done < jobs {
				t.Fatalf("the goal job should have finished: %d of %d", done, jobs)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (self *goalWorld) read(t *testing.T) *models.AgentConversation {
	t.Helper()
	var after *models.AgentConversation
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		var err error
		if after, err = tx.GetAgentConversation(self.conversation.ID); err != nil {
			t.Fatalf("GetAgentConversation: %s", err)
		}
	})
	return after
}

// A goal that is due takes a turn of the agent's own in the person's own
// conversation: the check-in arrives marked as what it is, the note the
// turn left is on the conversation, and the next turn is when the tool
// asked for, within the bounds.
func TestGoalTurnNotesWhereItIsAndSchedulesTheNext(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{goalNoteRound, answerRound}, "file the invoices from last quarter")
	defer world.close()

	before := time.Now()
	world.runGoalTurn(t, 1)
	after := world.read(t)
	if after.GoalState != models.GoalWorking {
		t.Fatalf("a note leaves the goal working: %+v", after)
	}
	if after.GoalNote != "two of five filed" {
		t.Fatalf("the note should be the tool's text: %q", after.GoalNote)
	}
	if after.GoalNextAt == nil {
		t.Fatal("a note schedules the next turn")
	}
	if wait := after.GoalNextAt.Sub(before); wait < 40*time.Minute || wait > 50*time.Minute {
		t.Fatalf("the next turn should be the forty-five minutes it asked for, got %s", wait)
	}

	// The check-in is a turn of the conversation, and it says so: the
	// dashboard tells one from the person's own words by the marker.
	var messages []*models.AgentMessage
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		messages, _ = tx.ListAgentMessages(world.conversation.ID, nil)
	})
	if len(messages) == 0 || messages[0].Role != "user" || !strings.HasPrefix(messages[0].Content, models.GoalCheckInMarker) {
		t.Fatalf("the check-in should open the turn, marked: %+v", messages)
	}
	if !strings.Contains(messages[0].Content, "file the invoices from last quarter") {
		t.Fatalf("the check-in should carry the goal: %q", messages[0].Content)
	}
	// And the prompt the model was given says what the goal is and where
	// it stands, so a turn that lost the thread can find it again.
	system := (*world.requests)[0]["messages"].([]any)[0].(map[string]any)["content"].(string)
	if !strings.Contains(system, "file the invoices from last quarter") || !strings.Contains(system, "working") {
		t.Fatalf("the prompt should carry the goal and its state: %s", system)
	}
}

// A turn that needs the person stops the turns, is said once in the main
// conversation and not by mail, and their next turn in the goal's
// conversation starts it again.
func TestGoalThatWaitsResumesOnThePersonsTurn(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{goalWaitRound, answerRound}, "draft a reply to the newest mail and wait for me to say send")
	defer world.close()

	world.runGoalTurn(t, 1)
	waiting := world.read(t)
	if waiting.GoalState != models.GoalWaiting {
		t.Fatalf("the goal should be waiting for the person: %+v", waiting)
	}
	if waiting.GoalNextAt != nil {
		t.Fatalf("nothing is scheduled while it waits: %s", waiting.GoalNextAt)
	}
	if waiting.GoalNote != "two drafts are ready; say send or edit" {
		t.Fatalf("the note says what it needs: %q", waiting.GoalNote)
	}
	// A second tick queues nothing, since a goal that waits is not due,
	// and says it in the main conversation; nothing is mailed.
	if err := world.worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()
	var jobs []*models.AgentJob
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		jobs, _ = tx.ListAgentJobs(&db.AgentJobFilter{AgentID: world.found.ID, Kinds: []models.AgentJobKind{models.AgentJobGoal}}, nil)
	})
	if len(jobs) != 1 {
		t.Fatalf("a waiting goal is not queued again: %+v", jobs)
	}
	var said []*models.AgentMessage
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		said, _ = tx.ListAgentMessages(world.main.ID, nil)
	})
	if len(said) != 2 || !strings.HasPrefix(said[0].Content, models.GoalNeedsYouMarker) || !strings.Contains(said[1].Content, "two drafts are ready") {
		t.Fatalf("the main conversation hears what the goal needs: %+v", said)
	}
	var sent int
	func() {
		world.sender.mutex.Lock()
		defer world.sender.mutex.Unlock()
		sent = len(world.sender.sent)
	}()
	if sent != 0 {
		t.Fatalf("a waiting goal mails nothing: %d", sent)
	}

	// The person answers, and the goal goes back to work a minute later.
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}})}
	run, err := world.worker.Ask(&agent.AskSettings{Agent: world.found, Owner: world.owner, Operations: operations, Conversation: world.conversation, Message: "send both", Surface: "drawer"})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	collect(run)
	// What the person says in a goal's conversation is read as about the goal.
	requests := *world.requests
	system := requests[len(requests)-1]["messages"].([]any)[0].(map[string]any)["content"].(string)
	if !strings.Contains(system, "What the person writes in this conversation is about this goal") {
		t.Fatalf("the person's turn should be told their words are about the goal: %s", system)
	}
	resumed := world.read(t)
	if resumed.GoalState != models.GoalWorking || resumed.GoalNextAt == nil {
		t.Fatalf("the person's turn should start the goal again: %+v", resumed)
	}
	if wait := time.Until(*resumed.GoalNextAt); wait <= 0 || wait > 2*time.Minute {
		t.Fatalf("it should go back to work a minute from now, got %s", wait)
	}
}

// A wait of a minute is a minute: there is no floor under what the goal
// asks for.
func TestGoalWaitOfOneMinuteIsKeptAsOneMinute(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{goalOneMinuteRound, answerRound}, "tell me when the build is green")
	defer world.close()

	before := time.Now()
	world.runGoalTurn(t, 1)
	after := world.read(t)
	if after.GoalState != models.GoalWorking || after.GoalNextAt == nil {
		t.Fatalf("a note leaves the goal working: %+v", after)
	}
	if wait := after.GoalNextAt.Sub(before); wait < 50*time.Second || wait > 2*time.Minute {
		t.Fatalf("the next turn should be the one minute it asked for, got %s", wait)
	}
}

// A turn that never calls the tool said nothing about when to look again,
// so the goal keeps the wait it had: a goal just set has none behind it and
// takes the default, and one that was waiting a minute waits a minute.
func TestGoalTurnThatSaysNothingKeepsItsWait(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{goalSilentRound}, "tell me when the build is green")
	defer world.close()

	before := time.Now()
	world.runGoalTurn(t, 1)
	after := world.read(t)
	if after.GoalState != models.GoalWorking || after.GoalNextAt == nil {
		t.Fatalf("a silent turn leaves the goal working: %+v", after)
	}
	if wait := after.GoalNextAt.Sub(before); wait < 25*time.Minute || wait > 35*time.Minute {
		t.Fatalf("the next turn should be the default thirty minutes away, got %s", wait)
	}

	// The same goal, now with a minute behind it: it was last set ten
	// minutes ago to look nine minutes ago, and is due.
	world = startGoalWorld(t, []string{goalSilentRound}, "tell me when the build is green")
	defer world.close()
	dbtest.Exec(t, world.database, `UPDATE "agent_conversation" SET "modified_at" = now() - interval '10 minutes', "goal_next_at" = now() - interval '9 minutes' WHERE "id" = '`+world.conversation.ID+`'`)
	before = time.Now()
	world.runGoalTurn(t, 1)
	after = world.read(t)
	if after.GoalNextAt == nil {
		t.Fatalf("a silent turn leaves the goal a next turn: %+v", after)
	}
	if wait := after.GoalNextAt.Sub(before); wait < 50*time.Second || wait > 2*time.Minute {
		t.Fatalf("the next turn should keep the minute it had, got %s", wait)
	}
}

// A note the server wrote to hold a goal back is over once the goal takes
// a turn again, even one that says nothing; a note the goal wrote itself
// stays until it writes another.
func TestGoalTurnClearsTheNoteThatHeldItBack(t *testing.T) {
	t.Parallel()
	for _, held := range []struct {
		note      string
		isCleared bool
	}{
		{"the daily budget of 1000 tokens is used up", true},
		{"the last turn failed: the provider fell over", true},
		{"two of five filed", false},
	} {
		world := startGoalWorld(t, []string{goalSilentRound}, "tell me when the build is green")
		dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
			if _, err := tx.UpdateAgentConversation(world.conversation.ID, func(conversation *models.AgentConversation) error {
				conversation.GoalNote = held.note
				return nil
			}); err != nil {
				t.Fatalf("UpdateAgentConversation: %s", err)
			}
		})
		world.runGoalTurn(t, 1)
		after := world.read(t)
		world.close()
		if isCleared := after.GoalNote == ""; isCleared != held.isCleared {
			t.Fatalf("%q after a silent turn is %q", held.note, after.GoalNote)
		}
	}
}

// A turn that failed moves the goal on and finishes the job.
//
// It used to return the failure, so the queue retried the job up to five
// times and each retry was another whole model turn against whatever had
// just gone wrong -- a provider having a bad minute cost five turns. Now
// the goal waits as a silent turn does, and the note says what happened,
// which is what the person sees in the drawer.
func TestGoalTurnThatFailedIsNotRetried(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{goalBrokenRound}, "watch the deploy")
	defer world.close()

	before := time.Now()
	world.runGoalTurn(t, 1)

	after := world.read(t)
	if after.GoalState != models.GoalWorking || after.GoalNextAt == nil {
		t.Fatalf("a failed turn leaves the goal working: %+v", after)
	}
	if !strings.HasPrefix(after.GoalNote, "the last turn failed: ") {
		t.Fatalf("the note should say what went wrong: %q", after.GoalNote)
	}
	if wait := after.GoalNextAt.Sub(before); wait < 25*time.Minute || wait > 35*time.Minute {
		t.Fatalf("the next turn should be the default thirty minutes away, got %s", wait)
	}
	// The job finished rather than being queued again, so the run counts
	// against the budget the same as any other.
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		jobs, err := tx.ListAgentJobs(&db.AgentJobFilter{
			AgentID: world.found.ID, Kinds: []models.AgentJobKind{models.AgentJobGoal},
		}, nil)
		if err != nil {
			t.Fatalf("ListAgentJobs: %s", err)
		}
		if len(jobs) != 1 {
			t.Fatalf("one job, not one per retry: %d", len(jobs))
		}
		if jobs[0].Status != models.AgentJobDone {
			t.Fatalf("the job is done, not left to be tried again: %q", jobs[0].Status)
		}
		if jobs[0].Attempts != 1 {
			t.Fatalf("and was attempted once: %d", jobs[0].Attempts)
		}
	})
}

// There is no share of the day for goals to spend: a goal whose turns have
// already used three quarters of the person's day takes its turn, and is not
// put off till tomorrow.
func TestGoalIsNotHeldBackByWhatGoalsSpentToday(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{goalNoteRound, answerRound}, "watch the deploy")
	defer world.close()

	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		// The default day is two hundred thousand tokens.
		if err := tx.PutAgentUsage(&db.AgentUsage{
			AgentID: world.found.ID, Model: "fake:thinker", Kind: string(models.AgentJobGoal),
			At: agent.DayStart(world.owner, time.Now()).Add(time.Minute), Values: []uint64{150000, 0, 0, 0, 1},
		}); err != nil {
			t.Fatalf("PutAgentUsage: %s", err)
		}
	})
	world.runGoalTurn(t, 1)

	after := world.read(t)
	if after.GoalState != models.GoalWorking || after.GoalNote != "two of five filed" {
		t.Fatalf("the goal took its turn: %+v", after)
	}
	if len(*world.requests) == 0 {
		t.Fatal("the model was never asked")
	}
}

// In a goal's own turn, show with no goal named shows that goal: the turn
// is about it, and asking which goal sent the model back to list.
func TestGoalShowInItsOwnTurnShowsThatGoal(t *testing.T) {
	t.Parallel()
	showRound := `{"id":"g5","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_5","function":{"name":"goal","arguments":"{\"action\":\"show\"}"}}]},"finish_reason":"tool_calls"}]}
{"id":"g5","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10}}`
	world := startGoalWorld(t, []string{showRound, goalMetRound, answerRound}, "file the invoices from last quarter")
	defer world.close()

	world.runGoalTurn(t, 1)
	shown := ""
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		messages, err := tx.ListAgentMessages(world.read(t).ID, nil)
		if err != nil {
			t.Fatalf("ListAgentMessages: %s", err)
		}
		for _, message := range messages {
			if message.ToolCallID == "call_5" {
				shown = message.Content
			}
		}
	})
	if strings.Contains(shown, "which goal") {
		t.Fatalf("show in a goal's own turn asked which goal: %q", shown)
	}
	world.operations.mutex.Lock()
	defer world.operations.mutex.Unlock()
	isAsked := false
	for _, document := range world.operations.documents {
		isAsked = isAsked || strings.Contains(document, "GetAgentGoal")
	}
	if !isAsked {
		t.Fatalf("show in a goal's own turn never read the goal: %v", world.operations.documents)
	}
}

// A goal that is met is over: nothing is scheduled, the person is told,
// and the words stay on the conversation until they clear them.
func TestGoalThatIsMetEndsTheTurns(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{goalMetRound, answerRound}, "file the invoices from last quarter")
	defer world.close()

	world.runGoalTurn(t, 1)
	after := world.read(t)
	if after.GoalState != models.GoalMet || after.GoalNextAt != nil {
		t.Fatalf("a met goal schedules nothing more: %+v", after)
	}
	if after.Goal == "" || after.GoalNote != "all five are filed" {
		t.Fatalf("the goal and its closing word stay: %+v", after)
	}
	var sent int
	var subject string
	func() {
		world.sender.mutex.Lock()
		defer world.sender.mutex.Unlock()
		sent = len(world.sender.sent)
		subject = ""
		if sent > 0 {
			subject = world.sender.sent[0].Subject
		}
	}()
	// Not mailed about: a goal that is met is read in the drawer when the
	// person next looks, and the maintainer asked not to be written to.
	if sent != 0 {
		t.Fatalf("a met goal is not mailed about: %d %q", sent, subject)
	}
	if err := world.worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()
	var jobs []*models.AgentJob
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		jobs, _ = tx.ListAgentJobs(&db.AgentJobFilter{AgentID: world.found.ID, Kinds: []models.AgentJobKind{models.AgentJobGoal}}, nil)
	})
	if len(jobs) != 1 {
		t.Fatalf("a met goal is never queued again: %+v", jobs)
	}
}

// A goal does not stall: after a hundred turns of its own with no word from
// the person it takes the next one, and the person is not asked to restart
// it. What bounds a goal that is never met is the daily and monthly cost
// limits, which wait it out.
func TestGoalDoesNotStallAfterManyTurnsAlone(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{goalNoteRound, answerRound}, "watch the deploy")
	defer world.close()

	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		for turn := 0; turn < 100; turn++ {
			job, err := tx.EnqueueAgentJob(&models.AgentJob{AgentID: world.found.ID, Kind: models.AgentJobGoal, SubjectID: world.conversation.ID})
			if err != nil {
				t.Fatalf("EnqueueAgentJob: %s", err)
			}
			claimed, err := tx.ClaimAgentJobs("fixture", 1, time.Now())
			if err != nil || len(claimed) != 1 || claimed[0].ID != job.ID {
				t.Fatalf("claim fixture job: %v", err)
			}
			if _, err := tx.FinishAgentJob(job.ID, claimed[0].ClaimID, &db.AgentJobOutcome{JobStatus: models.AgentJobDone, FinishedAt: time.Now()}); err != nil {
				t.Fatalf("FinishAgentJob: %s", err)
			}
		}
	})
	world.runGoalTurn(t, 101)

	after := world.read(t)
	if after.GoalState != models.GoalWorking || after.GoalNextAt == nil {
		t.Fatalf("the goal goes on working: %+v", after)
	}
	if after.GoalNote != "two of five filed" {
		t.Fatalf("the turn ran and left its note, not a stall: %q", after.GoalNote)
	}
	if len(*world.requests) == 0 {
		t.Fatal("a goal past twenty-four turns asks the model")
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		messages, err := tx.ListAgentMessages(world.conversation.ID, nil)
		if err != nil {
			t.Fatalf("ListAgentMessages: %s", err)
		}
		for _, message := range messages {
			if message.Role == models.AgentMessageNote && models.AgentNoteKind(message.Name) == models.NoteGoalStalled {
				t.Fatalf("a stall was written into the transcript: %+v", message)
			}
		}
	})
}

// Setting a goal makes it due at once, so the sweep queues its job while
// the person's own turn -- the one that set it -- is still going, and that
// turn may yet tell it to wait. The goal's job does not start a second
// turn beside theirs: it is put back without counting against the caps,
// and when it comes back after their turn it reads the goal again, finds
// it waiting on what they were just asked, and runs nothing.
func TestGoalWaitsForTheTurnRunningInItsConversation(t *testing.T) {
	t.Parallel()
	world := startGoalWorld(t, []string{deleteRound, goalWaitRound, answerRound}, "sort out the plumber's invoice with me")
	defer world.close()

	// The person's turn, held open on a confirmation card.
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailRead}, {Permission: models.PermissionMailWrite}})}
	run, err := world.worker.Ask(&agent.AskSettings{Agent: world.found, Owner: world.owner, Operations: operations, Conversation: world.conversation, Message: "delete it for good, then wait for me", Surface: "drawer"})
	if err != nil {
		t.Fatalf("Ask: %s", err)
	}
	events, unsubscribe := run.Subscribe()
	defer unsubscribe()
	var confirmation *agent.Event
	for event := range events {
		if event.Kind == agent.EventConfirmation {
			copied := event
			confirmation = &copied
			break
		}
	}
	if confirmation == nil {
		t.Fatal("the person's turn should be waiting on a card")
	}

	// The goal's job comes due meanwhile. Not Wait: that would wait for
	// the person's turn too.
	listGoalJobs := func() []*models.AgentJob {
		var jobs []*models.AgentJob
		dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
			jobs, _ = tx.ListAgentJobs(&db.AgentJobFilter{AgentID: world.found.ID, Kinds: []models.AgentJobKind{models.AgentJobGoal}}, nil)
		})
		return jobs
	}
	before := time.Now()
	if err := world.worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	var jobs []*models.AgentJob
	for {
		jobs = listGoalJobs()
		if len(jobs) == 1 && jobs[0].Attempts == 1 && jobs[0].Status == models.AgentJobQueued || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(jobs) != 1 || jobs[0].Status != models.AgentJobQueued || jobs[0].Attempts != 1 || jobs[0].FailureCount != 0 {
		t.Fatalf("the goal's job should be put back, not done or failed: %+v", jobs)
	}
	if jobs[0].NotBefore == nil || jobs[0].NotBefore.Sub(before) < 30*time.Second || jobs[0].NotBefore.Sub(before) > 2*time.Minute {
		t.Fatalf("the job should come back in about a minute: %v", jobs[0].NotBefore)
	}
	if count := len(*world.requests); count != 1 {
		t.Fatalf("only the person's turn has asked the model anything: %d requests", count)
	}

	// Their turn goes on: they decline the card, and the turn says the
	// goal waits for them.
	if !run.Resolve(confirmation.CallID, false) {
		t.Fatal("the card should be open")
	}
	for event := range events {
		if event.Kind == agent.EventDone {
			break
		}
	}
	waiting := world.read(t)
	if waiting.GoalState != models.GoalWaiting {
		t.Fatalf("the person's own turn told the goal to wait, and that stands after it: %+v", waiting)
	}

	// The job comes back after its minute and finds nothing owed.
	requestsBefore := len(*world.requests)
	if err := world.worker.TickAt(context.Background(), time.Now().Add(2*time.Minute)); err != nil {
		t.Fatalf("TickAt: %s", err)
	}
	world.worker.Wait()
	deadline = time.Now().Add(15 * time.Second)
	for {
		jobs = listGoalJobs()
		if len(jobs) == 1 && jobs[0].Status == models.AgentJobDone || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(jobs) != 1 || jobs[0].Status != models.AgentJobDone {
		t.Fatalf("the job should finish with nothing to do: %+v", jobs)
	}
	if count := len(*world.requests); count != requestsBefore {
		t.Fatalf("a goal waiting for the person takes no turn: %d requests, %d before", count, requestsBefore)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		messages, _ := tx.ListAgentMessages(world.conversation.ID, nil)
		for _, message := range messages {
			if strings.HasPrefix(message.Content, models.GoalCheckInMarker) {
				t.Fatalf("no check-in should be in the conversation: %q", message.Content)
			}
		}
	})
}

// A provider out of allowance refuses before the model says anything. The
// goal is not moved on to its next time, the mail it was told about is not
// forgotten, and the job is queued for the reset with no failure against it.
func TestGoalOnSetTimesKeepsItsOccurrenceAndMailWhenTheProviderIsOutOfAllowance(t *testing.T) {
	t.Parallel()
	requestCount := 0
	model := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requestCount++
		writer.Header().Set("Retry-After", "600")
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached for the fixture","type":"rate_limit_exceeded"}}`))
	}))
	defer model.Close()
	world := startGoalWorldOn(t, model, "send the weekly summary")
	defer world.close()
	arrival := models.AgentGoalArrival{MailboxItemID: "item-one", From: "someone@example.net", Subject: "Weekly numbers", ReceivedAt: time.Now()}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if _, err := tx.UpdateAgentConversation(world.conversation.ID, func(changing *models.AgentConversation) error {
			changing.GoalTimes = []string{"0 8 * * *"}
			changing.GoalMailArrivals = []models.AgentGoalArrival{arrival}
			return nil
		}); err != nil {
			t.Fatalf("UpdateAgentConversation: %s", err)
		}
	})
	before := world.read(t)

	if err := world.worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()

	after := world.read(t)
	if len(after.GoalMailArrivals) != 1 || after.GoalMailArrivals[0].MailboxItemID != arrival.MailboxItemID {
		t.Fatalf("the mail the turn was told about was forgotten: %+v", after.GoalMailArrivals)
	}
	if after.GoalNextAt == nil || before.GoalNextAt == nil || !after.GoalNextAt.Equal(*before.GoalNextAt) {
		t.Fatalf("the occurrence was moved on to its next time: before %v, after %v", before.GoalNextAt, after.GoalNextAt)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		jobs, err := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: world.found.ID, Kinds: []models.AgentJobKind{models.AgentJobGoal}}, nil)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("one goal job: %v %s", jobs, err)
		}
		if jobs[0].Status != models.AgentJobQueued || jobs[0].FailureCount != 0 || jobs[0].NotBefore == nil || jobs[0].NotBefore.Before(time.Now().Add(9*time.Minute)) {
			t.Fatalf("the job should wait for the reset with no failure: status %q, failures %d, not before %v", jobs[0].Status, jobs[0].FailureCount, jobs[0].NotBefore)
		}
	})
	if requestCount != 1 {
		t.Fatalf("the provider was asked %d times", requestCount)
	}
}

// A goal that keeps its own cadence also waits for the reset, rather than
// writing the failure note and waiting out its interval.
func TestWorkingGoalWaitsForTheResetWhenTheProviderIsOutOfAllowance(t *testing.T) {
	t.Parallel()
	model := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Retry-After", "600")
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached for the fixture","type":"rate_limit_exceeded"}}`))
	}))
	defer model.Close()
	world := startGoalWorldOn(t, model, "watch the deploy")
	defer world.close()

	if err := world.worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()

	after := world.read(t)
	if strings.HasPrefix(after.GoalNote, "the last turn failed: ") {
		t.Fatalf("a limit is not the turn failing: %q", after.GoalNote)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		jobs, _ := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: world.found.ID, Kinds: []models.AgentJobKind{models.AgentJobGoal}}, nil)
		if len(jobs) != 1 || jobs[0].Status != models.AgentJobQueued || jobs[0].FailureCount != 0 || jobs[0].NotBefore == nil {
			t.Fatalf("the job should be queued for the reset: %+v", jobs)
		}
	})
}
