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
	if card.Title != "Notes from the build" || card.FeedUrgency != models.FeedUrgencyNow || card.Body != "notes.txt, 22 bytes, sent by a program over MCP." {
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
	if untitled.Title != "chart.png" || untitled.PictureSymbol != "photo" || untitled.Body != "chart.png, 9 bytes." {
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

// Discussing a card that shows a file brings the file with the message: it
// is the message's, and the model is given it as a file the person attached.
func TestDiscussingAFileCardBringsTheFile(t *testing.T) {
	t.Parallel()
	fixture := newMainChatFixture(t)
	notes := fixture.file(t, "notes.txt", "text/plain", []byte("The plan for the week."))
	card, err := fixture.worker.SendFileToFeed(t.Context(), fixture.agent.ID, notes.ID, "Notes", "you")
	if err != nil {
		t.Fatalf("SendFileToFeed: %s", err)
	}
	main := fixture.main(t)
	settings := &AskSettings{Agent: fixture.agent, Conversation: main, Message: "What does this say?", References: []models.AgentReference{{FeedItemID: card.ID}}}
	var saved *models.AgentMessage
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		if saved, err = keepPersonTurn(tx, settings); err != nil {
			t.Fatal(err)
		}
	})
	if len(settings.Attachments) != 1 || settings.Attachments[0].ID != notes.ID {
		t.Fatalf("the turn carries %+v", settings.Attachments)
	}
	if turn := userTurn(t.Context(), fixture.store, settings.Message, settings.Attachments, nil, settings.References); !strings.Contains(turn.Content, "The plan for the week.") {
		t.Errorf("the model is not given the file's text: %s", turn.Content)
	}
	kept := fixture.attachment(t, notes.ID)
	if kept.ConversationID != main.ID || kept.MessageID != saved.ID {
		t.Errorf("the file is in %q under %q, not the message", kept.ConversationID, kept.MessageID)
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
