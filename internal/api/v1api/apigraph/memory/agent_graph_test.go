package memory_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	agentpackage "github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph/memory"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A sentence filed under the wrong name used to leave the person one way
// out: strike it and type it again on the right page, which throws away
// the words it came from and the day it was learned. This carries the
// fact over whole. It takes a new number where it lands, because a
// number belongs to the page, and the page it is sent to has to exist —
// a mistyped path that made a page would hide the sentence somewhere
// nobody reads.
func TestMoveAgentFactCarriesTheSentenceOverWhole(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()

	var owner *models.User
	var agent *models.Agent
	var from, destination *models.AgentNode
	var fact *models.AgentFact
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "fact-mover", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if agent, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if err = tx.EnsureAgentRoots(agent.ID); err != nil {
			t.Fatalf("EnsureAgentRoots: %s", err)
		}
		if from, err = tx.PutAgentNode(&models.AgentNode{
			AgentID: agent.ID, Path: "people/alice-chen", Kind: models.NodePerson, Name: "Alice Chen",
		}); err != nil {
			t.Fatalf("PutAgentNode: %s", err)
		}
		if destination, err = tx.PutAgentNode(&models.AgentNode{
			AgentID: agent.ID, Path: "projects/portal", Kind: models.NodeProject, Name: "Portal",
		}); err != nil {
			t.Fatalf("PutAgentNode: %s", err)
		}
		if fact, err = tx.AddAgentFact(&models.AgentFact{
			AgentID: agent.ID, NodeID: from.ID, Kind: models.FactPlain,
			Text:      "The portal ships on Fridays.",
			Evidence:  []models.Evidence{{Kind: models.EvidencePerson, Quote: "we ship it on Fridays"}},
			Audiences: []models.AgentAudience{models.AudienceAsk},
		}); err != nil {
			t.Fatalf("AddAgentFact: %s", err)
		}
	})

	principal := &api.Principal{
		User: owner,
		Permissions: models.NewEffectivePermissions([]models.Grant{
			{Permission: models.PermissionAgentUse},
		}),
	}
	resolver := newEndpoint(t, database, nil, nil)

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx)

		moved, err := resolver.MoveAgentFact(ctx, apigraph.MoveAgentFactArguments{
			Path: "people/alice-chen", Number: fact.Number, To: "projects/portal",
		})
		if err != nil {
			t.Fatalf("MoveAgentFact: %s", err)
		}
		if moved.ID != fact.ID {
			t.Errorf("the sentence itself moves, not a copy: %q then %q", fact.ID, moved.ID)
		}
		if moved.Text != fact.Text || len(moved.Evidence) != len(fact.Evidence) {
			t.Errorf("it keeps its words and where they came from: %+v", moved)
		}
		if moved.NodeID != destination.ID {
			t.Errorf("it is on %q, want %q", moved.NodeID, destination.ID)
		}

		found, err := tx.GetAgentFact(agent.ID, destination.ID, moved.Number)
		if err != nil || found == nil || found.ID != fact.ID {
			t.Errorf("it is reached by the new page and number: %v %s", found, err)
		}
		gone, err := tx.GetAgentFact(agent.ID, from.ID, fact.Number)
		if err != nil || gone != nil {
			t.Errorf("and is no longer on the page it left: %v %s", gone, err)
		}

		if _, err := resolver.MoveAgentFact(ctx, apigraph.MoveAgentFactArguments{
			Path: "projects/portal", Number: moved.Number, To: "projects/atlas",
		}); err == nil {
			t.Errorf("a page that is not there is refused, not made on the way")
		}
		if _, err := resolver.MoveAgentFact(ctx, apigraph.MoveAgentFactArguments{
			Path: "projects/portal", Number: moved.Number + 99, To: "people/alice-chen",
		}); err == nil {
			t.Errorf("a number that names no fact is refused")
		}
	})
}

// Which runs read a fact is set by whoever addressed it, and correcting
// the sentence is not an answer to that question. Editing used to
// rewrite the audiences from the argument every time, so the dashboard's
// fact editor — which sends the text and nothing else — reset a fact the
// sorting run had been told to read back to the conversation alone, with
// nothing on the page to say it had happened.
func TestEditingAFactKeepsTheAudiencesNobodyChanged(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()

	var owner *models.User
	var agent *models.Agent
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "fact-editor", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if agent, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if err = tx.EnsureAgentRoots(agent.ID); err != nil {
			t.Fatalf("EnsureAgentRoots: %s", err)
		}
		if _, err = tx.PutAgentNode(&models.AgentNode{
			AgentID: agent.ID, Path: "people/alice-chen", Kind: models.NodePerson, Name: "Alice Chen",
		}); err != nil {
			t.Fatalf("PutAgentNode: %s", err)
		}
	})

	principal := &api.Principal{
		User: owner,
		Permissions: models.NewEffectivePermissions([]models.Grant{
			{Permission: models.PermissionAgentUse},
		}),
	}
	resolver := newEndpoint(t, database, nil, nil)

	// audiencesOf reads them back in a form a failure can be read from.
	audiencesOf := func(fact *models.AgentFact) string {
		names := make([]string, 0, len(fact.Audiences))
		for _, audience := range fact.Audiences {
			names = append(names, string(audience))
		}
		return strings.Join(names, ",")
	}

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx)

		written, err := resolver.SaveAgentFact(ctx, apigraph.SaveAgentFactArguments{
			Path:      "people/alice-chen",
			Text:      "Alice reads the Friday note before anyone else.",
			Audiences: []string{"triage", "reply"},
		})
		if err != nil {
			t.Fatalf("SaveAgentFact: %s", err)
		}
		if got := audiencesOf(written); got != "ask,triage,reply" {
			t.Fatalf("a fact is addressed to what it was given, and to the conversation: %q", got)
		}
		if _, err := resolver.SaveAgentFact(ctx, apigraph.SaveAgentFactArguments{
			Path: "people/alice-chen", Kind: "reflection", Text: "Every Friday note is read first by the same person.",
		}); !errors.Is(err, api.ErrInvalidArguments) {
			t.Errorf("a reflection saved by hand: %v", err)
		}

		edited, err := resolver.SaveAgentFact(ctx, apigraph.SaveAgentFactArguments{
			Path:   "people/alice-chen",
			Number: written.Number,
			Text:   "Alice reads the Friday note first.",
		})
		if err != nil {
			t.Fatalf("SaveAgentFact: %s", err)
		}
		if edited.Text != "Alice reads the Friday note first." {
			t.Errorf("the words are the ones typed: %q", edited.Text)
		}
		if got := audiencesOf(edited); got != "ask,triage,reply" {
			t.Errorf("an edit that says nothing about the audiences keeps them: %q", got)
		}

		addressed, err := resolver.SaveAgentFact(ctx, apigraph.SaveAgentFactArguments{
			Path:      "people/alice-chen",
			Number:    written.Number,
			Text:      "Alice reads the Friday note first.",
			Audiences: []string{"summaries"},
		})
		if err != nil {
			t.Fatalf("SaveAgentFact: %s", err)
		}
		if got := audiencesOf(addressed); got != "ask,summaries" {
			t.Errorf("an edit that names audiences sets them: %q", got)
		}

		// An empty list is a request, not a silence: it takes the fact
		// away from every unattended run and leaves the conversation.
		cleared, err := resolver.SaveAgentFact(ctx, apigraph.SaveAgentFactArguments{
			Path:      "people/alice-chen",
			Number:    written.Number,
			Text:      "Alice reads the Friday note first.",
			Audiences: []string{},
		})
		if err != nil {
			t.Fatalf("SaveAgentFact: %s", err)
		}
		if got := audiencesOf(cleared); got != "ask" {
			t.Errorf("an empty list clears them: %q", got)
		}
	})
}

// The query behind `teanode agent memory evaluate`: what a turn asking
// this question would have been carried, without a turn.
//
// It is the one query whose answer is graded rather than read, so what
// matters is that a page the question touches comes back with the facts
// on it, addressed by the path a question set names -- and that asking
// costs nothing, which is why it goes through the recall a turn uses
// rather than starting one.
func TestRecallAgentMemoryAnswersWithWhatATurnWouldCarry(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()

	var owner *models.User
	var found *models.Agent
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "recaller", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if found, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if err = tx.EnsureAgentRoots(found.ID); err != nil {
			t.Fatalf("EnsureAgentRoots: %s", err)
		}
		node, err := tx.PutAgentNode(&models.AgentNode{
			AgentID: found.ID, Path: "projects/portal", Kind: models.NodeProject, Name: "Portal",
		})
		if err != nil {
			t.Fatalf("PutAgentNode: %s", err)
		}
		if _, err := tx.AddAgentFact(&models.AgentFact{
			AgentID: found.ID, NodeID: node.ID, Kind: models.FactPlain,
			Text:      "The portal runs on the Frankfurt cluster.",
			Audiences: []models.AgentAudience{models.AudienceAsk},
		}); err != nil {
			t.Fatalf("AddAgentFact: %s", err)
		}
	})

	configuration := config.Default()
	worker := agentpackage.New(&agentpackage.Settings{
		Database:      database,
		Configuration: func() *config.Configuration { return configuration },
		Instance:      "test", Tick: time.Hour,
	})
	principal := &api.Principal{
		User: owner,
		Permissions: models.NewEffectivePermissions([]models.Grant{
			{Permission: models.PermissionAgentUse},
		}),
	}
	resolver := newEndpoint(t, database, nil, &api.Settings{Agent: worker})

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx)

		recalled, err := resolver.RecallAgentMemory(ctx, apigraph.RecallAgentMemoryArguments{
			Question: "which cluster does the portal run on?",
		})
		if err != nil {
			t.Fatalf("RecallAgentMemory: %s", err)
		}
		carried := ""
		for _, page := range recalled.Pages {
			for _, fact := range page.Facts {
				carried += page.Path + " #" + strconv.Itoa(fact.Number) + " " + fact.Text + "\n"
			}
		}
		if !strings.Contains(carried, "projects/portal") || !strings.Contains(carried, "Frankfurt") {
			t.Fatalf("the page the question is about comes back with its facts:\n%s", carried)
		}

		// Nothing was asked, so nothing is carried, and the pages are an
		// empty list rather than nothing at all: a question set's abstain
		// questions are graded on exactly this answer.
		empty, err := resolver.RecallAgentMemory(ctx, apigraph.RecallAgentMemoryArguments{Question: "   "})
		if err != nil {
			t.Fatalf("RecallAgentMemory(nothing): %s", err)
		}
		if empty.Pages == nil || len(empty.Pages) != 0 {
			t.Errorf("a question with no words carries nothing, and carried %v", empty.Pages)
		}
	})
}

// A page may be linked to far more pages than a drawing can hold. The
// explorer draws what this returns, and it returned every link: expanding a
// page with hundreds of them put hundreds of circles on the canvas at once
// and the drawing was gone. Children have always stopped at the same
// number. The strongest links are the ones kept, since those are the ones
// the drawing is for.
func TestNeighboursAreCappedAtTheStrongestLinks(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()

	var owner *models.User
	var found *models.Agent
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if owner, err = tx.CreateUser(&models.User{Username: "explorer", Name: "Alice Example"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		if found, err = tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Bertie"}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if err = tx.EnsureAgentRoots(found.ID); err != nil {
			t.Fatalf("EnsureAgentRoots: %s", err)
		}
		middle, err := tx.PutAgentNode(&models.AgentNode{
			AgentID: found.ID, Path: "topics/harbour", Kind: models.NodeTopic, Name: "Harbour",
		})
		if err != nil {
			t.Fatalf("PutAgentNode: %s", err)
		}
		// Far more than the drawing holds, and the weights climb with the
		// number, so the strongest are the ones made last.
		for index := 0; index < memory.NeighbourLimit*4; index++ {
			other, err := tx.PutAgentNode(&models.AgentNode{
				AgentID: found.ID, Path: fmt.Sprintf("topics/jetty-%03d", index),
				Kind: models.NodeTopic, Name: fmt.Sprintf("Jetty %03d", index),
			})
			if err != nil {
				t.Fatalf("PutAgentNode: %s", err)
			}
			if err := tx.PutAgentEdge(&models.AgentEdge{
				AgentID: found.ID, FromID: middle.ID, ToID: other.ID,
				Relation: models.EdgeUses, Weight: float32(index) / 100,
				Status: models.EdgeStated,
			}); err != nil {
				t.Fatalf("PutAgentEdge: %s", err)
			}
		}
	})

	principal := &api.Principal{
		User: owner,
		Permissions: models.NewEffectivePermissions([]models.Grant{
			{Permission: models.PermissionAgentUse},
		}),
	}
	resolver := newEndpoint(t, database, nil, nil)

	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), principal), tx)
		around, err := resolver.AgentGraphNeighbours(ctx, apigraph.AgentGraphPageArguments{Path: "topics/harbour"})
		if err != nil {
			t.Fatalf("AgentGraphNeighbours: %s", err)
		}
		linked := 0
		weakest := float64(0)
		for _, neighbour := range around.Neighbours {
			if neighbour.Relation == "" {
				continue // a child, which is counted separately
			}
			linked++
			if weakest == 0 || neighbour.Weight < weakest {
				weakest = neighbour.Weight
			}
		}
		if linked > memory.NeighbourLimit {
			t.Errorf("%d links came back, more than the %d a drawing holds", linked, memory.NeighbourLimit)
		}
		if linked != memory.NeighbourLimit {
			t.Errorf("%d links came back, wanted the full %d", linked, memory.NeighbourLimit)
		}
		// The strongest kept: the weakest one returned is stronger than the
		// weakest that exists, which is zero.
		if weakest <= 0 {
			t.Errorf("the weakest link returned has weight %v, so the weak ones were kept", weakest)
		}
		// And it says how many there really are, so a drawing showing some
		// of them is not silently showing all it knows.
		if around.Links != memory.NeighbourLimit*4 {
			t.Errorf("it reports %d links, wanted all %d the page has", around.Links, memory.NeighbourLimit*4)
		}
	})
}
