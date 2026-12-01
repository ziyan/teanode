package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// A file sent to the person's feed: by a program over MCP, by the agent from
// another conversation or a run nobody is present for, or by the person from
// the command line. It is a card of its own, told to the phone, that shows the
// file; the file is kept while the card holds it, and goes with the message
// that discusses the card.

// SendToFeed keeps the file for a card and posts it (tools.MainChatSending).
func (self *AskRun) SendToFeed(ctx context.Context, attachmentId, caption, sentBy string) (string, error) {
	return self.agent.sendToFeed(ctx, self.settings.Agent.ID, attachmentId, caption, sentBy)
}

// SendToFeed is AskRun's (tools.MainChatSending).
func (self *directRun) SendToFeed(ctx context.Context, attachmentId, caption, sentBy string) (string, error) {
	return self.agent.sendToFeed(ctx, self.agentModel.ID, attachmentId, caption, sentBy)
}

func (self *Agent) sendToFeed(ctx context.Context, agentId, attachmentId, caption, sentBy string) (string, error) {
	item, err := self.SendFileToFeed(ctx, agentId, attachmentId, caption, sentBy)
	if err != nil {
		return "", err
	}
	return item.ID, nil
}

// SendFileToFeed keeps one of the agent's files for a card of its person's
// feed, with a line and who sent it, and posts the card.
func (self *Agent) SendFileToFeed(ctx context.Context, agentId, attachmentId, caption, sentBy string) (*models.AgentFeedItem, error) {
	caption, sentBy = strings.TrimSpace(caption), strings.TrimSpace(sentBy)
	var attachment *models.AgentAttachment
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		attachment, err = tx.GetAgentAttachment(attachmentId)
		return err
	}); err != nil {
		return nil, err
	}
	if attachment == nil || attachment.AgentID != agentId {
		return nil, db.ErrNotFound
	}
	// What a model reads of the file is read out now, as for a file the
	// person attaches, so that discussing the card can read a page or a PDF
	// and not only look at a picture.
	text := attachment.Text
	if text == "" && self.settings.Storage != nil {
		if content, err := self.settings.Storage.GetFile(ctx, attachment.ID); err == nil {
			text = ExtractAttachmentText(ctx, attachment.Name, attachment.ContentType, content)
		} else {
			log.Warningf("cannot read file %q to keep its text for the feed: %s", attachment.ID, err)
		}
	}
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if err := tx.KeepAgentAttachmentForFeed(agentId, attachmentId, caption, sentBy, text); err != nil {
			return err
		}
		attachment, err = tx.GetAgentAttachment(attachmentId)
		return err
	}); err != nil {
		return nil, err
	}
	stored, _, err := self.PostFeedItem(ctx, &FeedPost{AgentID: agentId, Item: fileCard(attachment)})
	if err != nil {
		return nil, err
	}
	return stored, nil
}

// fileCard is the card a file sent to the feed is: titled with the line sent
// with it, or else the file's name, saying who sent it (the apps show the
// file's name, type and size on its row), and told to the phone because the
// person asked for the file.
func fileCard(attachment *models.AgentAttachment) *models.AgentFeedItem {
	title := attachment.Caption
	if title == "" {
		title = attachment.Name
	}
	body := ""
	if attachment.SentBy != "" {
		body = fmt.Sprintf("Sent by %s.", attachment.SentBy)
	}
	symbol := "doc"
	if strings.HasPrefix(attachment.ContentType, "image/") {
		symbol = "photo"
	}
	return &models.AgentFeedItem{
		FeedItemKind: models.FeedItemUpdate, FeedSourceKind: models.FeedSourceAgent, FeedUrgency: models.FeedUrgencyNow,
		Title: title, Body: body, PictureSymbol: symbol,
		FeedMedia: []models.FeedMedia{{
			FeedMediaKind: models.FeedMediaFile, FileAttachmentID: attachment.ID,
			FileName: attachment.Name, FileContentType: attachment.ContentType, FileSize: attachment.Size,
		}},
	}
}
