package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A file sent to the feed is a card of its own that shows it, told to the
// phone, with the text a model reads of it kept; the file is the card's,
// in no conversation.
func TestAFileSentToTheFeedIsACardThatShowsIt(t *testing.T) {
	t.Parallel()
	fixture := newMainChatFixture(t)
	notes := fixture.file(t, "notes.txt", "text/plain", []byte("The plan for the week."))

	card, err := fixture.worker.SendFileToFeed(t.Context(), fixture.agent.ID, notes.ID, "Notes from the build", "a program over MCP")
	if err != nil {
		t.Fatalf("SendFileToFeed: %s", err)
	}
	if card.Title != "Notes from the build" || card.FeedUrgency != models.FeedUrgencyNow || card.Body != "Sent by a program over MCP." {
		t.Errorf("the card is %q %q %q", card.Title, card.FeedUrgency, card.Body)
	}
	if len(card.FeedMedia) != 1 || card.FeedMedia[0].FeedMediaKind != models.FeedMediaFile || card.FeedMedia[0].FileAttachmentID != notes.ID ||
		card.FeedMedia[0].FileName != "notes.txt" || card.FeedMedia[0].FileSize != 22 || card.FeedMedia[0].MediaKey == "" {
		t.Fatalf("the card shows %+v", card.FeedMedia)
	}
	kept := fixture.attachment(t, notes.ID)
	if kept.MessageID != models.AttachmentMessageFeed || kept.ConversationID != "" || kept.Text != "The plan for the week." {
		t.Errorf("the file is kept as %q in %q with text %q", kept.MessageID, kept.ConversationID, kept.Text)
	}

	// With no caption the card is titled with the file's name.
	chart := fixture.file(t, "chart.png", "image/png", []byte("a picture"))
	untitled, err := fixture.worker.SendFileToFeed(t.Context(), fixture.agent.ID, chart.ID, "", "")
	if err != nil {
		t.Fatalf("SendFileToFeed: %s", err)
	}
	if untitled.Title != "chart.png" || untitled.PictureSymbol != "photo" || untitled.Body != "" {
		t.Errorf("the untitled card is %q %q %q", untitled.Title, untitled.PictureSymbol, untitled.Body)
	}

	// Another agent's file is not sent.
	var other *models.Agent
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		stranger, err := tx.CreateUser(&models.User{Username: "stranger", Name: "Another Example", Timezone: "UTC"})
		if err != nil {
			t.Fatal(err)
		}
		if other, err = tx.CreateAgent(&models.Agent{UserID: stranger.ID, Enabled: true}); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := fixture.worker.SendFileToFeed(t.Context(), other.ID, notes.ID, "", ""); err == nil {
		t.Error("another agent sent a file that is not its own")
	}
}

// Discussing a card that shows a file brings a copy of the file with the
// message: the copy is the message's, and the model is given it as a file the
// person attached. The card keeps its own, so discussing it again brings
// another copy and leaves the first message's where it was.
func TestDiscussingAFileCardBringsTheFile(t *testing.T) {
	t.Parallel()
	fixture := newMainChatFixture(t)
	notes := fixture.file(t, "notes.txt", "text/plain", []byte("The plan for the week."))
	card, err := fixture.worker.SendFileToFeed(t.Context(), fixture.agent.ID, notes.ID, "Notes", "you")
	if err != nil {
		t.Fatalf("SendFileToFeed: %s", err)
	}
	main := fixture.main(t)
	discuss := func() (*AskSettings, *models.AgentMessage) {
		t.Helper()
		settings := &AskSettings{Agent: fixture.agent, Conversation: main, Message: "What does this say?", References: []models.AgentReference{{FeedItemID: card.ID}}}
		var saved *models.AgentMessage
		dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
			if saved, err = keepPersonTurn(t.Context(), tx, fixture.store, settings); err != nil {
				t.Fatal(err)
			}
		})
		return settings, saved
	}

	first, firstMessage := discuss()
	if len(first.Attachments) != 1 || first.Attachments[0].ID == notes.ID || first.Attachments[0].Name != "notes.txt" {
		t.Fatalf("the turn carries %+v, not a copy of the card's file", first.Attachments)
	}
	if turn := userTurn(t.Context(), fixture.store, first.Message, first.Attachments, nil, first.References); !strings.Contains(turn.Content, "The plan for the week.") {
		t.Errorf("the model is not given the file's text: %s", turn.Content)
	}
	copied := fixture.attachment(t, first.Attachments[0].ID)
	if copied.ConversationID != main.ID || copied.MessageID != firstMessage.ID {
		t.Errorf("the copy is in %q under %q, not the message", copied.ConversationID, copied.MessageID)
	}
	if content, err := fixture.store.GetFile(t.Context(), copied.ID); err != nil || string(content) != "The plan for the week." {
		t.Errorf("the copy holds %q (%v)", content, err)
	}
	if kept := fixture.attachment(t, notes.ID); kept.MessageID != models.AttachmentMessageFeed || kept.ConversationID != "" {
		t.Errorf("the card's file moved to %q under %q", kept.ConversationID, kept.MessageID)
	}

	second, _ := discuss()
	if len(second.Attachments) != 1 || second.Attachments[0].ID == copied.ID || second.Attachments[0].ID == notes.ID {
		t.Fatalf("the second turn carries %+v, not a copy of its own", second.Attachments)
	}
	if still := fixture.attachment(t, copied.ID); still.MessageID != firstMessage.ID {
		t.Errorf("the second message took the first one's file: it is under %q", still.MessageID)
	}
}

// A file no card shows any more goes with the sweep of orphans; one a card
// shows is kept.
func TestAFeedFileIsKeptWhileACardShowsIt(t *testing.T) {
	t.Parallel()
	fixture := newMainChatFixture(t)
	notes := fixture.file(t, "notes.txt", "text/plain", []byte("notes"))
	card, err := fixture.worker.SendFileToFeed(t.Context(), fixture.agent.ID, notes.ID, "", "")
	if err != nil {
		t.Fatalf("SendFileToFeed: %s", err)
	}
	isOrphan := func() bool {
		t.Helper()
		var orphans []*models.AgentAttachment
		dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
			if orphans, err = tx.ListOrphanAgentAttachments(time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		})
		for _, orphan := range orphans {
			if orphan.ID == notes.ID {
				return true
			}
		}
		return false
	}
	if isOrphan() {
		t.Fatal("the file of a card is swept as an orphan")
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		if err := tx.DeleteAgentFeedItem(card.ID); err != nil {
			t.Fatal(err)
		}
	})
	if !isOrphan() {
		t.Error("the file of a deleted card is kept")
	}
}

// An upload for the feed whose card could not be posted waits for its bytes
// again; a file a message holds is left where it is.
func TestAFeedUploadThatCouldNotBePostedWaitsAgain(t *testing.T) {
	t.Parallel()
	fixture := newMainChatFixture(t)
	notes := fixture.file(t, "notes.txt", "text/plain", []byte("notes"))
	held := fixture.file(t, "held.txt", "text/plain", []byte("held"))
	main := fixture.main(t)
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		if err := tx.KeepAgentAttachmentForFeed(fixture.agent.ID, notes.ID, "", "a program", ""); err != nil {
			t.Fatal(err)
		}
		if err := tx.ClaimAgentAttachments([]string{held.ID}, main.ID, "01m0message000000000000001"); err != nil {
			t.Fatal(err)
		}
		for _, attachmentId := range []string{notes.ID, held.ID} {
			if err := tx.ReopenAgentAttachmentUploadForFeed(attachmentId); err != nil {
				t.Fatal(err)
			}
		}
	})
	if reopened := fixture.attachment(t, notes.ID); reopened.MessageID != models.AttachmentMessageUploadFeed {
		t.Errorf("the file waits as %q", reopened.MessageID)
	}
	if kept := fixture.attachment(t, held.ID); kept.MessageID != "01m0message000000000000001" {
		t.Errorf("a message's file was reopened: %q", kept.MessageID)
	}
}

// A card shows a file only as it is: one of the agent's own, under its own
// name, type and size, whatever the post said of it.
func TestACardShowsOnlyTheAgentsOwnFileAsItIs(t *testing.T) {
	t.Parallel()
	fixture := newMainChatFixture(t)
	notes := fixture.file(t, "notes.txt", "text/plain", []byte("notes"))
	named := fileCard(notes)
	named.FeedMedia[0].FileName, named.FeedMedia[0].FileSize = "invoice.pdf", 999
	stored, _, err := fixture.worker.PostFeedItem(t.Context(), &FeedPost{AgentID: fixture.agent.ID, Item: named})
	if err != nil {
		t.Fatalf("PostFeedItem: %s", err)
	}
	if entry := stored.FeedMedia[0]; entry.FileName != "notes.txt" || entry.FileSize != 5 || entry.FileContentType != "text/plain" {
		t.Errorf("the card shows the file as %q %q %d", entry.FileName, entry.FileContentType, entry.FileSize)
	}

	var other *models.Agent
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		stranger, err := tx.CreateUser(&models.User{Username: "file-stranger", Name: "Another Example", Timezone: "UTC"})
		if err != nil {
			t.Fatal(err)
		}
		if other, err = tx.CreateAgent(&models.Agent{UserID: stranger.ID, Enabled: true}); err != nil {
			t.Fatal(err)
		}
	})
	if _, _, err := fixture.worker.PostFeedItem(t.Context(), &FeedPost{AgentID: other.ID, Item: fileCard(notes)}); err == nil || !strings.Contains(err.Error(), "not a file of the agent's") {
		t.Errorf("another agent's card shows a file that is not its own: %v", err)
	}
}
