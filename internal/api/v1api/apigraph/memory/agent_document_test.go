package memory_test

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A fact read out of a screenshot is worth little to somebody who cannot
// see the screenshot. The page carries the files its facts cite, with
// where each came from, and the address to fetch it by -- and only for a
// file this server holds the bytes of.
func TestAPageCarriesTheFilesItsFactsWereReadFrom(test *testing.T) {
	test.Parallel()
	database, release := dbtest.AcquireDatabase(test)
	defer release()

	var owner *models.User
	var screenshot, unkept, thread *models.AgentDocument
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		var ownersAgent *models.Agent
		var source *models.AgentKnowledgeSource
		owner, ownersAgent, source = graphtest.AnAgentWithASource(test, tx, "page-files-owner", "Alice Example")
		screenshot = graphtest.AnAttachment(test, tx, ownersAgent, source, "cell-stopped.png", "hash-of-the-screenshot", map[string]any{
			"contentType": "image/png", "channel": "#support", "thread": "the cell stopped again",
		})
		unkept = graphtest.AnAttachment(test, tx, ownersAgent, source, "not-fetched.png", "", map[string]any{
			"contentType": "image/png",
		})
		var err error
		if thread, err = tx.PutAgentDocument(&models.AgentDocument{
			AgentID: ownersAgent.ID, SourceID: source.ID, ExternalID: "posts/support.jsonl#12",
			Kind: models.DocumentChat, Title: "support, 16 October",
		}); err != nil {
			test.Fatalf("PutAgentDocument: %s", err)
		}
		if err := tx.EnsureAgentRoots(ownersAgent.ID); err != nil {
			test.Fatalf("EnsureAgentRoots: %s", err)
		}
		node, err := tx.PutAgentNode(&models.AgentNode{
			AgentID: ownersAgent.ID, Path: "projects/rosedale", Kind: models.NodeProject, Name: "Rosedale",
		})
		if err != nil {
			test.Fatalf("PutAgentNode: %s", err)
		}
		// One fact citing the picture and the thread it was posted in,
		// and one citing a file whose bytes are not here.
		if _, err := tx.AddAgentFact(&models.AgentFact{
			AgentID: ownersAgent.ID, NodeID: node.ID, Kind: models.FactPlain,
			Text: "The cell stopped with the container empty on 16 October.",
			Evidence: []models.Evidence{
				{Kind: models.EvidenceDocument, ID: screenshot.ID, Quote: "Container is empty"},
				{Kind: models.EvidenceChat, ID: thread.ID},
			},
		}); err != nil {
			test.Fatalf("AddAgentFact: %s", err)
		}
		if _, err := tx.AddAgentFact(&models.AgentFact{
			AgentID: ownersAgent.ID, NodeID: node.ID, Kind: models.FactPlain,
			Text:     "The shift changed at six.",
			Evidence: []models.Evidence{{Kind: models.EvidenceDocument, ID: unkept.ID}},
		}); err != nil {
			test.Fatalf("AddAgentFact: %s", err)
		}
	})

	resolver := newEndpoint(test, database, nil, nil)
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), graphtest.AsAgentPerson(owner)), tx)
		page, err := resolver.AgentGraphPage(ctx, apigraph.AgentGraphPageReadArguments{Path: "projects/rosedale"})
		if err != nil {
			test.Fatalf("AgentGraphPage: %s", err)
		}
		if len(page.Attachments) != 2 {
			test.Fatalf("the page carries its two files, and carries %d: %+v", len(page.Attachments), page.Attachments)
		}
		files := map[string]*apigraph.AgentAttachmentFile{}
		for _, file := range page.Attachments {
			files[file.DocumentID] = file
		}
		shown := files[screenshot.ID]
		switch {
		case shown == nil:
			test.Fatalf("the picture the first fact was read from is not on the page: %+v", page.Attachments)
		case shown.Name != "cell-stopped.png":
			test.Errorf("the file is named %q", shown.Name)
		case shown.ContentType != "image/png":
			test.Errorf("the file is a %q", shown.ContentType)
		case shown.Channel != "#support" || shown.Thread != "the cell stopped again":
			test.Errorf("the file says where it came from: %+v", shown)
		case shown.Path != api.AgentDocumentFilePath(screenshot.ID):
			test.Errorf("the file is fetched from %q", shown.Path)
		}
		// A file whose bytes are not here has no address, so nothing
		// links to a picture that would not load.
		if file := files[unkept.ID]; file == nil || file.Path != "" {
			test.Errorf("a file with no bytes kept for it is offered at %+v", file)
		}
		// And a chat unit cited beside the picture is not a file: it has
		// nothing to show.
		if _, cited := files[thread.ID]; cited {
			test.Errorf("a chat thread was carried as though it were a file")
		}
	})
}

// An answer in the drawer carries text and nothing else, so a screenshot
// it was read out of cannot be attached to it. It does not have to: the
// agent cites what it used, as "projects/rosedale#1", and a citation
// resolves to its fact and from there to the file behind it. That is what
// lets the conversation show the evidence rather than ask for it to be
// taken on trust.
func TestACitationResolvesToTheFileTheFactWasReadFrom(test *testing.T) {
	test.Parallel()
	database, release := dbtest.AcquireDatabase(test)
	defer release()

	var owner, stranger *models.User
	var screenshot *models.AgentDocument
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		var ownersAgent *models.Agent
		var source *models.AgentKnowledgeSource
		owner, ownersAgent, source = graphtest.AnAgentWithASource(test, tx, "citation-owner", "Alice Example")
		screenshot = graphtest.AnAttachment(test, tx, ownersAgent, source, "cell-stopped.png", "hash-of-the-screenshot", map[string]any{
			"contentType": "image/png", "channel": "#support", "thread": "the cell stopped again",
		})
		if err := tx.EnsureAgentRoots(ownersAgent.ID); err != nil {
			test.Fatalf("EnsureAgentRoots: %s", err)
		}
		node, err := tx.PutAgentNode(&models.AgentNode{
			AgentID: ownersAgent.ID, Path: "projects/rosedale", Kind: models.NodeProject, Name: "Rosedale",
		})
		if err != nil {
			test.Fatalf("PutAgentNode: %s", err)
		}
		if _, err := tx.AddAgentFact(&models.AgentFact{
			AgentID: ownersAgent.ID, NodeID: node.ID, Kind: models.FactPlain,
			Text:     "The cell stopped with the container empty on 16 October.",
			Evidence: []models.Evidence{{Kind: models.EvidenceDocument, ID: "[" + screenshot.ID + "]"}},
		}); err != nil {
			test.Fatalf("AddAgentFact: %s", err)
		}
		// A second fact, read out of words rather than out of a picture.
		if _, err := tx.AddAgentFact(&models.AgentFact{
			AgentID: ownersAgent.ID, NodeID: node.ID, Kind: models.FactPlain,
			Text:     "The shift changed at six.",
			Evidence: []models.Evidence{{Kind: models.EvidenceConversation, ID: "a-conversation"}},
		}); err != nil {
			test.Fatalf("AddAgentFact: %s", err)
		}
		stranger, _, _ = graphtest.AnAgentWithASource(test, tx, "citation-stranger", "Carol Example")
	})

	resolver := newEndpoint(test, database, nil, nil)
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), graphtest.AsAgentPerson(owner)), tx)
		cited, err := resolver.AgentCitedAttachments(ctx, apigraph.AgentCitedAttachmentsArguments{Citations: []string{
			"projects/rosedale#1",
			// The same one again, a fact read out of words, a fact that
			// is not there, a page that is not there, and something that
			// is not a citation at all: none of them is an answer, and
			// none of them is a failure.
			"projects/rosedale#1",
			"projects/rosedale#2",
			"projects/rosedale#99",
			"projects/nowhere#1",
			"not a citation",
		}})
		if err != nil {
			test.Fatalf("AgentCitedAttachments: %s", err)
		}
		if len(cited) != 1 {
			test.Fatalf("one citation has a file behind it, and the answer is %+v", cited)
		}
		switch {
		case cited[0].Citation != "projects/rosedale#1":
			test.Errorf("the answer says which citation it is for: %q", cited[0].Citation)
		case len(cited[0].Files) != 1:
			test.Fatalf("the citation has one file behind it: %+v", cited[0].Files)
		case cited[0].Files[0].DocumentID != screenshot.ID:
			test.Errorf("the file behind it is %q", cited[0].Files[0].DocumentID)
		case cited[0].Files[0].Name != "cell-stopped.png":
			test.Errorf("the file is named %q", cited[0].Files[0].Name)
		case cited[0].Files[0].Thread != "the cell stopped again":
			test.Errorf("the file says where it came from: %+v", cited[0].Files[0])
		case cited[0].Files[0].Path != api.AgentDocumentFilePath(screenshot.ID):
			test.Errorf("the file is fetched from %q", cited[0].Files[0].Path)
		}

		// Somebody else's citation reads their own graph, which has no
		// such page: a path out of another person's conversation is not a
		// way into their files.
		strangersContext := api.ContextWithTransaction(api.ContextWithPrincipal(context.Background(), graphtest.AsAgentPerson(stranger)), tx)
		theirs, err := resolver.AgentCitedAttachments(strangersContext, apigraph.AgentCitedAttachmentsArguments{
			Citations: []string{"projects/rosedale#1"},
		})
		if err != nil || len(theirs) != 0 {
			test.Errorf("another person's citation resolved to %+v: %v", theirs, err)
		}
	})
}
