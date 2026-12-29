package agent_test

import (
	"context"
	"fmt"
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

// speakFirstWorld is a worker with a fake model, and a person whose agent
// was switched on and never written to.
type speakFirstWorld struct {
	database db.Database
	worker   *agent.Agent
	// operations is what the worker acts as the person with; a test changes
	// its permissions.
	operations *fakeOperations
	owner      *models.User
	agent      *models.Agent
	requests   *[]map[string]any
	fileStore  storage.Storage
}

// store is the file store the worker keeps files in.
func (self *speakFirstWorld) store() storage.Storage { return self.fileStore }

func newSpeakFirstWorld(t *testing.T) *speakFirstWorld {
	t.Helper()
	model, requests := fakeModel(t, []string{`{"id":"s1","model":"m","choices":[{"delta":{"content":"Hello, I am your new agent. What would you like to call me?"},"finish_reason":"stop"}]}
{"id":"s1","choices":[],"usage":{"prompt_tokens":30,"completion_tokens":5}}`})
	t.Cleanup(model.Close)
	world := newSpeakFirstWorldOn(t, model)
	world.requests = requests
	return world
}

// newSpeakFirstWorldOn is newSpeakFirstWorld with the model server the caller
// made.
func newSpeakFirstWorldOn(t *testing.T, model *httptest.Server) *speakFirstWorld {
	t.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	t.Cleanup(closeDatabase)
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: model.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	// No night: whether one is due depends on the wall clock.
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
	operations := &fakeOperations{permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}
	worker.SetOperationsFactory(func(ctx context.Context, owner *models.User) (agent.Operations, error) { return operations, nil })
	world := &speakFirstWorld{database: database, worker: worker, operations: operations, fileStore: store}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if world.owner, err = tx.CreateUser(&models.User{Username: "robin", Timezone: "UTC", TimezoneMode: "fixed"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if world.agent, err = tx.CreateAgent(&models.Agent{UserID: world.owner.ID, Enabled: true, FeedDestination: models.FeedDestinationMain}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
	})
	return world
}

// tick runs one pass of the worker and waits for what it started.
func (self *speakFirstWorld) tick(t *testing.T) {
	t.Helper()
	if err := self.worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	self.worker.Wait()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var open int64
		dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
			open, _ = tx.CountAgentJobs(&db.AgentJobFilter{AgentID: self.agent.ID, Kinds: []models.AgentJobKind{models.AgentJobSpeakFirst}, Statuses: []models.AgentJobStatus{models.AgentJobQueued, models.AgentJobRunning}})
		})
		if open == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the speak_first job did not finish")
}

func (self *speakFirstWorld) speakFirstJobs(t *testing.T) []*models.AgentJob {
	t.Helper()
	var jobs []*models.AgentJob
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		jobs, _ = tx.ListAgentJobs(&db.AgentJobFilter{AgentID: self.agent.ID, Kinds: []models.AgentJobKind{models.AgentJobSpeakFirst}}, nil)
	})
	return jobs
}

// A person who has the dashboard open and has never written to their new
// agent is greeted in the main conversation, by a turn the agent opened
// with a message of its own; once, not at every tick.
func TestTheAgentIntroducesItselfToAPersonWhoIsThere(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now())
	world.tick(t)

	jobs := world.speakFirstJobs(t)
	if len(jobs) != 1 || jobs[0].SubjectID != agent.SpeakFirstOnboarding || jobs[0].Status != models.AgentJobDone {
		t.Fatalf("one onboarding job, done: %+v", jobs)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		main, _ := tx.ListAgentConversations(world.agent.ID, []models.AgentConversationKind{models.AgentConversationMain}, nil)
		if len(main) != 1 {
			t.Fatalf("the greeting is in the main conversation: %d", len(main))
		}
		messages, _ := tx.ListAgentMessages(main[0].ID, nil)
		if len(messages) != 2 || !strings.HasPrefix(messages[0].Content, models.SpeakFirstMarker) || !strings.Contains(messages[1].Content, "What would you like to call me?") {
			t.Fatalf("the turn opened by the agent's own marked message: %+v", messages)
		}
		if spoke, _ := tx.LastAgentPersonWordAt(world.agent.ID); spoke != nil {
			t.Fatalf("the agent's message is not the person's: %v", spoke)
		}
		after, _ := tx.GetAgent(world.agent.ID)
		if after.SpokeFirstAt == nil || after.OnboardedAt != nil {
			t.Fatalf("spoken first, introduction still open: %+v", after)
		}
	})
	if request := fmt.Sprint((*world.requests)[0]["messages"]); !strings.Contains(request, "<introduction>") {
		t.Fatal("the introduction's overlay says what is still to ask")
	}

	// The next tick leaves it be: the greeting is waiting for an answer.
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now().Add(2*time.Minute))
	if err := world.worker.TickAt(context.Background(), time.Now().Add(2*time.Minute)); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 {
		t.Fatalf("introduced once: %+v", jobs)
	}
}

// A main conversation the person opened before anything was said in it
// has no surface yet; the greeting goes into it all the same.
func TestTheAgentIntroducesItselfInAConversationNobodyHasSpokenIn(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if _, err := tx.CreateAgentConversation(&models.AgentConversation{AgentID: world.agent.ID, Kind: models.AgentConversationMain, LastAt: time.Now()}); err != nil {
			t.Fatalf("CreateAgentConversation: %s", err)
		}
	})
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now())
	world.tick(t)

	jobs := world.speakFirstJobs(t)
	if len(jobs) != 1 || jobs[0].Status != models.AgentJobDone {
		t.Fatalf("one onboarding job, done: %+v", jobs)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		main, _ := tx.ListAgentConversations(world.agent.ID, []models.AgentConversationKind{models.AgentConversationMain}, nil)
		if len(main) != 1 {
			t.Fatalf("one main conversation: %d", len(main))
		}
		if main[0].Surface != "" {
			t.Fatalf("the agent's own turn leaves the surface to the person: %q", main[0].Surface)
		}
		if messages, _ := tx.ListAgentMessages(main[0].ID, nil); len(messages) != 2 {
			t.Fatalf("the greeting was said: %+v", messages)
		}
	})
}

// Somebody who arrives just after the agent looked is greeted at the next
// tick, not a minute later: the page that reloads after the restart that
// switched the agent on reports itself a moment after the first look.
func TestTheAgentGreetsSomebodyWhoArrivesWithoutWaitingAMinute(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	world.tick(t)
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("nobody there, nobody greeted: %+v", jobs)
	}
	later := time.Now().Add(5 * time.Second)
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", later)
	if err := world.worker.TickAt(context.Background(), later); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 || jobs[0].SubjectID != agent.SpeakFirstOnboarding {
		t.Fatalf("greeted at the next tick: %+v", jobs)
	}
}

// Nobody there, nobody greeted.
func TestTheAgentDoesNotSpeakFirstToSomebodyWhoIsAway(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	// No report at all; then a hidden tab; then a visible one that
	// reported long ago.
	world.tick(t)
	world.worker.ReportPresence(world.owner.ID, "", false, 0, "", time.Now())
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now().Add(-10*time.Minute))
	if err := world.worker.TickAt(context.Background(), time.Now().Add(2*time.Minute)); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("nobody was there to read it: %+v", jobs)
	}
}

// Somebody who has already written to their agent knows it: they are not
// greeted as a newcomer, and the introduction is over.
func TestTheAgentDoesNotIntroduceItselfToSomebodyItKnows(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		main, err := tx.CreateAgentConversation(&models.AgentConversation{AgentID: world.agent.ID, Kind: models.AgentConversationMain, Surface: "drawer", LastAt: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.AppendAgentMessage(&models.AgentMessage{ConversationID: main.ID, Role: "user", Content: "what is on today?"}); err != nil {
			t.Fatal(err)
		}
	})
	// Present, but quiet for less than half an hour: nothing yet.
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now())
	world.tick(t)
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("not while they are talking: %+v", jobs)
	}
	// An hour later, still nothing, and the introduction is marked over.
	later := time.Now().Add(time.Hour)
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", later)
	if err := world.worker.TickAt(context.Background(), later); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("somebody who wrote is not greeted: %+v", jobs)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		after, _ := tx.GetAgent(world.agent.ID)
		if after.OnboardedAt == nil {
			t.Fatal("the introduction is over for somebody who already wrote")
		}
	})
}

// A snoozed agent keeps quiet, and asked from the command line it speaks
// anyway: the rules are for the times nobody asked.
func TestNotNowKeepsTheAgentQuietUnlessAsked(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	until := time.Now().Add(time.Hour)
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if err := tx.MarkAgentSpokeFirst(world.agent.ID, nil, nil, &until); err != nil {
			t.Fatal(err)
		}
	})
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now())
	world.tick(t)
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("snoozed: %+v", jobs)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		found, _ := tx.GetAgent(world.agent.ID)
		if err := world.worker.SpeakFirstNow(tx, found, "a reason nobody has"); err == nil {
			t.Fatal("an unknown reason is refused")
		}
		if err := world.worker.SpeakFirstNow(tx, found, agent.SpeakFirstOnboarding); err != nil {
			t.Fatal(err)
		}
	})
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 || jobs[0].SubjectID != agent.SpeakFirstOnboarding+":asked" {
		t.Fatalf("asked for, it is queued, marked as asked for: %+v", jobs)
	}
}

// A memory check is asked for once memory holds enough about the person,
// they have been introduced, and checks are on; after a check, the next is
// asked for once as many facts again were filed since its last question.
func TestAMemoryCheckIsAskedForWhenMemoryKnowsEnough(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	var self *models.AgentNode
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		now := time.Now()
		if err := tx.MarkAgentSpokeFirst(world.agent.ID, nil, &now, nil); err != nil {
			t.Fatal(err)
		}
		var err error
		if self, err = tx.PutAgentNode(&models.AgentNode{AgentID: world.agent.ID, Path: "self", Kind: models.NodeSelf, Name: "Robin"}); err != nil {
			t.Fatal(err)
		}
		for index := 0; index < 99; index++ {
			if _, err := tx.AddAgentFact(&models.AgentFact{AgentID: world.agent.ID, NodeID: self.ID, Kind: models.FactPlain, Text: fmt.Sprintf("Robin has kept tomato plant number %d.", index)}); err != nil {
				t.Fatal(err)
			}
		}
	})
	present := func(at time.Time) {
		world.worker.ReportPresence(world.owner.ID, "", true, 0, "", at)
		if err := world.worker.TickAt(context.Background(), at); err != nil {
			t.Fatalf("Tick: %s", err)
		}
		world.worker.Wait()
	}
	present(time.Now())
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("ninety-nine facts are not enough: %+v", jobs)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if _, err := tx.AddAgentFact(&models.AgentFact{AgentID: world.agent.ID, NodeID: self.ID, Kind: models.FactPlain, Text: "Robin keeps bees."}); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.CreateAgentEvaluationQuestion(&models.AgentEvaluationQuestion{AgentID: world.agent.ID, QuestionText: "What does Robin keep?", QuestionState: models.EvaluationQuestionAsked}); err != nil {
			t.Fatal(err)
		}
	})
	present(time.Now().Add(2 * time.Minute))
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("a question was put today: %+v", jobs)
	}
	world.tick(t)
	present(time.Now().Add(4 * time.Minute))
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("nothing new was filed since the last question: %+v", jobs)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		for index := 0; index < 100; index++ {
			if _, err := tx.AddAgentFact(&models.AgentFact{AgentID: world.agent.ID, NodeID: self.ID, Kind: models.FactPlain, Text: fmt.Sprintf("Robin has planted bean row number %d.", index)}); err != nil {
				t.Fatal(err)
			}
		}
	})
	present(time.Now().Add(40 * time.Minute))
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 {
		t.Fatalf("a hundred new facts ask for a second check: %+v", jobs)
	}
}

// A memory check that puts no question is nudged once, and only once:
// the person asked for it and would otherwise see the drawer open on
// nothing.
func TestAMemoryCheckThatAsksNothingIsNudgedOnce(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		now := time.Now()
		if err := tx.MarkAgentSpokeFirst(world.agent.ID, nil, &now, nil); err != nil {
			t.Fatal(err)
		}
		found, _ := tx.GetAgent(world.agent.ID)
		if err := world.worker.SpeakFirstNow(tx, found, agent.SpeakFirstMemoryCheck); err != nil {
			t.Fatal(err)
		}
	})
	world.tick(t)
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		main, _ := tx.ListAgentConversations(world.agent.ID, []models.AgentConversationKind{models.AgentConversationMain}, nil)
		messages, _ := tx.ListAgentMessages(main[0].ID, nil)
		checkIns := 0
		for _, message := range messages {
			if message.Role == "user" && strings.HasPrefix(message.Content, models.SpeakFirstMarker) {
				checkIns++
			}
		}
		if checkIns != 2 {
			t.Fatalf("the check-in and one nudge, not %d: %+v", checkIns, messages)
		}
	})
}

// A phone connected after the introduction is shown around once, in the
// main conversation, with only what the server has on.
func TestANewPhoneIsShownAroundOnce(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	// The person may use Location, so the tour offers it.
	world.operations.permissions = models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}, {Permission: models.PermissionLocationUse}})
	now := time.Now()
	var phone *models.AgentPhone
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if err := tx.MarkAgentSpokeFirst(world.agent.ID, nil, &now, nil); err != nil {
			t.Fatalf("MarkAgentSpokeFirst: %s", err)
		}
		var err error
		if phone, err = tx.PutAgentPhone(&models.AgentPhone{AgentID: world.agent.ID, ClientID: "a-phone-client", PhoneName: "A test phone"}); err != nil {
			t.Fatalf("PutAgentPhone: %s", err)
		}
	})
	// The phone is signed in: its client holds a token.
	if _, err := world.database.CreateAuthorizedToken(&models.Token{
		UserID: world.owner.ID, Name: "A test phone", ClientID: "a-phone-client", ExpiresAt: time.Now().Add(time.Hour),
	}, "a-key-hash", "a-refresh-hash"); err != nil {
		t.Fatalf("CreateAuthorizedToken: %s", err)
	}
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now())
	world.tick(t)

	jobs := world.speakFirstJobs(t)
	if len(jobs) != 1 || jobs[0].SubjectID != agent.SpeakFirstPhoneTour || jobs[0].Status != models.AgentJobDone {
		t.Fatalf("one phone tour, done: %+v", jobs)
	}
	request := fmt.Sprint((*world.requests)[0]["messages"])
	for _, want := range []string{"A test phone", "Show them around it", "Share button", "Ask TeaNode", "question of one ask_user call", "offered once", "Location: the app can record the places they go", "set_up action"} {
		if !strings.Contains(request, want) {
			t.Errorf("the tour's message says %q", want)
		}
	}
	// Nothing the server has off: no mailbox, no voice, no computer.
	for _, unwanted := range []string{"set_up_phone_mail", "Calling you", "coding sessions"} {
		if strings.Contains(request, unwanted) {
			t.Errorf("the tour offers %q, which is not on here", unwanted)
		}
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		after, _ := tx.GetAgentPhone(world.agent.ID, phone.ID)
		if after == nil || after.TouredAt == nil {
			t.Fatalf("the phone is marked shown around: %+v", after)
		}
	})

	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now().Add(2*time.Minute))
	if err := world.worker.TickAt(context.Background(), time.Now().Add(2*time.Minute)); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 {
		t.Fatalf("shown around once: %+v", jobs)
	}

	// Signed out and in again: the same phone, as a new record with a new
	// client. It is not shown around again.
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if _, err := tx.PutAgentPhone(&models.AgentPhone{AgentID: world.agent.ID, ClientID: "a-phone-client-again", PhoneName: "A test phone"}); err != nil {
			t.Fatalf("PutAgentPhone: %s", err)
		}
	})
	if _, err := world.database.CreateAuthorizedToken(&models.Token{
		ID: "a-phone-token-again", UserID: world.owner.ID, Name: "A test phone", ClientID: "a-phone-client-again", ExpiresAt: time.Now().Add(time.Hour),
	}, "another-key-hash", "another-refresh-hash"); err != nil {
		t.Fatalf("CreateAuthorizedToken: %s", err)
	}
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now().Add(4*time.Minute))
	if err := world.worker.TickAt(context.Background(), time.Now().Add(4*time.Minute)); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 {
		t.Fatalf("the same phone signed in again was shown around again: %+v", jobs)
	}
}

// A trip on the calendar is a reason to speak, found before any job is
// queued, so nothing is queued for somebody with no trip.
func TestATripOnTheCalendarIsAReasonToSpeakFirst(t *testing.T) {
	t.Parallel()
	world := newSpeakFirstWorld(t)
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		now := time.Now()
		if err := tx.MarkAgentSpokeFirst(world.agent.ID, nil, &now, nil); err != nil {
			t.Fatal(err)
		}
	})
	starts := time.Now().UTC().Add(24 * time.Hour).Truncate(24 * time.Hour)
	world.operations.answers = map[string]string{
		"ListCalendars {":    `{"ListCalendars":[{"id":"own","agentGranted":true,"calendarKind":"events","shareLevel":"owner"}]}`,
		"ListCalendarEvents": fmt.Sprintf(`{"ListCalendarEvents":[{"id":"event","summary":"Lake weekend","location":"Example Lake","allDay":true,"startsAt":%q,"endsAt":%q}]}`, starts.Format(time.RFC3339), starts.Add(72*time.Hour).Format(time.RFC3339)),
	}
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now())
	world.tick(t)
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 || jobs[0].SubjectID != agent.SpeakFirstTrip {
		t.Fatalf("the trip is a reason to speak: %+v", jobs)
	}
}

// tripOnTheCalendar answers a calendar with a trip starting at starts.
func tripOnTheCalendar(starts time.Time) map[string]string {
	return map[string]string{
		"ListCalendars {":    `{"ListCalendars":[{"id":"own","agentGranted":true,"calendarKind":"events","shareLevel":"owner"}]}`,
		"ListCalendarEvents": fmt.Sprintf(`{"ListCalendarEvents":[{"id":"event","summary":"Lake weekend","location":"Example Lake","allDay":true,"startsAt":%q,"endsAt":%q}]}`, starts.Format(time.RFC3339), starts.Add(72*time.Hour).Format(time.RFC3339)),
	}
}

// awayWorld is somebody with no app or dashboard in front of them, who has
// spoken before and has a trip tomorrow, and whose night is quietStart to
// quietEnd.
func awayWorld(t *testing.T, hasPhone bool, quietStart, quietEnd string) *speakFirstWorld {
	t.Helper()
	world := newSpeakFirstWorld(t)
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		now := time.Now()
		if err := tx.MarkAgentSpokeFirst(world.agent.ID, nil, &now, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.UpdateAgent(world.agent.ID, func(found *models.Agent) error {
			found.AlertQuietStart, found.AlertQuietEnd = quietStart, quietEnd
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if !hasPhone {
			return
		}
		phone, err := tx.PutAgentPhone(&models.AgentPhone{
			AgentID: world.agent.ID, ClientID: "a-phone-client", PhoneName: "A test phone", PushRegistration: "registration", PayloadKey: "key",
			NotificationKinds: []string{models.NotificationMessage},
		})
		if err != nil {
			t.Fatal(err)
		}
		// Shown around already: a new phone's tour comes before a trip.
		if _, err := tx.MarkAgentPhoneToured(phone.ID, now); err != nil {
			t.Fatal(err)
		}
	})
	if hasPhone {
		// A phone is seen only while its client is signed in.
		if _, err := world.database.CreateAuthorizedToken(&models.Token{
			UserID: world.owner.ID, Name: "A test phone", ClientID: "a-phone-client", ExpiresAt: time.Now().Add(time.Hour),
		}, "a-key-hash", "a-refresh-hash"); err != nil {
			t.Fatal(err)
		}
	}
	world.operations.answers = tripOnTheCalendar(time.Now().UTC().Add(24 * time.Hour).Truncate(24 * time.Hour))
	return world
}

// The person need not have the app open: what the agent says reaches their
// phone. A quiet hour that starts where it ends is no night at all.
func TestTheAgentSpeaksToSomebodyWithAPhoneWhoIsAway(t *testing.T) {
	t.Parallel()
	world := awayWorld(t, true, "00:00", "00:00")
	world.tick(t)
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 || jobs[0].SubjectID != agent.SpeakFirstTrip {
		t.Fatalf("the trip should reach somebody who is away: %+v", jobs)
	}
}

// There are no quiet hours: a night an older version of the settings still
// holds changes nothing, and a trip is spoken about at any hour, since a card
// lands in the feed and the phone's own Focus decides whether it makes a sound.
func TestTheAgentSpeaksAtAnyHourWhateverNightIsStored(t *testing.T) {
	t.Parallel()
	// A night that covers every moment but the one just before this.
	now := time.Now().UTC()
	world := awayWorld(t, true, now.Add(-time.Minute).Format("15:04"), now.Add(-2*time.Minute).Format("15:04"))
	world.tick(t)
	if jobs := world.speakFirstJobs(t); len(jobs) != 1 || jobs[0].SubjectID != agent.SpeakFirstTrip {
		t.Fatalf("the stored night is not kept: %+v", jobs)
	}
}

// With no phone and no chat app nothing would reach them, so it waits for them
// to come, and an account nobody uses spends no model turns.
func TestTheAgentWaitsForSomebodyItCannotReach(t *testing.T) {
	t.Parallel()
	world := awayWorld(t, false, "00:00", "00:00")
	world.tick(t)
	if jobs := world.speakFirstJobs(t); len(jobs) != 0 {
		t.Fatalf("nobody would read it: %+v", jobs)
	}
}

// spokenFirstCount is how many turns the agent started in the main conversation.
func (self *speakFirstWorld) spokenFirstCount(t *testing.T) int {
	t.Helper()
	count := 0
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		main, err := tx.MainAgentConversation(self.agent.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		messages, err := tx.ListAgentMessages(main.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, message := range messages {
			if message.Role == "user" && strings.HasPrefix(message.Content, models.SpeakFirstMarker) {
				count++
			}
		}
	})
	return count
}

// A job back in the queue after a crash took its turn already, which may be
// carrying on by itself: it says nothing more.
func TestAJobQueuedBeforeTheAgentSpokeSaysNothing(t *testing.T) {
	t.Parallel()
	world := awayWorld(t, true, "00:00", "00:00")
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		later := time.Now().Add(time.Minute)
		if err := tx.MarkAgentSpokeFirst(world.agent.ID, &later, nil, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := world.worker.Enqueue(tx, models.AgentJobSpeakFirst, world.agent.ID, "", agent.SpeakFirstTrip); err != nil {
			t.Fatal(err)
		}
	})
	world.tick(t)
	if spoken := world.spokenFirstCount(t); spoken != 0 {
		t.Fatalf("a job spoke again: %d turns", spoken)
	}
}

// The same trip on two calendars is two events and one message, even once the
// day's limit has passed.
func TestATripOnTwoCalendarsIsSpokenAboutOnce(t *testing.T) {
	t.Parallel()
	world := awayWorld(t, true, "00:00", "00:00")
	starts := time.Now().UTC().Add(24 * time.Hour).Truncate(24 * time.Hour)
	world.operations.answers = map[string]string{
		"ListCalendars {":    `{"ListCalendars":[{"id":"own","agentGranted":true,"calendarKind":"events","shareLevel":"owner"}]}`,
		"ListCalendarEvents": fmt.Sprintf(`{"ListCalendarEvents":[{"id":"first","summary":"Lake weekend","location":"Example Lake","allDay":true,"startsAt":%[1]q,"endsAt":%[2]q},{"id":"second","summary":"Lake trip","location":"Example Lake","allDay":true,"startsAt":%[1]q,"endsAt":%[2]q}]}`, starts.Format(time.RFC3339), starts.Add(72*time.Hour).Format(time.RFC3339)),
	}
	world.tick(t)
	if spoken := world.spokenFirstCount(t); spoken != 1 {
		t.Fatalf("%d turns, want one", spoken)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		longAgo := time.Now().Add(-48 * time.Hour)
		if err := tx.MarkAgentSpokeFirst(world.agent.ID, &longAgo, nil, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := world.worker.Enqueue(tx, models.AgentJobSpeakFirst, world.agent.ID, "", agent.SpeakFirstTrip); err != nil {
			t.Fatal(err)
		}
	})
	world.tick(t)
	if spoken := world.spokenFirstCount(t); spoken != 1 {
		t.Fatalf("%d turns, want one", spoken)
	}
}

// A provider out of allowance refuses before the model says a word. The agent
// did not interrupt anybody, so the mark that it spoke first is put back (a
// job that finds it set takes itself for one that already spoke), and the job
// waits for the reset with no failure against it.
func TestSpeakFirstWaitsForTheResetWhenTheProviderIsOutOfAllowance(t *testing.T) {
	t.Parallel()
	model := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Retry-After", "600")
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusTooManyRequests)
		_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached for the fixture","type":"rate_limit_exceeded"}}`))
	}))
	t.Cleanup(model.Close)
	world := newSpeakFirstWorldOn(t, model)
	world.worker.ReportPresence(world.owner.ID, "", true, 0, "", time.Now())

	if err := world.worker.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %s", err)
	}
	world.worker.Wait()

	jobs := world.speakFirstJobs(t)
	if len(jobs) != 1 || jobs[0].Status != models.AgentJobQueued || jobs[0].FailureCount != 0 || jobs[0].NotBefore == nil || jobs[0].NotBefore.Before(time.Now().Add(9*time.Minute)) {
		t.Fatalf("the job should wait for the reset with no failure: %+v", jobs)
	}
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		after, _ := tx.GetAgent(world.agent.ID)
		if after.SpokeFirstAt != nil {
			t.Fatalf("the mark that the agent spoke first was left set: %v", after.SpokeFirstAt)
		}
	})
}
