package db

import (
	"fmt"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm/clause"

	"github.com/ziyan/teanode/internal/models"
)

// EmbeddingOperation is the meaning of messages, as vectors.
type EmbeddingOperation interface {
	// PutMailEmbedding writes or replaces a message's vector for a model.
	PutMailEmbedding(mailboxId, mailId, model string, vector []float32) error

	// ListMailEmbeddings is the newest vectors a mailbox has for a model,
	// the candidates a search ranks.
	ListMailEmbeddings(mailboxId, model string, limit int) ([]*MailEmbedding, error)

	// ListMailEmbeddingsPage is one page of all of a mailbox's vectors for a
	// model, newest first, from offset: a search reads every page in turn so
	// that no vector is left out and none but one page is held at a time.
	ListMailEmbeddingsPage(mailboxId, model string, offset, limit int) ([]*MailEmbedding, error)

	// ListMailWithoutEmbedding is the newest messages of a mailbox that
	// have no vector for the model yet, for a backfill. A limit of zero or
	// less lists every one.
	ListMailWithoutEmbedding(mailboxId, model string, limit int) ([]string, error)

	// ListMailToEmbedAgain is ListMailWithoutEmbedding for the sweep that
	// catches up after an outage and so runs over and over: it leaves out a
	// message that already has an embed job of the agent that ended (done,
	// dead or cancelled), which would otherwise be offered every time, and,
	// when addedSince is not zero, one added to the mailbox or received
	// before then.
	ListMailToEmbedAgain(mailboxId, agentId, model string, addedSince time.Time, limit int) ([]string, error)

	// GetFirstMailEmbeddingAt is when the first vector of a mailbox, of any
	// model, was written, and false when it has none.
	GetFirstMailEmbeddingAt(mailboxId string) (time.Time, bool, error)

	// DeleteMailEmbeddings forgets a mailbox's vectors.
	DeleteMailEmbeddings(mailboxId string) (int64, error)

	// ScavengeMailEmbeddings removes vectors of a mailbox for models other
	// than the one given: what a change of model left behind.
	ScavengeMailEmbeddings(mailboxId, model string) (int64, error)
}

// MailEmbedding is one message's vector.
type MailEmbedding struct {
	MailID    string
	MailboxID string
	Model     string
	Vector    []float32
	CreatedAt time.Time
}

type mailEmbeddingModel struct {
	MailID    string          `gorm:"column:mail_id;primaryKey"`
	MailboxID string          `gorm:"column:mailbox_id;primaryKey"`
	Model     string          `gorm:"column:model;primaryKey"`
	Vector    pq.Float32Array `gorm:"column:vector;type:real[]"`
	CreatedAt time.Time       `gorm:"column:created_at"`
}

func (mailEmbeddingModel) TableName() string { return "mail_embedding" }

func (self *transaction) PutMailEmbedding(mailboxId, mailId, model string, vector []float32) error {
	if mailboxId == "" || mailId == "" || model == "" || len(vector) == 0 {
		return fmt.Errorf("db: an embedding needs a mailbox, a message, a model and a vector")
	}
	row := &mailEmbeddingModel{MailID: mailId, MailboxID: mailboxId, Model: model, Vector: pq.Float32Array(vector), CreatedAt: time.Now()}
	return self.tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "mail_id"}, {Name: "mailbox_id"}, {Name: "model"}},
		DoUpdates: clause.AssignmentColumns([]string{"vector", "created_at"}),
	}).Create(row).Error
}

func (self *transaction) ListMailEmbeddings(mailboxId, model string, limit int) ([]*MailEmbedding, error) {
	return self.ListMailEmbeddingsPage(mailboxId, model, 0, limit)
}

func (self *transaction) ListMailEmbeddingsPage(mailboxId, model string, offset, limit int) ([]*MailEmbedding, error) {
	if limit <= 0 {
		limit = 2000
	}
	var rows []mailEmbeddingModel
	if err := self.tx.Where("\"mailbox_id\" = ? AND \"model\" = ?", mailboxId, model).Order("\"created_at\" DESC, \"mail_id\" DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	embeddings := make([]*MailEmbedding, 0, len(rows))
	for index := range rows {
		row := &rows[index]
		embeddings = append(embeddings, &MailEmbedding{MailID: row.MailID, MailboxID: row.MailboxID, Model: row.Model, Vector: []float32(row.Vector), CreatedAt: row.CreatedAt})
	}
	return embeddings, nil
}

func (self *transaction) ListMailWithoutEmbedding(mailboxId, model string, limit int) ([]string, error) {
	// A phone's notes are kept in the mailbox; they are not mail to be found
	// by meaning among the rest of it.
	var ids []string
	err := self.tx.Raw(`SELECT DISTINCT ON ("mail"."received_at", "mail"."id") "mail"."id"
		FROM "mailbox_item"
		JOIN "mailbox_folder" ON "mailbox_folder"."id" = "mailbox_item"."folder_id"
		JOIN "mail" ON "mail"."id" = "mailbox_item"."mail_id"
		LEFT JOIN "mail_embedding" ON "mail_embedding"."mail_id" = "mail"."id" AND "mail_embedding"."mailbox_id" = "mailbox_folder"."mailbox_id" AND "mail_embedding"."model" = ?
		WHERE "mailbox_folder"."mailbox_id" = ? AND "mail_embedding"."mail_id" IS NULL AND "mailbox_folder"."kind" NOT IN ('trash', 'junk')
		  AND "mail"."kind" <> 'note'
		ORDER BY "mail"."received_at" DESC, "mail"."id" DESC
		LIMIT ?`, model, mailboxId, limitOrAll(limit)).Scan(&ids).Error
	return ids, err
}

func (self *transaction) GetFirstMailEmbeddingAt(mailboxId string) (time.Time, bool, error) {
	var rows []struct {
		FirstAt *time.Time `gorm:"column:first_at"`
	}
	if err := self.tx.Raw(`SELECT MIN("created_at") AS first_at FROM "mail_embedding" WHERE "mailbox_id" = ?`, mailboxId).Scan(&rows).Error; err != nil {
		return time.Time{}, false, err
	}
	if len(rows) == 0 || rows[0].FirstAt == nil {
		return time.Time{}, false, nil
	}
	return rows[0].FirstAt.UTC(), true, nil
}

func (self *transaction) ListMailToEmbedAgain(mailboxId, agentId, model string, addedSince time.Time, limit int) ([]string, error) {
	since := time.Unix(0, 0).UTC()
	if !addedSince.IsZero() {
		since = addedSince
	}
	// Mail received before the boundary is left out too; see
	// receivedSinceClause.
	receivedClause, receivedArguments := receivedSinceClause(addedSince)
	arguments := append([]any{model, mailboxId, since}, receivedArguments...)
	arguments = append(arguments, agentId, string(models.AgentJobEmbed), mailboxId,
		[]string{string(models.AgentJobDone), string(models.AgentJobDead), string(models.AgentJobCancelled)}, limitOrAll(limit))
	var ids []string
	err := self.tx.Raw(`SELECT DISTINCT ON ("mail"."received_at", "mail"."id") "mail"."id"
		FROM "mailbox_item"
		JOIN "mailbox_folder" ON "mailbox_folder"."id" = "mailbox_item"."folder_id"
		JOIN "mail" ON "mail"."id" = "mailbox_item"."mail_id"
		LEFT JOIN "mail_embedding" ON "mail_embedding"."mail_id" = "mail"."id" AND "mail_embedding"."mailbox_id" = "mailbox_folder"."mailbox_id" AND "mail_embedding"."model" = ?
		WHERE "mailbox_folder"."mailbox_id" = ? AND "mail_embedding"."mail_id" IS NULL AND "mailbox_folder"."kind" NOT IN ('trash', 'junk')
		  AND "mail"."kind" <> 'note'
		  AND "mailbox_item"."added_at" >= ?`+receivedClause+`
		  AND NOT EXISTS (SELECT 1 FROM "agent_job" WHERE "agent_job"."agent_id" = ? AND "agent_job"."kind" = ? AND "agent_job"."mailbox_id" = ? AND "agent_job"."subject_id" = "mail"."id" AND "agent_job"."status" IN ?)
		ORDER BY "mail"."received_at" DESC, "mail"."id" DESC
		LIMIT ?`, arguments...).Scan(&ids).Error
	return ids, err
}

func (self *transaction) DeleteMailEmbeddings(mailboxId string) (int64, error) {
	result := self.tx.Where("\"mailbox_id\" = ?", mailboxId).Delete(&mailEmbeddingModel{})
	return result.RowsAffected, result.Error
}

func (self *transaction) ScavengeMailEmbeddings(mailboxId, model string) (int64, error) {
	result := self.tx.Where("\"mailbox_id\" = ? AND \"model\" <> ?", mailboxId, model).Delete(&mailEmbeddingModel{})
	return result.RowsAffected, result.Error
}
