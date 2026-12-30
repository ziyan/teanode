package db

import (
	"fmt"
	"time"

	"github.com/ziyan/teanode/internal/models"
	"gorm.io/gorm"
)

// AttachmentOperation is the files a person hands their agent in a
// conversation: the rows here, the bytes in the spool under the same id.
type AttachmentOperation interface {
	CreateAgentAttachment(attachment *models.AgentAttachment) (*models.AgentAttachment, error)
	GetAgentAttachment(attachmentId string) (*models.AgentAttachment, error)

	// GetAgentAttachmentOfPhoto is the copy of a photo made to be read as a
	// document, or nil when there is none.
	GetAgentAttachmentOfPhoto(agentId, photoId string) (*models.AgentAttachment, error)

	// GetAgentAttachments reads several by id, in the order given; one
	// that does not exist is left out.
	GetAgentAttachments(attachmentIds []string) ([]*models.AgentAttachment, error)

	// ClaimAgentAttachments binds uploaded files to the message they came
	// with, so that they are the conversation's from then on.
	ClaimAgentAttachments(attachmentIds []string, conversationId, messageId string) error

	// ListAgentAttachments is every file of a conversation, oldest first,
	// or every file of an agent when the conversation is empty.
	ListAgentAttachments(agentId, conversationId string) ([]*models.AgentAttachment, error)

	// ListOrphanAgentAttachments is what was uploaded and never sent with
	// a turn, older than the given time, for the sweep. A photo or PDF a
	// finance receipt was read from is not an orphan: the receipt holds
	// it. Nor is one uploaded to a finance transaction as its receipt,
	// waiting to be read, while that finance transaction exists, nor one
	// handed in as a paystub or a tax form, until TaxDocumentUnreadRetention
	// has passed with nothing read out of it.
	ListOrphanAgentAttachments(before time.Time) ([]*models.AgentAttachment, error)

	// DetachReceiptAttachments takes a conversation's files that a finance
	// receipt was read from, and those handed in as a paystub or a tax
	// form, out of the conversation, for deleting the conversation without
	// them: they no longer name a conversation or a message, and go when
	// their receipt, paystub or tax form is deleted.
	DetachReceiptAttachments(agentId, conversationId string) error

	DeleteAgentAttachment(attachmentId string) error

	// ChatAttachmentBytes is how much the agent's person keeps of the files
	// they sent in chats: the size of the agent's files that came with a chat
	// message that is still there. A file handed to the agent, or one
	// uploaded and not sent yet, is not counted.
	ChatAttachmentBytes(agentId string) (int64, error)

	// SetAgentAttachmentFinanceTransaction records the finance transaction
	// an upload of the agent's is the receipt for. ErrNotFound when the
	// agent has no such upload or no such finance transaction.
	SetAgentAttachmentFinanceTransaction(agentId, attachmentId, financeTransactionId string) error

	// MarkAgentAttachmentTaxDocument records that an upload of the agent's
	// was handed in as a paystub or a tax form, and forgets the text kept
	// of it, unless a message of a conversation carries it: the turns
	// after it read that text, already masked when it was kept, and
	// would lose the file. ErrNotFound when the agent has no such upload.
	MarkAgentAttachmentTaxDocument(agentId, attachmentId string) error

	// QueueAgentAttachmentForMainChat marks a file of the agent's as sent
	// to the main chat, with the line sent with it and who sent it, to be
	// posted once no turn runs there. ErrNotFound when the agent has no
	// such file.
	QueueAgentAttachmentForMainChat(agentId, attachmentId, caption, sentBy string) error

	// ListAgentAttachmentsWaitingForMainChat is the files sent to a main
	// chat and not posted yet, oldest first; one still waiting for its
	// upload is not among them.
	ListAgentAttachmentsWaitingForMainChat(limit int) ([]*models.AgentAttachment, error)

	// PostedAgentAttachmentToMainChat records that a waiting file was
	// posted into the main chat: it is that conversation's, and waits no
	// more. False when it was not waiting, because another sweep posted it.
	PostedAgentAttachmentToMainChat(attachmentId, conversationId string) (bool, error)

	// FinishAgentAttachmentUpload records that the bytes of a file waiting
	// for its upload arrived, with their size and type: one for the main
	// chat is then handed over, one for the feed kept for its card. False
	// when the file is not waiting for one, because it was uploaded already.
	FinishAgentAttachmentUpload(attachmentId, contentType string, size int64) (bool, error)
	// ReopenAgentAttachmentUploadForFeed puts an upload for the feed whose
	// card could not be posted back to waiting for its bytes, so the
	// program can send them again. Only a file no message holds.
	ReopenAgentAttachmentUploadForFeed(attachmentId string) error

	// KeepAgentAttachmentForFeed marks a file of the agent's as shown by a
	// card of the feed, with the line sent with it, who sent it, and the
	// text a model reads of it: it belongs to no conversation, and is kept
	// while a card holds it. ErrNotFound when the agent has no such file.
	KeepAgentAttachmentForFeed(agentId, attachmentId, caption, sentBy, text string) error
}

// TaxDocumentUnreadRetention is how long a file handed in as a paystub or
// a tax form is kept when nothing was read out of it: time enough for the
// reading job's retries and for the person to notice and read it again.
const TaxDocumentUnreadRetention = 30 * 24 * time.Hour

type agentAttachmentModel struct {
	ID             string    `gorm:"column:id;primaryKey"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	AgentID        string    `gorm:"column:agent_id"`
	ConversationID string    `gorm:"column:conversation_id"`
	MessageID      string    `gorm:"column:message_id"`
	Name           string    `gorm:"column:name"`
	ContentType    string    `gorm:"column:content_type"`
	Size           int64     `gorm:"column:size"`
	Text           string    `gorm:"column:text"`

	FinanceTransactionID *string `gorm:"column:finance_transaction_id"`
	IsTaxDocument        bool    `gorm:"column:is_tax_document"`
	PhotoID              string  `gorm:"column:photo_id"`

	Caption          string     `gorm:"column:caption"`
	SentBy           string     `gorm:"column:sent_by"`
	MainChatQueuedAt *time.Time `gorm:"column:main_chat_queued_at"`

	AudioDurationMS int64  `gorm:"column:audio_duration_ms"`
	AudioWaveform   string `gorm:"column:audio_waveform"`
}

func (agentAttachmentModel) TableName() string { return "agent_attachment" }

func attachmentFromModel(model *agentAttachmentModel) *models.AgentAttachment {
	return &models.AgentAttachment{
		ID: model.ID, CreatedAt: model.CreatedAt.In(time.Local), AgentID: model.AgentID,
		ConversationID: model.ConversationID, MessageID: model.MessageID,
		Name: model.Name, ContentType: model.ContentType, Size: model.Size, Text: model.Text,
		FinanceTransactionID: optionalString(model.FinanceTransactionID), IsTaxDocument: model.IsTaxDocument,
		PhotoID: model.PhotoID, Caption: model.Caption, SentBy: model.SentBy, MainChatQueuedAt: model.MainChatQueuedAt,
		AudioDurationMS: model.AudioDurationMS, AudioWaveform: model.AudioWaveform,
	}
}

func (self *transaction) CreateAgentAttachment(attachment *models.AgentAttachment) (*models.AgentAttachment, error) {
	if attachment.AgentID == "" || attachment.Name == "" {
		return nil, fmt.Errorf("db: an attachment needs an agent and a name")
	}
	model := &agentAttachmentModel{
		ID: newId(), CreatedAt: time.Now(), AgentID: attachment.AgentID,
		ConversationID: attachment.ConversationID, MessageID: attachment.MessageID,
		Name: truncateRunes(attachment.Name, 255), ContentType: truncateRunes(attachment.ContentType, 128),
		Size: attachment.Size, Text: attachment.Text, IsTaxDocument: attachment.IsTaxDocument,
		PhotoID: attachment.PhotoID, Caption: attachment.Caption, SentBy: truncateRunes(attachment.SentBy, 255),
		AudioDurationMS: attachment.AudioDurationMS, AudioWaveform: attachment.AudioWaveform,
	}
	if attachment.IsTaxDocument {
		model.Text = ""
	}
	if err := self.tx.Create(model).Error; err != nil {
		return nil, err
	}
	return attachmentFromModel(model), nil
}

func (self *transaction) ChatAttachmentBytes(agentId string) (int64, error) {
	var total int64
	if err := self.tx.Raw(`SELECT COALESCE(SUM(attachment."size"), 0) FROM "agent_attachment" attachment
		WHERE attachment."agent_id" = ? AND attachment."message_id" <> ''
		  AND EXISTS (SELECT 1 FROM "chat_message" message WHERE message."id" = attachment."message_id")`, agentId).Scan(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func (self *transaction) GetAgentAttachment(attachmentId string) (*models.AgentAttachment, error) {
	var model agentAttachmentModel
	result := self.tx.Where("\"id\" = ?", attachmentId).Limit(1).Find(&model)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return attachmentFromModel(&model), nil
}

func (self *transaction) GetAgentAttachmentOfPhoto(agentId, photoId string) (*models.AgentAttachment, error) {
	if agentId == "" || photoId == "" {
		return nil, nil
	}
	var model agentAttachmentModel
	result := self.tx.Where("\"agent_id\" = ? AND \"photo_id\" = ?", agentId, photoId).Limit(1).Find(&model)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return attachmentFromModel(&model), nil
}

func (self *transaction) GetAgentAttachments(attachmentIds []string) ([]*models.AgentAttachment, error) {
	if len(attachmentIds) == 0 {
		return nil, nil
	}
	var found []agentAttachmentModel
	if err := self.tx.Where("\"id\" IN ?", attachmentIds).Find(&found).Error; err != nil {
		return nil, err
	}
	byId := map[string]*models.AgentAttachment{}
	for index := range found {
		byId[found[index].ID] = attachmentFromModel(&found[index])
	}
	attachments := make([]*models.AgentAttachment, 0, len(attachmentIds))
	for _, id := range attachmentIds {
		if attachment := byId[id]; attachment != nil {
			attachments = append(attachments, attachment)
		}
	}
	return attachments, nil
}

func (self *transaction) ClaimAgentAttachments(attachmentIds []string, conversationId, messageId string) error {
	if len(attachmentIds) == 0 {
		return nil
	}
	return self.tx.Model(&agentAttachmentModel{}).Where("\"id\" IN ?", attachmentIds).Updates(map[string]any{
		"conversation_id": conversationId, "message_id": messageId,
	}).Error
}

func (self *transaction) ListAgentAttachments(agentId, conversationId string) ([]*models.AgentAttachment, error) {
	query := self.tx.Where("\"agent_id\" = ?", agentId)
	if conversationId != "" {
		query = query.Where("\"conversation_id\" = ?", conversationId)
	}
	var found []agentAttachmentModel
	if err := query.Order("\"created_at\" ASC, \"id\" ASC").Find(&found).Error; err != nil {
		return nil, err
	}
	attachments := make([]*models.AgentAttachment, 0, len(found))
	for index := range found {
		attachments = append(attachments, attachmentFromModel(&found[index]))
	}
	return attachments, nil
}

func (self *transaction) ListOrphanAgentAttachments(before time.Time) ([]*models.AgentAttachment, error) {
	var found []agentAttachmentModel
	// The finance transaction id is set null when its finance transaction
	// is deleted, so a set one names a charge that still exists.
	// A tax document is kept while it waits to be read, and after, by the
	// paystub or tax form read out of it; one nothing was read out of in
	// TaxDocumentUnreadRetention (not a paystub or a W-2 after all, or never
	// readable) goes, since it holds the person's taxpayer number.
	// A file a job is still to read (a photo's copy waiting behind a backlog)
	// is kept until the job has run.
	// A file a program was to upload and never did is an orphan as well,
	// as is a file for the feed no card holds any more: the card was
	// deleted, or changed to show something else.
	// The picture of a coding project goes once neither the project nor a card
	// shows it.
	if err := self.tx.Where(`("message_id" IN ('', 'upload', 'upload_feed', 'upload_coding_project') OR ("message_id" IN ('feed', 'coding_project')
			AND NOT EXISTS (SELECT 1 FROM "agent_feed_item" WHERE "agent_id" = "agent_attachment"."agent_id"
				AND "feed_media" @> jsonb_build_array(jsonb_build_object('fileAttachmentId', "agent_attachment"."id")))
			AND NOT EXISTS (SELECT 1 FROM "coding_project" WHERE "agent_id" = "agent_attachment"."agent_id" AND "picture_attachment_id" = "agent_attachment"."id")))
		AND "created_at" < ? AND "finance_transaction_id" IS NULL
		AND (NOT "is_tax_document" OR ("created_at" < ?
			AND NOT EXISTS (SELECT 1 FROM "agent_finance_paystub" WHERE "agent_attachment_id" = "agent_attachment"."id")
			AND NOT EXISTS (SELECT 1 FROM "agent_finance_tax_form" WHERE "agent_attachment_id" = "agent_attachment"."id")))
		AND NOT EXISTS (SELECT 1 FROM "agent_finance_receipt" WHERE "agent_attachment_id" = "agent_attachment"."id")
		AND NOT EXISTS (SELECT 1 FROM "agent_job" WHERE "agent_id" = "agent_attachment"."agent_id" AND "subject_id" = "agent_attachment"."id" AND "status" IN ('queued', 'running'))`, before, before.Add(-TaxDocumentUnreadRetention)).
		Limit(500).Find(&found).Error; err != nil {
		return nil, err
	}
	attachments := make([]*models.AgentAttachment, 0, len(found))
	for index := range found {
		attachments = append(attachments, attachmentFromModel(&found[index]))
	}
	return attachments, nil
}

func (self *transaction) DetachReceiptAttachments(agentId, conversationId string) error {
	if conversationId == "" {
		return fmt.Errorf("%w: detaching a conversation's receipt files needs the conversation", ErrInvalidArguments)
	}
	return self.tx.Exec(`UPDATE "agent_attachment" SET "conversation_id" = '', "message_id" = ''
		WHERE "agent_id" = ? AND "conversation_id" = ?
		  AND ("is_tax_document" OR EXISTS (SELECT 1 FROM "agent_finance_receipt" WHERE "agent_attachment_id" = "agent_attachment"."id"))`,
		agentId, conversationId).Error
}

func (self *transaction) DeleteAgentAttachment(attachmentId string) error {
	return self.tx.Where("\"id\" = ?", attachmentId).Delete(&agentAttachmentModel{}).Error
}

func (self *transaction) SetAgentAttachmentFinanceTransaction(agentId, attachmentId, financeTransactionId string) error {
	financeTransaction, err := self.GetFinanceTransaction(agentId, financeTransactionId)
	if err != nil {
		return err
	}
	if financeTransaction == nil {
		return ErrNotFound
	}
	updated := self.tx.Model(&agentAttachmentModel{}).Where(`"agent_id" = ? AND "id" = ?`, agentId, attachmentId).
		Update("finance_transaction_id", financeTransaction.ID)
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (self *transaction) MarkAgentAttachmentTaxDocument(agentId, attachmentId string) error {
	updated := self.tx.Model(&agentAttachmentModel{}).Where(`"agent_id" = ? AND "id" = ?`, agentId, attachmentId).
		Updates(map[string]any{"is_tax_document": true, "text": gorm.Expr(`CASE WHEN "message_id" = '' THEN '' ELSE "text" END`)})
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (self *transaction) QueueAgentAttachmentForMainChat(agentId, attachmentId, caption, sentBy string) error {
	updated := self.tx.Model(&agentAttachmentModel{}).Where(`"agent_id" = ? AND "id" = ?`, agentId, attachmentId).
		Updates(map[string]any{"caption": caption, "sent_by": truncateRunes(sentBy, 255), "main_chat_queued_at": time.Now()})
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (self *transaction) ListAgentAttachmentsWaitingForMainChat(limit int) ([]*models.AgentAttachment, error) {
	var found []agentAttachmentModel
	if err := self.tx.Where(`"main_chat_queued_at" IS NOT NULL AND "message_id" <> ?`, models.AttachmentMessageUpload).
		Order(`"main_chat_queued_at" ASC, "id" ASC`).Limit(limit).Find(&found).Error; err != nil {
		return nil, err
	}
	attachments := make([]*models.AgentAttachment, 0, len(found))
	for index := range found {
		attachments = append(attachments, attachmentFromModel(&found[index]))
	}
	return attachments, nil
}

func (self *transaction) PostedAgentAttachmentToMainChat(attachmentId, conversationId string) (bool, error) {
	updated := self.tx.Model(&agentAttachmentModel{}).Where(`"id" = ? AND "main_chat_queued_at" IS NOT NULL`, attachmentId).
		Updates(map[string]any{"conversation_id": conversationId, "message_id": models.AttachmentMessageShared, "main_chat_queued_at": nil})
	if updated.Error != nil {
		return false, updated.Error
	}
	return updated.RowsAffected > 0, nil
}

func (self *transaction) FinishAgentAttachmentUpload(attachmentId, contentType string, size int64) (bool, error) {
	updated := self.tx.Model(&agentAttachmentModel{}).Where(`"id" = ? AND "message_id" IN ?`, attachmentId, []string{models.AttachmentMessageUpload, models.AttachmentMessageUploadFeed, models.AttachmentMessageUploadCodingProject}).
		Updates(map[string]any{"content_type": truncateRunes(contentType, 128), "size": size,
			"message_id": gorm.Expr(`CASE WHEN "message_id" = ? THEN ? WHEN "message_id" = ? THEN ? ELSE ? END`, models.AttachmentMessageUploadFeed, models.AttachmentMessageFeed,
				models.AttachmentMessageUploadCodingProject, models.AttachmentMessageCodingProject, models.AttachmentMessageShared)})
	if updated.Error != nil {
		return false, updated.Error
	}
	return updated.RowsAffected > 0, nil
}

func (self *transaction) ReopenAgentAttachmentUploadForFeed(attachmentId string) error {
	return self.tx.Model(&agentAttachmentModel{}).Where(`"id" = ? AND "message_id" = ? AND "conversation_id" = ''`, attachmentId, models.AttachmentMessageFeed).
		Update("message_id", models.AttachmentMessageUploadFeed).Error
}

func (self *transaction) KeepAgentAttachmentForFeed(agentId, attachmentId, caption, sentBy, text string) error {
	updated := self.tx.Model(&agentAttachmentModel{}).Where(`"agent_id" = ? AND "id" = ?`, agentId, attachmentId).
		Updates(map[string]any{"caption": caption, "sent_by": truncateRunes(sentBy, 255), "text": text, "conversation_id": "", "message_id": models.AttachmentMessageFeed})
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
