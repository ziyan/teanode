package agent

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// saidByModel is one streamed round of a scripted model saying text.
func saidByModel(text string) string {
	content, _ := json.Marshal(text)
	return fmt.Sprintf(`{"choices":[{"delta":{"content":%s},"finish_reason":"stop"}]}`, content)
}

// ideaCatalogForTest is three invented ideas: one on offer, one needing a
// tool nobody has, and one about something the person already does.
func ideaCatalogForTest(t *testing.T) {
	t.Helper()
	savedCatalog, savedChecks := ideaCatalog, ideaUsedChecks
	t.Cleanup(func() { ideaCatalog, ideaUsedChecks = savedCatalog, savedChecks })
	ideaUsedChecks = map[string]usedCheck{
		"baking": func(db.Transaction, *models.Agent, *models.User) (bool, error) { return false, nil },
		"kites":  func(db.Transaction, *models.Agent, *models.User) (bool, error) { return true, nil },
	}
	ideaCatalog = []*ideaEntry{
		{IdeaKey: "bread", IdeaCategory: "home", Emoji: "🏠", Headline: "Tell me the flour. I'll plan the bake.", Body: "Say what you have and I work out the timings.", OpeningRequest: "Plan a loaf for Saturday.", UsedCheck: "baking"},
		{IdeaKey: "garden", IdeaCategory: "home", Emoji: "🪴", Headline: "I'll water the garden.", Body: "I turn the sprinklers on.", OpeningRequest: "Water the garden.", NeededToolNames: []string{"sprinkler"}},
		{IdeaKey: "kite", IdeaCategory: "fun", Emoji: "🎲", Headline: "I'll find a windy day.", Body: "I read the forecast.", OpeningRequest: "When is it windy?", UsedCheck: "kites"},
	}
}

// The catalog in the repository is written to the rules every idea is
// held to, against the tools as they really are: each named tool exists,
// and one that acts toward somebody else or cannot be undone makes the
// entry say where it stops. A skill, named by a prefix, may be anything
// the skill says, so it is taken to act.
func TestTheCatalogIsWrittenToTheRules(t *testing.T) {
	t.Parallel()
	toolRisks := map[string]tools.Risk{}
	for _, tool := range tools.Build().All() {
		toolRisks[tool.Name] = tool.Risk
	}
	isKey := map[string]bool{}
	for _, entry := range ideaCatalog {
		if isKey[entry.IdeaKey] {
			t.Errorf("%s is in the catalog twice", entry.IdeaKey)
		}
		isKey[entry.IdeaKey] = true
		if entry.UsedCheck != "" && ideaUsedChecks[entry.UsedCheck] == nil {
			t.Errorf("%s names the check %q, which there is not", entry.IdeaKey, entry.UsedCheck)
		}
		entryRisks := maps.Clone(toolRisks)
		for _, name := range entry.NeededToolNames {
			if prefix, isPrefix := strings.CutSuffix(name, "*"); isPrefix {
				entryRisks[prefix+"any"] = tools.RiskOutward
			}
		}
		if problem := checkIdea(entry.idea("agent", 1), entryRisks); problem != "" {
			t.Errorf("%s: %s", entry.IdeaKey, problem)
		}
	}
	for _, entry := range ideaCatalog {
		for _, language := range []string{"ja", "zh"} {
			words, ok := entry.Translations[language]
			switch {
			case !ok || words.Headline == "" || words.Body == "" || words.OpeningRequest == "":
				t.Errorf("%s has no %s words", entry.IdeaKey, language)
			}
		}
	}
	if len(ideaCatalog) < 30 {
		t.Errorf("the catalog has %d ideas; a person should find something in it", len(ideaCatalog))
	}
}

// An idea may only promise what the person's tools do, and says where it
// stops to ask when a tool acts toward somebody else.
func TestAnIdeaPromisesOnlyWhatItsToolsDo(t *testing.T) {
	t.Parallel()
	good := func() *models.AgentIdea {
		return &models.AgentIdea{
			IdeaKind: models.IdeaPersonal, IdeaCategory: "mail", Emoji: "📬",
			Headline: "I can answer the club's mail.", Body: "I draft each reply. Nothing is sent until you approve it.",
			OpeningRequest: "Draft replies to the club.", NeededToolNames: []string{"mail_send"},
			Evidence: []models.AgentIdeaEvidence{{EvidenceKind: "message", EvidenceID: "01x", EvidenceSummary: "a club newsletter"}},
		}
	}
	toolRisks := map[string]tools.Risk{"mail_send": tools.RiskOutward, "skill__garden__water": tools.RiskWrite}
	if problem := checkIdea(good(), toolRisks); problem != "" {
		t.Fatalf("a good idea was refused: %s", problem)
	}
	for _, each := range []struct {
		name   string
		change func(*models.AgentIdea)
		want   string
	}{
		{"a tool it lacks", func(idea *models.AgentIdea) { idea.NeededToolNames = []string{"haggle"} }, "does not have"},
		{"a skill it has, by prefix", func(idea *models.AgentIdea) { idea.NeededToolNames = []string{"skill__garden__*"} }, ""},
		{"a skill it lacks, by prefix", func(idea *models.AgentIdea) { idea.NeededToolNames = []string{"skill__pool__*"} }, "does not have"},
		{"a catalog idea acting without asking", func(idea *models.AgentIdea) {
			idea.IdeaKind, idea.Body = models.IdeaCatalog, "I send each reply for you."
		}, "asks first"},
		{"a catalog idea promising too much", func(idea *models.AgentIdea) {
			idea.IdeaKind, idea.Headline = models.IdeaCatalog, "I'll always answer the club."
		}, "promises too much"},
		{"a personal idea in another language, left to the model", func(idea *models.AgentIdea) { idea.Body = "返信を送ります。" }, ""},
		{"an emoji of another area", func(idea *models.AgentIdea) { idea.Emoji = "🎲" }, "not one of the emoji"},
		{"no evidence", func(idea *models.AgentIdea) { idea.Evidence = nil }, "needs the evidence"},
		{"evidence of no kind", func(idea *models.AgentIdea) { idea.Evidence[0].EvidenceKind = "rumor" }, "not a kind of evidence"},
		{"a long headline is kept whole", func(idea *models.AgentIdea) { idea.Headline = strings.Repeat("a", 200) }, ""},
		{"a long body is kept whole", func(idea *models.AgentIdea) {
			idea.Body = "Nothing is sent until you approve it. " + strings.Repeat("b", 600)
		}, ""},
		{"no request to start it", func(idea *models.AgentIdea) { idea.OpeningRequest = " " }, "request that starts it"},
		{"a reason that is a letter", func(idea *models.AgentIdea) { idea.SuggestionReason = strings.Repeat("do this ", 30) }, "reason is longer"},
		{"evidence that is a letter", func(idea *models.AgentIdea) { idea.Evidence[0].EvidenceSummary = strings.Repeat("and this ", 20) }, "more than 120"},
	} {
		idea := good()
		each.change(idea)
		problem := checkIdea(idea, toolRisks)
		if each.want == "" && problem != "" || each.want != "" && !strings.Contains(problem, each.want) {
			t.Errorf("%s: %q, want %q", each.name, problem, each.want)
		}
	}
}

// A catalog idea is on offer while the person has its tools and does not
// already do what it is about. Started, dismissed and opened again, it
// keeps what became of it however often the catalog is read.
func TestAnIdeaIsOfferedWhileItFitsAndKeepsWhatBecameOfIt(t *testing.T) {
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	provider := scriptedProvider([]string{saidByModel("ok")})
	defer provider.Close()
	worker, run := digestSplitWorld(t, database, provider.URL)
	ideaCatalogForTest(t)

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ideas, err := worker.ListIdeas(t.Context(), tx, run.Agent, run.Owner, []models.AgentIdeaStatus{models.IdeaOpen}, nil, "")
		if err != nil || len(ideas) != 1 || ideas[0].IdeaKey != "bread" || ideas[0].Headline != "Tell me the flour. I'll plan the bake." {
			t.Fatalf("only bread is on offer: %+v %v", ideas, err)
		}
		bread := ideas[0]
		ideaCatalog[0].Translations = map[string]ideaWords{"ja": {Headline: "粉を教えてください。", Body: "時間を計算します。", OpeningRequest: "土曜にパンを焼きたい。"}}
		inJapanese, err := worker.ListIdeas(t.Context(), tx, run.Agent, run.Owner, []models.AgentIdeaStatus{models.IdeaOpen}, nil, "ja-JP")
		if err != nil || len(inJapanese) != 1 || inJapanese[0].Headline != "粉を教えてください。" || inJapanese[0].OpeningRequest != "土曜にパンを焼きたい。" {
			t.Fatalf("read in Japanese: %+v %v", inJapanese, err)
		}
		if kept, _ := tx.GetAgentIdea(run.Agent.ID, bread.ID); kept.Headline != bread.Headline {
			t.Fatalf("the row keeps the catalog's own words: %q", kept.Headline)
		}

		started, conversation, err := worker.StartIdea(t.Context(), tx, run.Agent, bread.ID, "", "")
		if err != nil || started.IdeaStatus != models.IdeaStarted || conversation == nil || started.StartedConversationID != conversation.ID {
			t.Fatalf("started in a conversation of its own: %+v %+v %v", started, conversation, err)
		}
		if conversation.Title != bread.Headline || conversation.Kind != models.AgentConversationNamed {
			t.Fatalf("the conversation is named after the idea: %+v", conversation)
		}
		messages, _ := tx.ListAgentMessages(conversation.ID, &db.Options{Limit: 10})
		if len(messages) != 0 {
			t.Fatalf("starting an idea says nothing: %+v", messages)
		}
		_, secondTap, err := worker.StartIdea(t.Context(), tx, run.Agent, bread.ID, "", "")
		if err != nil || secondTap.ID != conversation.ID {
			t.Fatalf("a second tap opens the same conversation, not another: %+v %v", secondTap, err)
		}

		if _, err := worker.SetIdeaStatus(tx, run.Agent, bread.ID, models.IdeaStarted); err == nil {
			t.Fatal("started is starting's, not a status to set")
		}
		dismissed, err := worker.SetIdeaStatus(tx, run.Agent, bread.ID, models.IdeaDismissed)
		if err != nil || dismissed.IdeaStatus != models.IdeaDismissed || dismissed.ClosedAt == nil {
			t.Fatalf("dismissed: %+v %v", dismissed, err)
		}
		if _, _, err := worker.StartIdea(t.Context(), tx, run.Agent, bread.ID, "", ""); err == nil || !strings.Contains(err.Error(), "open it again first") {
			t.Fatalf("a dismissed idea is opened again before it is started: %v", err)
		}
		if err := worker.refreshIdeas(t.Context(), tx, run.Agent, run.Owner, true); err != nil {
			t.Fatal(err)
		}
		again, _ := tx.GetAgentIdea(run.Agent.ID, bread.ID)
		if again.IdeaStatus != models.IdeaDismissed {
			t.Fatalf("reading the catalog again does not bring it back: %+v", again)
		}
		reopened, err := worker.SetIdeaStatus(tx, run.Agent, bread.ID, models.IdeaOpen)
		if err != nil || reopened.IdeaStatus != models.IdeaOpen || reopened.ClosedAt != nil || reopened.StartedConversationID != "" {
			t.Fatalf("open again, afresh: %+v %v", reopened, err)
		}

		// The person now bakes: the idea expires.
		ideaUsedChecks["baking"] = func(db.Transaction, *models.Agent, *models.User) (bool, error) { return true, nil }
		if err := worker.refreshIdeas(t.Context(), tx, run.Agent, run.Owner, true); err != nil {
			t.Fatal(err)
		}
		if expired, _ := tx.GetAgentIdea(run.Agent.ID, bread.ID); expired.IdeaStatus != models.IdeaExpired || expired.ExpiredReason != models.IdeaAlreadyUsed {
			t.Fatalf("expired once they bake, saying so: %+v", expired)
		}
	})
}

// An idea that expires says why, and why decides whether the person can
// bring it back: not while a tool it needs is missing, and yes when they
// already do it, after which the used check leaves it alone. A personal
// idea past its date comes back with no date.
func TestAnExpiredIdeaSaysWhyAndComesBackByIt(t *testing.T) {
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	provider := scriptedProvider([]string{saidByModel("ok")})
	defer provider.Close()
	worker, run := digestSplitWorld(t, database, provider.URL)
	ideaCatalogForTest(t)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		refresh := func() {
			t.Helper()
			if err := worker.refreshIdeas(t.Context(), tx, run.Agent, run.Owner, true); err != nil {
				t.Fatal(err)
			}
		}
		get := func(ideaId string) *models.AgentIdea {
			t.Helper()
			idea, err := tx.GetAgentIdea(run.Agent.ID, ideaId)
			if err != nil || idea == nil {
				t.Fatalf("idea %s: %v", ideaId, err)
			}
			return idea
		}
		ideas, err := worker.ListIdeas(t.Context(), tx, run.Agent, run.Owner, []models.AgentIdeaStatus{models.IdeaOpen}, nil, "")
		if err != nil || len(ideas) != 1 || ideas[0].IdeaKey != "bread" {
			t.Fatalf("bread is on offer: %+v %v", ideas, err)
		}
		bread := ideas[0]

		// The oven goes away.
		ideaCatalog[0].NeededToolNames = []string{"oven"}
		refresh()
		if expired := get(bread.ID); expired.IdeaStatus != models.IdeaExpired || expired.ExpiredReason != models.IdeaMissingTool {
			t.Fatalf("expired for the missing tool: %+v", expired)
		}
		if _, err := worker.SetIdeaStatus(tx, run.Agent, bread.ID, models.IdeaOpen); err == nil || !strings.Contains(err.Error(), "not connected") {
			t.Fatalf("an idea missing a tool is not restored only to expire again: %v", err)
		}

		// The oven is back, but they bake already: still not on offer, now
		// for the other reason.
		ideaCatalog[0].NeededToolNames = nil
		ideaUsedChecks["baking"] = func(db.Transaction, *models.Agent, *models.User) (bool, error) { return true, nil }
		refresh()
		if expired := get(bread.ID); expired.IdeaStatus != models.IdeaExpired || expired.ExpiredReason != models.IdeaAlreadyUsed {
			t.Fatalf("says why it is not offered now: %+v", expired)
		}

		restored, err := worker.SetIdeaStatus(tx, run.Agent, bread.ID, models.IdeaOpen)
		if err != nil || restored.IdeaStatus != models.IdeaOpen || restored.ExpiredReason != "" || !restored.IsRestoredByPerson || restored.ClosedAt != nil {
			t.Fatalf("one they already do is restored: %+v %v", restored, err)
		}
		refresh()
		if kept := get(bread.ID); kept.IdeaStatus != models.IdeaOpen {
			t.Fatalf("the used check does not expire it again: %+v", kept)
		}

		// A missing tool still expires a restored idea, and its return
		// brings it back.
		ideaCatalog[0].NeededToolNames = []string{"oven"}
		refresh()
		if expired := get(bread.ID); expired.IdeaStatus != models.IdeaExpired || expired.ExpiredReason != models.IdeaMissingTool {
			t.Fatalf("a restored idea still needs its tools: %+v", expired)
		}
		ideaCatalog[0].NeededToolNames = nil
		refresh()
		if back := get(bread.ID); back.IdeaStatus != models.IdeaOpen || back.ExpiredReason != "" {
			t.Fatalf("back on offer with the tool, the reason cleared: %+v", back)
		}

		// An idea that expired before reasons were kept is given its reason.
		kite, err := tx.UpsertAgentIdea(ideaCatalog[2].idea(run.Agent.ID, 1))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.UpdateAgentIdea(run.Agent.ID, kite.ID, func(changing *models.AgentIdea) error {
			changing.IdeaStatus = models.IdeaExpired
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		refresh()
		if expired := get(kite.ID); expired.ExpiredReason != models.IdeaAlreadyUsed {
			t.Fatalf("an old expired idea says why: %+v", expired)
		}

		// A personal idea past its date.
		yesterday := time.Now().Add(-24 * time.Hour)
		picnic, err := tx.UpsertAgentIdea(&models.AgentIdea{
			AgentID: run.Agent.ID, IdeaKey: "personal_picnic", IdeaKind: models.IdeaPersonal, IdeaCategory: "fun",
			Emoji: "🏞️", Headline: "I'll plan the picnic.", ExpiresAt: &yesterday,
		})
		if err != nil {
			t.Fatal(err)
		}
		refresh()
		if expired := get(picnic.ID); expired.IdeaStatus != models.IdeaExpired || expired.ExpiredReason != models.IdeaPastDate {
			t.Fatalf("expired when its date passed: %+v", expired)
		}
		restored, err = worker.SetIdeaStatus(tx, run.Agent, picnic.ID, models.IdeaOpen)
		if err != nil || restored.IdeaStatus != models.IdeaOpen || restored.ExpiredReason != "" || restored.ExpiresAt != nil {
			t.Fatalf("back with no date: %+v %v", restored, err)
		}
		refresh()
		if kept := get(picnic.ID); kept.IdeaStatus != models.IdeaOpen {
			t.Fatalf("stays open: %+v", kept)
		}
	})
}

// The agent offers the best idea the person has not seen, each idea once, to
// somebody who has the dashboard open and has gone quiet.
func TestTheAgentOffersTheBestUnseenIdeaOnceEach(t *testing.T) {
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	provider := scriptedProvider([]string{saidByModel("ok")})
	defer provider.Close()
	worker, run := digestSplitWorld(t, database, provider.URL)
	ideaCatalogForTest(t)

	now := time.Now()
	reason := worker.ideaReason()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		agent, _ := tx.GetAgent(run.Agent.ID)
		if isDue, _ := reason.isDue(t.Context(), tx, agent, run.Owner, 10*time.Minute, now); isDue {
			t.Fatal("not before the introduction is over")
		}
		if err := tx.MarkAgentSpokeFirst(run.Agent.ID, nil, &now, nil); err != nil {
			t.Fatal(err)
		}
		agent, _ = tx.GetAgent(run.Agent.ID)
		if isDue, _ := reason.isDue(t.Context(), tx, agent, run.Owner, time.Minute, now); isDue {
			t.Fatal("not while they are busy")
		}
		if isDue, err := reason.isDue(t.Context(), tx, agent, run.Owner, 10*time.Minute, now); err != nil || !isDue {
			t.Fatalf("a quiet person with an idea unseen: %v %v", isDue, err)
		}
		message, err := reason.checkIn(t.Context(), tx, agent, run.Owner, now, nil)
		if err != nil || !strings.HasPrefix(message, models.SpeakFirstMarker) || !strings.Contains(message, "Tell me the flour.") || !strings.Contains(message, `"Plan a loaf for Saturday."`) {
			t.Fatalf("the turn is told the idea and offers its request: %q %v", message, err)
		}
		ideas, _ := tx.ListAgentIdeas(agent.ID, []models.AgentIdeaStatus{models.IdeaOpen}, nil)
		if len(ideas) != 1 || ideas[0].ShownAt == nil {
			t.Fatalf("offered is shown, and still open: %+v", ideas)
		}
		if isDue, _ := reason.isDue(t.Context(), tx, agent, run.Owner, 10*time.Minute, now); isDue {
			t.Fatal("nothing unseen is left")
		}
		// One idea in each quiet stretch, and no gap of a day: another idea
		// unseen waits while the person stays away, and is offered in the next
		// quiet stretch once they have been back.
		if _, err := worker.Enqueue(tx, models.AgentJobSpeakFirst, agent.ID, "", SpeakFirstIdea); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.UpdateAgentIdea(agent.ID, ideas[0].ID, func(idea *models.AgentIdea) error { idea.ShownAt = nil; return nil }); err != nil {
			t.Fatal(err)
		}
		if isDue, _ := reason.isDue(t.Context(), tx, agent, run.Owner, 10*time.Minute, now); isDue {
			t.Fatal("a second idea in the same quiet stretch")
		}
		later := now.Add(30 * time.Minute)
		if isDue, err := reason.isDue(t.Context(), tx, agent, run.Owner, 10*time.Minute, later); err != nil || !isDue {
			t.Fatalf("an idea unseen in the next quiet stretch: %v %v", isDue, err)
		}
	})
}

// An idea found for the person is kept only when what prompted it is
// there, it is not one already kept, and a model finds it promises
// nothing its tools cannot do.
func TestAProposedIdeaIsKeptOnlyWithEvidenceAndAnHonestVerdict(t *testing.T) {
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	provider := scriptedProvider([]string{
		saidByModel(`{"isHonest": true, "problem": ""}`),
		saidByModel(`{"isHonest": false, "problem": "nothing it has can call the plumber"}`),
	})
	defer provider.Close()
	worker, run := digestSplitWorld(t, database, provider.URL)
	ideaCatalogForTest(t)

	proposal := func(headline string, evidence ...models.AgentIdeaEvidence) *models.AgentIdea {
		return &models.AgentIdea{
			IdeaCategory: "home", Emoji: "🔧", Headline: headline,
			Body: "I list what the service needs and when, and remind you a week ahead.", OpeningRequest: "Remind me before the boiler service.",
			Evidence: evidence,
		}
	}
	boiler := models.AgentIdeaEvidence{EvidenceKind: "page", EvidenceID: "things/boiler", EvidenceSummary: "the boiler"}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		if _, err := tx.PutAgentNode(&models.AgentNode{AgentID: run.Agent.ID, Path: "things/boiler", Kind: models.NodeThing, Name: "Boiler"}); err != nil {
			t.Fatal(err)
		}
		for _, each := range []struct {
			idea *models.AgentIdea
			want string
		}{
			{proposal("I'll remind you before the boiler service is due."), "needs the evidence"},
			{proposal("I'll remind you before the boiler service is due.", models.AgentIdeaEvidence{EvidenceKind: "page", EvidenceID: "things/kettle", EvidenceSummary: "a kettle"}), "no memory page"},
			{proposal("I'll remind you before the boiler service is due.", models.AgentIdeaEvidence{EvidenceKind: "message", EvidenceID: "01nothing", EvidenceSummary: "a letter"}), "no message"},
			{proposal("I'll remind you before the boiler service is due.", models.AgentIdeaEvidence{EvidenceKind: "conversation", EvidenceID: "01nobody", EvidenceSummary: "a chat"}), "no conversation"},
		} {
			if _, err := worker.ProposeIdea(t.Context(), tx, run.Agent, run.Owner, each.idea); err == nil || !strings.Contains(err.Error(), each.want) {
				t.Errorf("%q: %v", each.want, err)
			}
		}

		withAnyEmoji := proposal("I'll remind you before the boiler service is due.", boiler)
		withAnyEmoji.Emoji = "🛠️"
		kept, err := worker.ProposeIdea(t.Context(), tx, run.Agent, run.Owner, withAnyEmoji)
		if err != nil || kept.IdeaKind != models.IdeaPersonal || kept.IdeaStatus != models.IdeaOpen || !strings.HasPrefix(kept.IdeaKey, "personal_") {
			t.Fatalf("kept as a personal idea: %+v %v", kept, err)
		}
		if kept.Emoji != "🏠" {
			t.Fatalf("an emoji outside the category's is the category's own: %q", kept.Emoji)
		}
		if _, err := worker.ProposeIdea(t.Context(), tx, run.Agent, run.Owner, proposal("I'll remind you before the boiler service is due again.", boiler)); err == nil || !strings.Contains(err.Error(), "repeats") {
			t.Fatalf("the same idea twice: %v", err)
		}
		if _, err := worker.ProposeIdea(t.Context(), tx, run.Agent, run.Owner, proposal("I'll call the plumber when the boiler breaks.", boiler)); err == nil || !strings.Contains(err.Error(), "call the plumber") {
			t.Fatalf("the model's no, with its reason: %v", err)
		}
	})
}

// What the person did with a category's ideas moves the rest of it: the
// ones they dismiss sink, the ones they take up rise, and never past a
// kind.
func TestWhatThePersonDidMovesACategory(t *testing.T) {
	t.Parallel()
	ideas := []*models.AgentIdea{
		{IdeaCategory: "home", IdeaStatus: models.IdeaDismissed},
		{IdeaCategory: "home", IdeaStatus: models.IdeaDismissed},
		{IdeaCategory: "travel", IdeaStatus: models.IdeaStarted},
		{IdeaCategory: "travel", IdeaStatus: models.IdeaOpen},
	}
	for index := 0; index < 20; index++ {
		ideas = append(ideas, &models.AgentIdea{IdeaCategory: "money", IdeaStatus: models.IdeaDismissed})
	}
	weights := categoryWeights(ideas)
	if weights["home"] >= 0 || weights["travel"] <= 0 || weights["work"] != 0 {
		t.Fatalf("home sinks, travel rises, work stays: %v", weights)
	}
	if personalIdeaRank+weights["money"] <= catalogIdeaRank+ideaCategoryMost {
		t.Fatalf("a personal idea stays above every catalog idea: %v", weights)
	}
}

// "Send me a daily brief" is the one idea whose "Do it" starts what it
// offers: an ordinary goal called the daily brief, at half past seven on
// weekdays, written as built in and notifying when it posts, and opened as
// the conversation. Once a goal of that name exists the idea is no longer
// offered.
func TestTheDailyBriefIdeaStartsTheGoal(t *testing.T) {
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	provider := scriptedProvider([]string{saidByModel("ok")})
	defer provider.Close()
	worker, run := digestSplitWorld(t, database, provider.URL)
	realChecks := ideaUsedChecks
	ideaCatalogForTest(t)
	ideaUsedChecks["daily_brief"] = realChecks["daily_brief"]
	ideaCatalog = []*ideaEntry{{
		IdeaKey: ideaKeyDailyBrief, IdeaCategory: "work", Emoji: "🗓️", Headline: "Send me a daily brief on weekday mornings.",
		Body: "I post what the day holds to your feed.", OpeningRequest: "Send me a daily brief on weekday mornings.", UsedCheck: "daily_brief",
	}}

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ideas, err := worker.ListIdeas(t.Context(), tx, run.Agent, run.Owner, []models.AgentIdeaStatus{models.IdeaOpen}, nil, "")
		if err != nil || len(ideas) != 1 || ideas[0].IdeaKey != ideaKeyDailyBrief {
			t.Fatalf("the brief is on offer to a person who has none: %+v %v", ideas, err)
		}
		started, goal, err := worker.StartIdea(t.Context(), tx, run.Agent, ideas[0].ID, "", "")
		if err != nil || started.IdeaStatus != models.IdeaStarted || goal == nil || started.StartedConversationID != goal.ID {
			t.Fatalf("started: %+v %+v %v", started, goal, err)
		}
		if started.OpeningRequest != "" {
			t.Fatalf("a goal starting idea has nothing to send into the goal's conversation: %q", started.OpeningRequest)
		}
		again, _, err := worker.StartIdea(t.Context(), tx, run.Agent, ideas[0].ID, "", "")
		if err != nil || again.OpeningRequest != "" {
			t.Fatalf("started again, it still has nothing to send: %+v %v", again, err)
		}
		if goal.Kind != models.AgentConversationGoal || goal.GoalTitle != BriefGoalTitle || len(goal.GoalTimes) != 1 || goal.GoalTimes[0] != "30 7 * * 1-5" ||
			goal.GoalWrittenBy != models.WrittenByBuiltIn || !goal.IsGoalNotifiedWhenPosted || goal.GoalState != models.GoalWorking {
			t.Fatalf("the idea started the daily brief goal: %+v", goal)
		}
		if goal.Goal != BriefPrompt(run.Agent, run.Owner) {
			t.Fatalf("with the brief's own words: %q", goal.Goal)
		}
		isUsed, err := ideaUsedChecks["daily_brief"](tx, run.Agent, run.Owner)
		if err != nil || !isUsed {
			t.Fatalf("a person with the goal is not offered the brief again: %v %v", isUsed, err)
		}
	})
}
