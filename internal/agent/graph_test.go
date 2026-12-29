package agent

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// recallWorld is an agent with a graph and a turn to write an overlay
// into. No model and no embedder: writeRecalled is given what a search
// found, so there is nothing here for either to do.
type recallWorld struct {
	run      *AskRun
	database db.Database
	agent    *models.Agent
}

func newRecallWorld(t *testing.T) *recallWorld {
	t.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	t.Cleanup(closeDatabase)

	configuration := config.Default()
	worker := New(&Settings{
		Database:      database,
		Configuration: func() *config.Configuration { return configuration },
		Instance:      "test", Tick: time.Hour,
	})

	world := &recallWorld{database: database}
	var owner *models.User
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "alice", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if world.agent, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if err := tx.EnsureAgentRoots(world.agent.ID); err != nil {
			t.Fatalf("EnsureAgentRoots: %s", err)
		}
	})
	world.run = &AskRun{
		agent:          worker,
		settings:       &AskSettings{Agent: world.agent, Owner: owner},
		promptMemories: map[string]bool{},
	}
	return world
}

// page makes a page with a summary and some facts on it.
func (self *recallWorld) page(t *testing.T, path, name, summary string, facts ...string) *models.AgentNode {
	t.Helper()
	var node *models.AgentNode
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		var err error
		node, err = tx.PutAgentNode(&models.AgentNode{
			AgentID: self.agent.ID, Path: path, Kind: models.NodeProject, Name: name, Summary: summary,
		})
		if err != nil {
			t.Fatalf("PutAgentNode(%q): %s", path, err)
		}
		for _, text := range facts {
			if _, err := tx.AddAgentFact(&models.AgentFact{
				AgentID: self.agent.ID, NodeID: node.ID, Kind: models.FactPlain, Text: text,
				Audiences: []models.AgentAudience{models.AudienceAsk},
			}); err != nil {
				t.Fatalf("AddAgentFact: %s", err)
			}
		}
	})
	return node
}

// factsOf is a page's live facts in the order the store hands them over,
// which is by number.
func (self *recallWorld) factsOf(t *testing.T, node *models.AgentNode) []*models.AgentFact {
	t.Helper()
	var facts []*models.AgentFact
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		var err error
		if facts, err = tx.ListAgentFacts(self.agent.ID, node.ID, false, 200); err != nil {
			t.Fatalf("ListAgentFacts: %s", err)
		}
	})
	return facts
}

// markedFacts is the facts of a page that have a use recorded against
// them, in number order.
func (self *recallWorld) markedFacts(t *testing.T, node *models.AgentNode) []*models.AgentFact {
	t.Helper()
	var marked []*models.AgentFact
	for _, fact := range self.factsOf(t, node) {
		if fact.UsedAt != nil {
			marked = append(marked, fact)
		}
	}
	return marked
}

// wanted is how many of a page's facts have a use recorded against them.
func (self *recallWorld) wanted(t *testing.T, node *models.AgentNode) int {
	t.Helper()
	return len(self.markedFacts(t, node))
}

// numbersShown is the fact numbers an expanded page carries, in the
// order the block carries them. A loose fact is written with its path in
// front of the number, so it is not one of these.
func numbersShown(carried string) []int {
	var numbers []int
	for _, field := range strings.Fields(carried) {
		if !strings.HasPrefix(field, "#") {
			continue
		}
		if number, err := strconv.Atoi(field[1:]); err == nil {
			numbers = append(numbers, number)
		}
	}
	return numbers
}

// overlay is the whole of what the turn would carry, as one string.
func (self *recallWorld) overlay() string {
	return strings.Join(self.run.Recalled(), "\n")
}

// A page whose block does not fit is left alone entirely: its facts are
// not marked as used and the next page down is still tried.
//
// Both halves were wrong. The facts were marked as the block was built
// and the budget was checked afterwards, so a page that never reached the
// prompt still had `used_at` moved on every fact in it -- which feeds
// importance, decay, and what the index carries tomorrow. And a block
// that did not fit ended the loop, so one long page hid every shorter one
// behind it.
func TestAPageOverTheBudgetIsPassedOver(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	// Two facts of nearly a thousand characters and an opening of six
	// hundred, much of it digits: over half the recall budget a page. The
	// first fits, the second does not fit after it, the short one behind it
	// does.
	long := strings.Repeat("what this project decided and why, at length. ", 21)
	opening := strings.Repeat("opened 07:30, 08:15. ", 40)
	first := world.page(t, "projects/first-one", "First One", opening, long, long)
	big := world.page(t, "projects/big-one", "Big One", opening, long, long)
	small := world.page(t, "projects/small-one", "Small One", "A short one.", "Ships on Fridays.")

	world.run.writeRecalled(context.Background(), []*models.AgentNode{first, big, small}, nil, nil)

	carried := world.overlay()
	if !strings.Contains(carried, "projects/first-one") {
		t.Fatalf("the first page fits and is carried:\n%s", carried)
	}
	if strings.Contains(carried, "projects/big-one") {
		t.Fatalf("the page over the budget is not carried:\n%s", carried)
	}
	if !strings.Contains(carried, "projects/small-one") || !strings.Contains(carried, "Ships on Fridays.") {
		t.Fatalf("and the smaller page behind it still is:\n%s", carried)
	}
	if count := world.wanted(t, big); count != 0 {
		t.Fatalf("nothing of a page that was not carried is marked as used, and %d was", count)
	}
	if count := world.wanted(t, small); count != 1 {
		t.Fatalf("what was carried is marked as used, and %d was", count)
	}
}

// Nothing is marked as used that the overlay does not carry, and the
// pages the search ranked highest are the ones it carries.
//
// The chooser and the overlay used to be bounded separately: the chooser
// offered up to fifteen blocks, five pages and ten loose facts, and the
// overlay kept the last ten lines. So a turn with plenty of matches
// dropped the five page blocks -- the best of what was found -- while
// `used_at` moved on every fact in them, which feeds importance, decay,
// and what the index carries tomorrow.
func TestTheOverlayCarriesEveryBlockThatWasMarkedAsUsed(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	// More pages and more loose facts than either bound, all small, so
	// it is the counting and not the token budget that decides.
	var nodes []*models.AgentNode
	for index := 0; index < 8; index++ {
		nodes = append(nodes, world.page(t,
			fmt.Sprintf("projects/page-%d", index), fmt.Sprintf("Page %d", index),
			"A short opening.", fmt.Sprintf("Ships on day %d.", index)))
	}
	var loose []*models.AgentFact
	for index := 0; index < 12; index++ {
		node := world.page(t, fmt.Sprintf("topics/loose-%d", index), fmt.Sprintf("Loose %d", index), "",
			fmt.Sprintf("A loose note number %d.", index))
		facts := world.factsOf(t, node)
		if len(facts) != 1 {
			t.Fatalf("a loose page has the one fact that was put on it, and has %d", len(facts))
		}
		loose = append(loose, facts[0])
	}

	world.run.writeRecalled(context.Background(), nodes, loose, nil)

	carried := world.overlay()
	// The first page the search offered is the one the turn most wants,
	// so it is the one that must survive the budget.
	if !strings.Contains(carried, "projects/page-0") {
		t.Fatalf("the highest ranked page is carried:\n%s", carried)
	}
	for _, node := range nodes {
		if world.wanted(t, node) > 0 && !strings.Contains(carried, node.Path) {
			t.Fatalf("%q was marked as used and is not in the overlay:\n%s", node.Path, carried)
		}
	}
	if lines := len(world.run.Recalled()); lines > recallBlocks {
		t.Fatalf("the overlay carries at most %d lines, and carried %d", recallBlocks, lines)
	}
}

// Asking what a turn would be carried carries it, and leaves the graph
// exactly as it was.
//
// The evaluation replays a question set through this, so a run of it that
// moved `used_at` would feed importance and decay and change the thing it
// is measuring: the second run of the same set would be graded against a
// graph the first run had already rearranged.
func TestRecallingForAQuestionMarksNothingAsUsed(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	node := world.page(t, "projects/portal", "Portal", "The customer-facing portal.",
		"Runs on the Frankfurt cluster.")

	pages, err := world.run.agent.RecallForQuestion(context.Background(),
		world.agent, world.run.settings.Owner, "which cluster does the portal run on?")
	if err != nil {
		t.Fatalf("RecallForQuestion: %s", err)
	}
	carried := ""
	for _, page := range pages {
		for _, fact := range page.Facts {
			carried += page.Path + " " + fact.Text + "\n"
		}
	}
	if !strings.Contains(carried, "projects/portal") || !strings.Contains(carried, "Frankfurt") {
		t.Fatalf("the page the question is about is carried:\n%s", carried)
	}
	if count := world.wanted(t, node); count != 0 {
		t.Fatalf("an evaluation marks nothing as used, and %d fact was", count)
	}
}

// A page the prompt's own index already names still has its facts
// expanded when the turn's words hit it.
//
// The index line says what a page is about. It is not what the page
// knows, and skipping the page for being in the index meant that asking
// about the one project the agent thinks most important was answered from
// a single line of description.
func TestAnIndexedPageStillGetsItsFacts(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	node := world.page(t, "projects/portal", "Portal", "The customer-facing portal.",
		"Runs on the Frankfurt cluster.")
	// As carryIndex leaves it: the prompt already carries this page's line.
	world.run.promptMemories[node.ID] = true

	world.run.writeRecalled(context.Background(), []*models.AgentNode{node}, nil, nil)

	carried := world.overlay()
	if !strings.Contains(carried, "Runs on the Frankfurt cluster.") {
		t.Fatalf("a page in the index still gives up its facts:\n%s", carried)
	}
	// The opening is the one part the index line already has the gist of.
	if strings.Contains(carried, "The customer-facing portal.") {
		t.Fatalf("and not its opening, which the index line carries:\n%s", carried)
	}
	if count := world.wanted(t, node); count != 1 {
		t.Fatalf("the fact that was carried is marked as used, and %d was", count)
	}
}

// A page of many facts shows the ones the question hit, not the ones
// that happen to be oldest.
//
// The store hands a page's facts over by number and the chooser asked it
// for five, so an expanded page showed its five oldest whatever had been
// asked. That was harmless while a page held a handful. On the pages
// this graph grew into -- fifty to ninety live facts -- the sentence the
// search had matched was almost never among the first five, and the
// loose-fact loop that would have carried it afterwards had neither a
// block nor a token left by then, the page blocks having spent both. The
// page was carried and the answer was not: the evaluation set read "did
// not carry work/portal saying August 27" while work/portal was right
// there in the overlay.
func TestAnExpandedPageShowsTheFactsTheQuestionHit(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	var written []string
	for number := 1; number <= 12; number++ {
		written = append(written, fmt.Sprintf("The portal decided thing number %d.", number))
	}
	node := world.page(t, "projects/portal", "Portal", "The customer-facing portal.", written...)
	facts := world.factsOf(t, node)
	// Late enough on the page that nothing but the search would ever
	// reach it.
	hit := facts[9]

	world.run.writeRecalled(context.Background(), []*models.AgentNode{node}, []*models.AgentFact{hit}, nil)

	carried := world.overlay()
	if !strings.Contains(carried, hit.Text) {
		t.Fatalf("the fact the question hit is carried:\n%s", carried)
	}
	// The fifth fact is what the old chooser showed in its place: old
	// enough to be among the first five by number, and nothing the
	// question asked about.
	if strings.Contains(carried, facts[4].Text) {
		t.Fatalf("and a fact the search did not hit, past the five, is not:\n%s", carried)
	}
	if count := strings.Count(carried, hit.Text); count != 1 {
		t.Fatalf("a fact its page carried is not repeated as a loose fact, and was carried %d times", count)
	}
	// Nothing carried is left unmarked and nothing marked is left
	// uncarried: the overlay and `used_at` are the same list.
	// The fact it hit and the page's first, which says what the page is
	// about; not the page's oldest lines up to five.
	marked := world.markedFacts(t, node)
	if len(marked) != pageFactsLeast {
		t.Fatalf("the page carried %d facts and marked %d", pageFactsLeast, len(marked))
	}
	for _, fact := range marked {
		if !strings.Contains(carried, fact.Text) {
			t.Fatalf("%q was marked as used and is not in the overlay:\n%s", fact.Text, carried)
		}
	}
	if numbers := numbersShown(carried); len(numbers) != len(marked) {
		t.Fatalf("the overlay shows %d facts of the page and %d were marked", len(numbers), len(marked))
	}
}

// What a page shows is chosen by what the question hit and shown in
// number order.
//
// Selection is by relevance, presentation is by number. A block whose
// `#n` references jump about stops reading like a page, and those
// numbers are how the model cites back to the person what it was given.
func TestAnExpandedPageShowsItsFactsInNumberOrder(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	var written []string
	for number := 1; number <= 12; number++ {
		written = append(written, fmt.Sprintf("The portal decided thing number %d.", number))
	}
	node := world.page(t, "projects/portal", "Portal", "The customer-facing portal.", written...)
	facts := world.factsOf(t, node)
	// The search ranked the tenth fact above the seventh. Neither the
	// ranking nor the page's own numbering is allowed to be lost: the
	// ranking picks them, the numbering lays them out. Two hits are
	// enough; the page's first lines are not added to them.
	hits := []*models.AgentFact{facts[9], facts[6]}

	world.run.writeRecalled(context.Background(), []*models.AgentNode{node}, hits, nil)

	carried := world.overlay()
	shown := numbersShown(carried)
	if want := []int{7, 10}; fmt.Sprint(shown) != fmt.Sprint(want) {
		t.Fatalf("the page shows %v and should show %v:\n%s", shown, want, carried)
	}
}

// A page the search hit no fact on shows its opening and its first
// facts, by number: enough to say what it is, not five of its lines.
func TestAPageTheSearchDidNotHitShowsItsFirstFacts(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	var written []string
	for number := 1; number <= 12; number++ {
		written = append(written, fmt.Sprintf("The portal decided thing number %d.", number))
	}
	node := world.page(t, "projects/portal", "Portal", "The customer-facing portal.", written...)

	world.run.writeRecalled(context.Background(), []*models.AgentNode{node}, nil, nil)

	carried := world.overlay()
	shown := numbersShown(carried)
	if want := []int{1, 2}; fmt.Sprint(shown) != fmt.Sprint(want) {
		t.Fatalf("the page shows %v and should show %v:\n%s", shown, want, carried)
	}
	if count := world.wanted(t, node); count != pageFactsLeast {
		t.Fatalf("the %d facts it carried are marked as used, and %d were", pageFactsLeast, count)
	}
}

// A sentence the page no longer says is not carried, however well it
// matches the question.
//
// A fact keeps its vector when it is struck or superseded: the row stays
// searchable so that what a page used to say can still be found. The
// search therefore hands back sentences that have been taken back, and
// recall is the side that knows to leave them out. Showing one inside a
// page's block would put words in the page's mouth that a person reading
// the page would not find there -- and the fact that reads best against
// a question is often exactly the one that was corrected.
func TestWhatThePageNoLongerSaysIsNotCarried(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	node := world.page(t, "projects/portal", "Portal", "The customer-facing portal.",
		"Ships on Fridays.", "Runs on the Frankfurt cluster.")
	facts := world.factsOf(t, node)
	if len(facts) != 2 {
		t.Fatalf("two facts to start with, got %d", len(facts))
	}
	var struck *models.AgentFact
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		var err error
		// The row as the search would hand it over: read after the
		// strike, so it carries the mark the filter reads.
		if struck, err = tx.StrikeAgentFact(world.agent.ID, facts[0].ID, "the person said it was wrong"); err != nil {
			t.Fatalf("StrikeAgentFact: %s", err)
		}
	})
	if !struck.Dormant {
		t.Fatal("striking a fact marks it dormant")
	}

	// The search found it anyway, which is what its vector still being
	// there means, and offered it as the page's best match.
	world.run.writeRecalled(context.Background(), []*models.AgentNode{node}, []*models.AgentFact{struck}, nil)

	carried := world.overlay()
	if strings.Contains(carried, "Ships on Fridays.") {
		t.Fatalf("a struck fact is not carried:\n%s", carried)
	}
	if !strings.Contains(carried, "Runs on the Frankfurt cluster.") {
		t.Fatalf("and what the page does still say is:\n%s", carried)
	}
	for _, fact := range world.markedFacts(t, node) {
		if fact.ID == struck.ID {
			t.Fatal("a fact that was not carried is not marked as used")
		}
	}
}

// The fact a question matched outright is carried even when the pages
// above it would have spent the whole budget.
//
// The page search and the fact search are the fuzzy and the precise
// halves of one answer, and the fuzzy half used to be served first out of
// a single budget. Once the timeline filled in, a hundred month pages --
// long, prose, holding every ordinary word a question is made of --
// ranked above every real page and spent all twelve hundred tokens. The
// sentence that answered the question sat at the top of the fact search
// and never reached the prompt.
func TestAMatchedFactIsCarriedPastPagesThatWouldSpendItAll(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	// Pages that each fit and together do not, which is what a month
	// page is: prose about everything that happened.
	opening := strings.Repeat("a month of work. ", 12)
	line := strings.Repeat("what happened, at length. ", 6)
	var months []*models.AgentNode
	for index := 0; index < 5; index++ {
		months = append(months, world.page(t,
			fmt.Sprintf("time/2019/%02d", index+1), fmt.Sprintf("Month %d", index+1),
			opening, line, line, line, line, line))
	}

	answer := world.page(t, "work/webserver", "Webserver", "The web service.",
		"The API is served on a separate port because port 80 is taken.")
	matched := world.factsOf(t, answer)

	world.run.writeRecalled(context.Background(), months, matched, nil)

	carried := world.overlay()
	if !strings.Contains(carried, "a separate port") {
		t.Fatalf("the fact the question matched is carried:\n%s", carried)
	}
	if count := len(world.markedFacts(t, answer)); count != 1 {
		t.Fatalf("and marked as used, and %d was", count)
	}
}

// A fact too long for what is left does not take the facts behind it
// with it. They are in the order the search ranked them, so what stood
// behind a long one was still the best of what the search found.
func TestALongFactDoesNotEndTheFactsBehindIt(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	// Long facts, each inside the thousand characters a fact may have,
	// until between them there is not room for another.
	long := strings.Repeat("a sentence somebody wrote at length. ", 27)
	var loose []*models.AgentFact
	for index := 0; index < 5; index++ {
		page := world.page(t, fmt.Sprintf("topics/long-%d", index), fmt.Sprintf("Long %d", index), "", long)
		loose = append(loose, world.factsOf(t, page)...)
	}
	answer := world.page(t, "work/webserver", "Webserver", "",
		"The API is served on a separate port because port 80 is taken.")
	loose = append(loose, world.factsOf(t, answer)...)

	world.run.writeRecalled(context.Background(), nil, loose, nil)

	carried := world.overlay()
	if !strings.Contains(carried, "a separate port") {
		t.Fatalf("the short fact behind the long ones is carried:\n%s", carried)
	}
}

// A question is still answered from the graph once the evaluation carries
// the index a turn would.
//
// What changed is what a page costs: recall skips the opening of a page
// the prompt already holds and spends the room on its facts. The
// evaluation held none, so every page it recalled paid for its opening
// too, and a question was graded against less than a turn would have had.
//
// This does not test that. What a page cost is not in what RecallForQuestion
// answers -- a RecalledPage is a path and its facts -- so there is nothing
// here to assert it by, and a test written anyway would be a test of
// nothing. What it does hold is the other half: carrying the index changes
// what a page costs and never whether it is found.
func TestRecallingForAQuestionStillFindsTheAnswer(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	world.page(t, "projects/portal", "Portal", "The customer-facing portal.",
		"Runs on the Frankfurt cluster.")

	pages, err := world.run.agent.RecallForQuestion(context.Background(),
		world.agent, world.run.settings.Owner, "which cluster does the portal run on?")
	if err != nil {
		t.Fatalf("RecallForQuestion: %s", err)
	}
	// The page is still recalled, and its fact with it: carrying the index
	// changes what a page costs, never whether it is found.
	carried := ""
	for _, page := range pages {
		for _, fact := range page.Facts {
			carried += page.Path + " " + fact.Text + "\n"
		}
	}
	if !strings.Contains(carried, "Frankfurt") {
		t.Fatalf("the fact the question is about is still carried:\n%s", carried)
	}
}

// The loose facts go in together, so ten of them fit where three used to,
// and pages the fact search hit nothing on take at most two page slots.
//
// Every recall used to carry four pages and three loose facts: the pages
// were often months with an opening and no facts of their own, or pages
// shown for their oldest lines, and the facts that answered the question
// were the fourth and later loose ones that never went in.
func TestLooseFactsGoInTogetherAndUnhitPagesAreBounded(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)

	var unhit []*models.AgentNode
	for index := 1; index <= 4; index++ {
		unhit = append(unhit, world.page(t, fmt.Sprintf("time/2020/%02d", index), fmt.Sprintf("Month %d", index), "A month of little note."))
	}
	// A page the question did hit, ranked after the months: still
	// expanded once the months have used their two slots.
	hitPage := world.page(t, "things/boat", "Boat", "The boat.", "The boat is blue.")
	boatFact := world.factsOf(t, hitPage)[0]
	unhit = append(unhit, hitPage)
	var hits []*models.AgentFact
	for index := 1; index <= 8; index++ {
		// Two facts on each, the search hitting the second: a loose fact,
		// since the page itself is not among those ranked.
		page := world.page(t, fmt.Sprintf("things/item-%d", index), fmt.Sprintf("Item %d", index), "", "The first line.", fmt.Sprintf("Item %d is kept in the shed.", index))
		facts := world.factsOf(t, page)
		hits = append(hits, facts[len(facts)-1])
	}

	world.run.writeRecalled(context.Background(), unhit, append([]*models.AgentFact{boatFact}, hits...), nil)

	carried := world.overlay()
	if !strings.Contains(carried, "things/boat") {
		t.Fatalf("a page the question hit is expanded after the months:\n%s", carried)
	}
	months := 0
	for _, page := range unhit[:len(unhit)-1] {
		if strings.Contains(carried, page.Path) {
			months++
		}
	}
	if months != recallPagesUnhit {
		t.Fatalf("%d pages without a hit are carried, not %d:\n%s", months, recallPagesUnhit, carried)
	}
	for _, fact := range hits {
		if !strings.Contains(carried, fact.Text) {
			t.Fatalf("every hit fact is carried, and %q is not:\n%s", fact.Text, carried)
		}
	}
	if lines := len(world.run.Recalled()); lines > recallBlocks {
		t.Fatalf("the overlay carries at most %d blocks, and carried %d", recallBlocks, lines)
	}
	// And what the block of loose facts carried is marked as used.
	for _, fact := range hits {
		page := &models.AgentNode{ID: fact.NodeID}
		if marked := world.markedFacts(t, page); len(marked) != 1 || marked[0].ID != fact.ID {
			t.Fatalf("the loose fact %q is marked as used: %v", fact.Text, marked)
		}
	}
}

// An explained recall says what each search found and why each page and
// fact was carried: the page the question hit carried with the overview
// section its words point at, and the fact the search found shown on it.
func TestExplainingARecallSaysWhatItCarriedAndWhy(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)
	portal := world.page(t, "projects/portal", "Portal", "The customer-facing portal.",
		"Runs on the Frankfurt cluster.")
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if err := tx.SetAgentNodeOverview(world.agent.ID, portal.ID,
			"## What it is\n\nThe customer-facing portal.\n\n## How it relates\n\nBilling reads the cluster's accounts.",
			[]models.Evidence{}, "inputs", time.Now()); err != nil {
			t.Fatal(err)
		}
	})

	pages, explanation, err := world.run.agent.ExplainRecall(context.Background(),
		world.agent, world.run.settings.Owner, "which cluster does the portal run on, and what does billing read?", nil)
	if err != nil {
		t.Fatalf("ExplainRecall: %s", err)
	}
	if len(pages) == 0 || len(explanation.Searches) != 5 || explanation.RetrievalMode != RetrievalModeBasic || len(explanation.Queries) != 1 {
		t.Fatalf("%d pages carried, %d searches explained", len(pages), len(explanation.Searches))
	}
	var explained *RecallPageExplanation
	for _, page := range explanation.Pages {
		if page.Path == "projects/portal" {
			explained = page
		}
	}
	if explained == nil {
		t.Fatalf("the page the question hit is not explained: %+v", explanation.Pages)
	}
	if explained.RecallDecision != RecallDecisionCarried || !hasRank(explained.Ranks, RecallQueryMessage, "pages by words") || explained.FusedRank == 0 ||
		explained.HitFactCount != 1 || explained.CarriedFactCount != 1 || explained.TokenCount == 0 {
		t.Errorf("the page's explanation: %+v", explained)
	}
	if explained.OverviewSectionHeading != "How it relates" || explained.SectionChoice != RecallSectionMatchedByWords {
		t.Errorf("the section carried: %q because %q", explained.OverviewSectionHeading, explained.SectionChoice)
	}
	isShownOnPage := false
	for _, fact := range explanation.Facts {
		if fact.Reference == "projects/portal#1" && fact.RecallDecision == RecallDecisionShownOnPage && hasRank(fact.Ranks, RecallQueryMessage, "facts by words") {
			isShownOnPage = true
		}
	}
	if !isShownOnPage {
		t.Errorf("the fact the search found is not explained as shown on its page: %+v", explanation.Facts)
	}
	if explanation.TokensSpent == 0 || explanation.TokensSpent > explanation.TokenBudget {
		t.Errorf("spent %d of %d", explanation.TokensSpent, explanation.TokenBudget)
	}

	// Recall without the explanation carries the same.
	plain, err := world.run.agent.RecallForQuestion(context.Background(),
		world.agent, world.run.settings.Owner, "which cluster does the portal run on, and what does billing read?")
	if err != nil || len(plain) != len(pages) {
		t.Fatalf("recall without the explanation carried %d pages, with it %d: %v", len(plain), len(pages), err)
	}
}

// A message that refers to something indirectly is searched by what the
// depth judgement planned as well as by its own words, and the page most
// strongly linked to the top page comes along one hop: the message alone
// names nothing the graph holds.
func TestRecallFollowsThePlannedSearchesAndOneHop(t *testing.T) {
	t.Parallel()
	world := newRecallWorld(t)
	policy := world.page(t, "things/car-insurance", "Car insurance", "The policy on the family car.",
		"The car insurance renews every March.")
	holder := world.page(t, "people/sam-example", "Sam Example", "A named driver.",
		"Sam drives on weekends.")
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if err := tx.PutAgentEdge(&models.AgentEdge{AgentID: world.agent.ID, FromID: holder.ID, ToID: policy.ID,
			Relation: models.EdgeAboutPlace, Weight: 1}); err != nil {
			t.Fatal(err)
		}
	})
	world.run.settings.Message = "who else is on it?"

	world.run.recallForTurn(context.Background())
	if carried := world.overlay(); strings.Contains(carried, "renews every March") {
		t.Fatalf("the message alone found the policy:\n%s", carried)
	}

	world.run.recalled = nil
	world.run.plan = &RetrievalPlan{Searches: []string{"car insurance"}}
	world.run.recallForTurn(context.Background())
	carried := world.overlay()
	if !strings.Contains(carried, "renews every March") || !strings.Contains(carried, "people/sam-example") {
		t.Fatalf("the planned search and the hop were not followed:\n%s", carried)
	}
}

// hasRank says a page or fact was found by that list of that query.
func hasRank(ranks []*RecallRank, queryId, searchName string) bool {
	for _, rank := range ranks {
		if rank.QueryID == queryId && rank.SearchName == searchName && rank.Rank > 0 {
			return true
		}
	}
	return false
}

// planWorld is a graph for a message that names nothing it holds: a policy
// found only by a planned search, a driver linked to it, and a page the
// message's own words find.
func planWorld(t *testing.T) *recallWorld {
	t.Helper()
	world := newRecallWorld(t)
	policy := world.page(t, "things/car-insurance", "Car insurance", "The policy on the family car.",
		"The car insurance renews every March.")
	holder := world.page(t, "people/sam-example", "Sam Example", "A named driver.",
		"Sam drives on weekends.")
	world.page(t, "topics/who-else", "Who else", "", "Who else came to the picnic is not written down.")
	dbtest.RunTransactionOn(t, world.database, func(tx db.Transaction) {
		if err := tx.PutAgentEdge(&models.AgentEdge{AgentID: world.agent.ID, FromID: holder.ID, ToID: policy.ID,
			Relation: models.EdgeAboutPlace, Weight: 1}); err != nil {
			t.Fatal(err)
		}
	})
	return world
}

// carriedOf is what an explanation says recall carried: each page with its
// facts, section and tokens, and each loose fact, in order.
func carriedOf(explanation *RecallExplanation) string {
	var lines []string
	for _, page := range explanation.Pages {
		lines = append(lines, fmt.Sprintf("page %s %s %d %s %d", page.Path, page.RecallDecision, page.CarriedFactCount, page.OverviewSectionHeading, page.TokenCount))
	}
	for _, fact := range explanation.Facts {
		lines = append(lines, "fact "+fact.Reference+" "+fact.RecallDecision)
	}
	lines = append(lines, fmt.Sprintf("spent %d broad %v", explanation.TokensSpent, explanation.IsBroadNoteCarried))
	return strings.Join(lines, "\n")
}

// A live turn and a replay given the same plan, on the same graph, carry
// the same pages, facts, sections and tokens: they run one retrieval, and
// the replay asks no model for the plan and marks nothing as used.
func TestALiveTurnAndItsReplayCarryTheSame(t *testing.T) {
	t.Parallel()
	for _, plan := range []*RetrievalPlan{nil, {Searches: []string{"car insurance"}}, {Searches: []string{"car insurance"}, IsBroad: true}} {
		world := planWorld(t)
		const message = "who else is on it?"
		// The replay first: it marks nothing as used, and the turn does,
		// which changes how recently used pages rank for whatever runs
		// after it.
		_, replay, err := world.run.agent.ExplainRecall(context.Background(), world.agent, world.run.settings.Owner, message, plan)
		if err != nil {
			t.Fatal(err)
		}
		world.run.settings.Message = message
		world.run.plan = plan
		live := &RecallExplanation{}
		world.run.explanation = live
		_ = world.run.carryIndex(context.Background(), indexTokens)
		world.run.recallForTurn(context.Background())
		if carriedOf(live) != carriedOf(replay) {
			t.Errorf("plan %+v: the turn carried\n%s\nand the replay\n%s", plan, carriedOf(live), carriedOf(replay))
		}
	}
}

// Each query is named in the explanation, and a page is attributed to the
// query that found it: the policy to the planned search, the driver to the
// hop from it, with the fused rank beside each. Basic recall has the
// message's query alone. A broad question is told a survey reads the area.
func TestTheExplanationNamesEachQueryOfThePlan(t *testing.T) {
	t.Parallel()
	world := planWorld(t)
	_, basic, err := world.run.agent.ExplainRecall(context.Background(), world.agent, world.run.settings.Owner, "who else is on it?", nil)
	if err != nil {
		t.Fatal(err)
	}
	if basic.RetrievalMode != RetrievalModeBasic || len(basic.Queries) != 1 || basic.Queries[0].QueryKind != RecallQueryMessage {
		t.Errorf("basic recall: %s %+v", basic.RetrievalMode, basic.Queries)
	}

	plan := &RetrievalPlan{Searches: []string{"car insurance"}, IsBroad: true}
	_, planned, err := world.run.agent.ExplainRecall(context.Background(), world.agent, world.run.settings.Owner, "who else is on it?", plan)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, query := range planned.Queries {
		kinds = append(kinds, query.QueryID+":"+query.QueryText)
	}
	if strings.Join(kinds, " | ") != "message:who else is on it? | planned-1:car insurance | hop:things/car-insurance | broad:who else is on it?" {
		t.Errorf("the queries: %s", strings.Join(kinds, " | "))
	}
	if planned.RetrievalMode != RetrievalModePlanned || !planned.IsBroadNoteCarried {
		t.Errorf("planned recall: %s, broad note %v", planned.RetrievalMode, planned.IsBroadNoteCarried)
	}
	pages := map[string]*RecallPageExplanation{}
	for _, page := range planned.Pages {
		if pages[page.Path] != nil {
			t.Errorf("%s is explained twice", page.Path)
		}
		pages[page.Path] = page
	}
	policy, driver := pages["things/car-insurance"], pages["people/sam-example"]
	if policy == nil || policy.FusedRank == 0 || !hasRank(policy.Ranks, "planned-1", "pages by words") || hasRank(policy.Ranks, RecallQueryMessage, "pages by words") {
		t.Errorf("the policy: %+v", policy)
	}
	if driver == nil || driver.FusedRank == 0 || !hasRank(driver.Ranks, RecallQueryHop, "pages linked to things/car-insurance") {
		t.Errorf("the driver: %+v", driver)
	}
	for _, fact := range planned.Facts {
		if fact.Reference == "things/car-insurance#1" && !hasRank(fact.Ranks, "planned-1", "facts by words") {
			t.Errorf("the policy's fact is not attributed to the planned search: %+v", fact)
		}
	}
}
